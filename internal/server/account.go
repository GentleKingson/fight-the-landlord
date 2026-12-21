package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/palemoky/fight-the-landlord/internal/storage"
)

const sessionCookie = "ddz_session"
const takeoverCookie = "ddz_takeover"

type accountInput struct {
	ID, Code, Key, Version, Name   string
	QR, Approve, Temporary, Others bool
}
type accountProblem struct {
	status  int
	message string
}

func (e *accountProblem) Error() string    { return e.message }
func problem(status int, msg string) error { return &accountProblem{status, msg} }

type accountHTTP struct {
	w http.ResponseWriter
	r *http.Request
}
type requestKey struct{}

func requestFrom(ctx context.Context) accountHTTP {
	request, _ := ctx.Value(requestKey{}).(accountHTTP)
	return request
}

func (s *Server) handleAccount(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	result, err := s.accountRequest(w, r)
	if err != nil {
		var p *accountProblem
		switch {
		case errors.As(err, &p):
		case errors.Is(err, storage.ErrInvalidIdentity):
			p = &accountProblem{401, "登录已失效，请重新登录"}
		case errors.Is(err, storage.ErrDeviceLimit):
			p = &accountProblem{409, "已登录 5 台设备，请先移除一台"}
		default:
			log.Printf("账号请求失败: %v", err)
			p = &accountProblem{503, "账号服务暂时不可用，请稍后重试"}
		}
		w.WriteHeader(p.status)
		result = map[string]string{"error": p.message}
	}
	if result == nil {
		result = struct{}{}
	}
	if err := json.NewEncoder(w).Encode(result); err != nil {
		log.Printf("账号响应失败: %v", err)
	}
}

func (s *Server) accountRequest(w http.ResponseWriter, r *http.Request) (any, error) {
	if !s.originChecker.Check(r) {
		return nil, problem(403, "请求来源不允许")
	}
	action := r.PathValue("action")
	ip := s.resolveClientIP(r)
	if !s.accountRate.Allow(ip) {
		return nil, problem(429, "操作太频繁，请稍后再试")
	}
	content, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || content != "application/json" {
		return nil, problem(415, "请使用 JSON")
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	var in *accountInput
	if decoder.Decode(&in) != nil || in == nil || !errors.Is(decoder.Decode(&struct{}{}), io.EOF) {
		return nil, problem(400, "请求格式有误")
	}
	if action == "pair/join" || action == "recovery/prepare" || action == "guest" {
		if !s.loginRate.Allow(ip + "/" + action) {
			return nil, problem(429, "尝试次数过多，请稍后重试")
		}
	}
	ctx, cancel := context.WithTimeout(context.WithValue(r.Context(), requestKey{}, accountHTTP{w, r}), 3*time.Second)
	defer cancel()
	user, err := s.verifyCookieIdentity(ctx, r)
	if err != nil {
		return nil, err
	}
	label := deviceLabel(r.UserAgent())
	if strings.HasPrefix(action, "pair/") || strings.HasPrefix(action, "recovery/") {
		return s.pairAction(ctx, action, *in, user, label)
	}
	if user == nil {
		switch action {
		case "me":
			_, modern := r.Cookie(sessionCookie)
			_, legacy := r.Cookie(identityCookie)
			return map[string]any{"devices": []storage.Device{}, "signedOut": modern == nil || legacy == nil}, nil
		case "guest":
			ident, token, err := s.store.CreateIdentity(ctx, GenerateNickname(), s.config.Server.IdentityTTLDuration())
			if err != nil {
				return nil, err
			}
			s.issueSession(ctx, ident, token)
			return nil, nil
		}
		return nil, storage.ErrInvalidIdentity
	}
	if action == "guest" {
		return nil, nil
	}
	defer s.reservePlayers(user.ID)()
	if err := s.recheck(ctx, user); err != nil {
		return nil, err
	}
	switch action {
	case "me":
		return s.accountInfo(ctx, user, label)
	case "profile":
		name := strings.TrimSpace(in.Name)
		if name == "" || utf8.RuneCountInString(name) > 20 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			return nil, problem(400, "昵称需为 1 至 20 个可见字符")
		}
		if s.busy(user.ID) {
			return nil, problem(409, "请先回到大厅再改名")
		}
		if err := s.store.Rename(ctx, user.ID, name); err != nil {
			return nil, err
		}
		s.sessionManager.Rename(user.ID, name)
		if client := s.live(user.ID); client != nil {
			client.mu.Lock()
			client.Name = name
			client.mu.Unlock()
		}
	case "reminder":
		return nil, s.store.Remind(ctx, user.ID)
	case "takeover":
		if active := s.live(user.ID); active != nil {
			if in.Version != active.version {
				return nil, problem(409, "在线设备已变化，请重新确认")
			}
			s.grant(ctx, active, user.DeviceID)
		}
	case "revoke", "logout":
		if action == "logout" {
			in.ID = user.DeviceID
			in.Others = false
		}
		if in.Others {
			in.ID = user.DeviceID
		}
		if !in.Others && in.ID == user.DeviceID && s.busy(user.ID) {
			return nil, problem(409, "请先退出匹配或房间")
		}
		if err := s.store.Revoke(ctx, user.ID, in.ID, in.Others); err != nil {
			return nil, err
		}
		if in.Others {
			s.pairs.revoke(user.ID, in.ID)
		} else {
			s.pairs.removeDevice(in.ID)
		}
		if active := s.live(user.ID); active != nil && (active.device == in.ID) != in.Others {
			active.closeWithCode(4003)
		}
		if !in.Others && in.ID == user.DeviceID {
			s.setCookie(ctx, sessionCookie, "out", time.Now().Add(365*24*time.Hour), false)
		}
	default:
		return nil, problem(404, "未知账号操作")
	}
	return nil, nil
}

func (s *Server) busy(player string) bool {
	snapshot := s.sessionManager.Snapshot(player)
	return (snapshot != nil && snapshot.RoomCode != "") || s.matcher.IsMatching(player)
}

func (s *Server) live(player string) *Client {
	s.clientsMu.RLock()
	c := s.clients[player]
	s.clientsMu.RUnlock()
	if c == nil || c.isClosed() {
		return nil
	}
	return c
}
func (s *Server) activeVersion(player string) string {
	if c := s.live(player); c != nil {
		return c.version
	}
	return ""
}

func (s *Server) recheck(ctx context.Context, user *storage.GuestIdentity) error {
	current, err := s.verifyCookieIdentity(ctx, requestFrom(ctx).r)
	if err != nil {
		return err
	}
	if current == nil || current.DeviceID != user.DeviceID {
		return storage.ErrInvalidIdentity
	}
	user.Name = current.Name
	return nil
}

func (s *Server) accountInfo(ctx context.Context, user *storage.GuestIdentity, label string) (any, error) {
	expires, err := s.store.Touch(ctx, user.DeviceID, label, s.config.Server.IdentityTTLDuration())
	if err != nil {
		return nil, err
	}
	if c := s.live(user.ID); c != nil && c.device == user.DeviceID {
		c.expiry.Store(expires.UnixMilli())
	}
	r := requestFrom(ctx).r
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || expires.UnixMilli() != user.ExpiresAt.UnixMilli() {
		if err != nil {
			cookie, err = r.Cookie(identityCookie)
			if err != nil {
				return nil, err
			}
		}
		_, token, _ := strings.Cut(cookie.Value, ".")
		user.ExpiresAt = expires
		s.issueSession(ctx, user, token)
	}
	profile, err := s.store.Account(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	devices, err := s.store.Devices(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	stats, err := s.store.GetPlayerStats(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if stats == nil {
		stats = &storage.PlayerStats{}
	}
	return struct {
		storage.Account
		Player  string           `json:"player"`
		Device  string           `json:"device"`
		Devices []storage.Device `json:"devices"`
		Version string           `json:"version"`
		Wins    int              `json:"wins"`
		Losses  int              `json:"losses"`
		Score   int              `json:"score"`
	}{profile, user.ID, user.DeviceID, devices, s.activeVersion(user.ID), stats.Wins, stats.Losses, stats.Score}, nil
}

func deviceLabel(ua string) string {
	platform := "其他设备"
	for _, system := range []string{"iPhone", "iPad", "Android", "Windows", "Macintosh", "Linux"} {
		if strings.Contains(ua, system) {
			platform = system
			break
		}
	}
	for _, browser := range []string{"Edg", "Firefox", "Chrome", "Safari"} {
		if strings.Contains(ua, browser+"/") {
			return platform + " · " + browser
		}
	}
	return platform
}

func (s *Server) setCookie(ctx context.Context, name, value string, expiry time.Time, temporary bool) {
	req := requestFrom(ctx)
	cookie := http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: s.config.Server.CookieSecure || req.r.TLS != nil}
	if !temporary {
		cookie.Expires = expiry
		cookie.MaxAge = max(1, int(time.Until(expiry).Seconds()))
	}
	if value == "" {
		cookie.MaxAge = -1
	}
	http.SetCookie(req.w, &cookie)
}
func (s *Server) issueSession(ctx context.Context, user *storage.GuestIdentity, token string) {
	s.setCookie(ctx, sessionCookie, user.DeviceID+"."+token, user.ExpiresAt, user.Temporary)
	if _, err := requestFrom(ctx).r.Cookie(identityCookie); err == nil {
		s.setCookie(ctx, identityCookie, "", time.Unix(1, 0), false)
	}
}

// The grant lives on the specific connection being replaced, under the player reservation.
func (s *Server) grant(ctx context.Context, active *Client, device string) {
	active.grantID = uuid.NewString()
	active.grantDevice = device
	active.grantUntil = time.Now().Add(30 * time.Second)
	s.setCookie(ctx, takeoverCookie, active.grantID, active.grantUntil, false)
}

func (s *Server) saveRecovery(ctx context.Context, user *storage.GuestIdentity, hash string) error {
	defer s.reservePlayers(user.ID)()
	if err := s.recheck(ctx, user); err != nil {
		return err
	}
	return s.store.SetRecovery(ctx, user.ID, hash)
}

func (s *Server) switchAccount(ctx context.Context, user *storage.GuestIdentity, player, sourceDevice, oldHash, newHash, label, version, retryDevice string, temporary bool) (string, error) {
	oldDevice, oldPlayer := "", player
	if user != nil {
		oldDevice, oldPlayer = user.DeviceID, user.ID
	}
	defer s.reservePlayers(player, oldPlayer)()
	if retryDevice != "" {
		oldDevice = retryDevice
		oldPlayer = player
	} else if user != nil {
		if err := s.recheck(ctx, user); err != nil {
			return "", err
		}
		if player != oldPlayer && s.busy(oldPlayer) {
			return "", problem(409, "请先退出原账号的匹配或房间")
		}
	}
	active := s.live(player)
	if oldHash == "" && active != nil && version != active.version {
		return "", problem(409, "在线设备已变化，请重新确认")
	}
	ttl := s.config.Server.IdentityTTLDuration()
	if temporary {
		ttl = min(ttl, 12*time.Hour)
	}
	ident, token, err := s.store.Switch(ctx, player, sourceDevice, oldDevice, oldHash, newHash, label, ttl, temporary)
	if err != nil {
		return "", err
	}
	if oldDevice != "" {
		if c := s.live(oldPlayer); c != nil && c.device == oldDevice {
			c.closeWithCode(4003)
		}
		s.pairs.removeDevice(oldDevice)
	}
	if active != nil {
		if oldHash != "" {
			active.closeWithCode(4003)
		} else {
			s.grant(ctx, active, ident.DeviceID)
		}
	}
	s.issueSession(ctx, ident, token)
	return ident.DeviceID, nil
}
