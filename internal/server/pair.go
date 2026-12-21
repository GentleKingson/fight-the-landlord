package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/palemoky/fight-the-landlord/internal/storage"
)

const (
	pairLifetime     = 3 * time.Minute
	claimRetryWindow = 30 * time.Second
	maxPairRequests  = 4096
)

// The public request ID (also in the QR) grants neither approval nor login.
// Each participant holds a different random key and stays bound to its original session.
type pairRequest struct {
	id, code                        string
	player, sourceDevice, sourceKey string
	claimDevice, claimKey, label    string
	claimBrowser                    string
	started, expires                time.Time
	approved, committing            bool
	issuedDevice                    string // only for replacing the credential after a lost response
	oldHash, newHash                string // newHash is nonempty only for recovery
}

func (req *pairRequest) isRecovery() bool { return req.newHash != "" }

type pairRegistry struct {
	mu       sync.Mutex
	requests map[string]*pairRequest
	attempts map[string]pairAttempts
}

type pairTicket struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Code    string `json:"code,omitempty"`
	Expires int64  `json:"expires"`
	Name    string `json:"name,omitempty"`
	UID     string `json:"uid,omitempty"`
}

func pairExpired() error {
	return problem(http.StatusGone, "请求无效或已过期，请重新获取")
}

func (p *pairRegistry) revoke(player, keepDevice string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, req := range p.requests {
		if req.player == player && req.sourceDevice != keepDevice {
			delete(p.requests, id)
		}
	}
}

func (p *pairRegistry) removeDevice(device string) {
	if device == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, req := range p.requests {
		if req.sourceDevice == device || !req.committing && (req.issuedDevice == device || req.claimDevice == device) {
			delete(p.requests, id)
		}
	}
}

func (p *pairRegistry) add(req *pairRequest) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.requests == nil {
		p.requests = make(map[string]*pairRequest)
	}
	now := time.Now()
	used := make(map[string]bool)
	var replace string
	for id, old := range p.requests {
		if !old.committing && !now.Before(old.expires) {
			delete(p.requests, id)
			continue
		}
		if old.code != "" {
			used[old.code] = true
		}
		if old.issuedDevice != "" {
			continue
		}
		// Only refresh requests started in the same role on this device.
		sameSource := req.sourceDevice != "" && req.sourceDevice == old.sourceDevice && old.code != ""
		sameClaimant := req.claimBrowser != "" && req.claimBrowser == old.claimBrowser && old.code == ""
		if req.isRecovery() == old.isRecovery() && (sameSource || sameClaimant) {
			if old.committing {
				return problem(http.StatusConflict, "正在确认，请稍后再试")
			}
			replace = id
		}
	}
	if len(p.requests) >= maxPairRequests && replace == "" {
		return problem(http.StatusTooManyRequests, "请求过多，请稍后再试")
	}
	if req.sourceDevice != "" {
		for {
			number, err := rand.Int(rand.Reader, big.NewInt(1000000))
			if err != nil {
				return err
			}
			req.code = fmt.Sprintf("%06d", number.Int64())
			if !used[req.code] {
				break
			}
		}
	}
	delete(p.requests, replace)
	p.requests[req.id] = req
	return nil
}

func pairDevice(user *storage.GuestIdentity) string {
	if user == nil {
		return ""
	}
	return user.DeviceID
}

func (p *pairRegistry) start(qr bool, user *storage.GuestIdentity, label, browser string) (pairTicket, error) {
	now := time.Now()
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return pairTicket{}, err
	}
	req := &pairRequest{id: hex.EncodeToString(id[:]), expires: now.Add(pairLifetime)}
	key := rand.Text()
	if qr {
		req.claimBrowser = browser
		req.claimDevice, req.claimKey = pairDevice(user), key
		req.label, req.started = label, now
	} else {
		if user == nil {
			return pairTicket{}, storage.ErrInvalidIdentity
		}
		req.player, req.sourceDevice, req.sourceKey = user.ID, user.DeviceID, key
	}
	if err := p.add(req); err != nil {
		return pairTicket{}, err
	}
	return pairTicket{ID: req.id, Key: key, Code: req.code, Expires: req.expires.UnixMilli()}, nil
}

func (p *pairRegistry) join(in accountInput, user *storage.GuestIdentity, label, browser string) (pairTicket, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	key := rand.Text()
	var req *pairRequest
	if in.ID != "" && in.Code == "" {
		req = p.requests[in.ID]
		if user == nil {
			return pairTicket{}, storage.ErrInvalidIdentity
		}
		if req == nil || req.isRecovery() || req.sourceKey != "" || req.claimDevice == user.DeviceID || !now.Before(req.expires) {
			return pairTicket{}, pairExpired()
		}
		req.player, req.sourceDevice, req.sourceKey = user.ID, user.DeviceID, key
	} else {
		code := strings.Join(strings.Fields(in.Code), "")
		if len(code) != 6 || in.ID != "" {
			return pairTicket{}, pairExpired()
		}
		for _, item := range p.requests {
			if item.code == code {
				req = item
				break
			}
		}
		if req == nil || req.claimKey != "" || req.sourceDevice == pairDevice(user) || !now.Before(req.expires) {
			return pairTicket{}, pairExpired()
		}
		req.claimBrowser = browser
		req.claimDevice, req.claimKey = pairDevice(user), key
		req.label, req.started = label, now
	}
	return pairTicket{ID: req.id, Key: key, Expires: req.expires.UnixMilli()}, nil
}

// Return a snapshot. The registry never holds its mutex across account reads or writes.
func (p *pairRegistry) access(action string, in accountInput, user *storage.GuestIdentity, browser string) (pairRequest, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	req := p.requests[in.ID]
	if req == nil || !time.Now().Before(req.expires) || req.isRecovery() != (action == "recovery/confirm") || in.Key == "" {
		return pairRequest{}, pairExpired()
	}
	device := pairDevice(user)
	source := req.sourceKey == in.Key && req.sourceDevice == device
	claimant := req.claimKey == in.Key && req.claimDevice == device
	if req.issuedDevice != "" {
		if action != "pair/claim" {
			return pairRequest{}, pairExpired()
		}
		// The first commit revoked the original credential. A different logged-in
		// account must never be switched by a delayed retry.
		claimant = req.claimKey == in.Key && (device == "" || device == req.issuedDevice)
	}
	if !source && (!claimant || browser != req.claimBrowser) {
		return pairRequest{}, pairExpired()
	}
	if req.committing {
		return pairRequest{}, problem(http.StatusConflict, "正在确认，请稍后再试")
	}
	switch action {
	case "pair/decision":
		if !in.Approve {
			delete(p.requests, in.ID)
			break
		}
		if !source || req.claimKey == "" || req.approved {
			return pairRequest{}, pairExpired()
		}
		req.approved = true
	case "pair/claim", "recovery/confirm":
		if !claimant || (!req.isRecovery() && !req.approved) {
			return pairRequest{}, pairExpired()
		}
		req.committing = true
	}
	return *req, nil
}

func (p *pairRegistry) finish(id, device string, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	req := p.requests[id]
	if req == nil {
		return
	}
	req.committing = false
	if err != nil {
		return
	}
	if req.isRecovery() {
		delete(p.requests, id)
		return
	}
	if req.issuedDevice == "" {
		req.expires = time.Now().Add(claimRetryWindow)
	}
	req.issuedDevice = device
}

func recoveryDigest(code string) string {
	compact := strings.ToUpper(strings.ReplaceAll(strings.Join(strings.Fields(code), ""), "-", ""))
	hash := sha256.Sum256([]byte(compact))
	return hex.EncodeToString(hash[:])
}

func (s *Server) prepareRecovery(ctx context.Context, in accountInput, user *storage.GuestIdentity, browser string) (pairTicket, error) {
	req := &pairRequest{
		id: rand.Text(), claimBrowser: browser, claimKey: rand.Text(),
		claimDevice: pairDevice(user), expires: time.Now().Add(pairLifetime),
	}
	if in.Code != "" {
		req.oldHash = recoveryDigest(in.Code)
		player, err := s.store.RecoveryPlayer(ctx, req.oldHash)
		if errors.Is(err, storage.ErrInvalidIdentity) {
			return pairTicket{}, problem(400, "恢复码无效，请重新输入")
		}
		if err != nil {
			return pairTicket{}, err
		}
		req.player = player
	} else {
		if user == nil {
			return pairTicket{}, storage.ErrInvalidIdentity
		}
		req.player = user.ID
	}
	account, err := s.store.Account(ctx, req.player)
	if err != nil {
		return pairTicket{}, err
	}
	var secret [20]byte
	if _, err = rand.Read(secret[:]); err != nil {
		return pairTicket{}, err
	}
	raw := base32.StdEncoding.EncodeToString(secret[:])
	var groups []string
	for i := 0; i < len(raw); i += 4 {
		groups = append(groups, raw[i:i+4])
	}
	req.newHash = recoveryDigest(raw)
	if err = s.pairs.add(req); err != nil {
		return pairTicket{}, err
	}
	return pairTicket{ID: req.id, Key: req.claimKey, Code: strings.Join(groups, "-"), Name: account.Name, UID: account.UID, Expires: req.expires.UnixMilli()}, nil
}

type pairAttempts struct {
	count   int
	expires time.Time
}

// Limit guessing separately from the IP budget shared by players on one LAN.
func (p *pairRegistry) attempt(browser string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.attempts == nil {
		p.attempts = make(map[string]pairAttempts)
	}
	now := time.Now()
	record := p.attempts[browser]
	if !now.Before(record.expires) {
		if len(p.attempts) >= maxPairRequests {
			for key, item := range p.attempts {
				if !now.Before(item.expires) {
					delete(p.attempts, key)
				}
			}
			if len(p.attempts) >= maxPairRequests {
				return problem(429, "请求过多，请稍后再试")
			}
		}
		record = pairAttempts{expires: now.Add(time.Minute)}
	}
	if record.count >= 5 {
		return problem(429, "尝试次数过多，请稍后再试")
	}
	record.count++
	p.attempts[browser] = record
	return nil
}

func (p *pairRegistry) clearAttempts(browser string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.attempts, browser)
}

const pairCookie = "ddz_pair"

func (s *Server) pairBrowser(ctx context.Context, create bool) string {
	if cookie, err := requestFrom(ctx).r.Cookie(pairCookie); err == nil && len(cookie.Value) >= 26 && len(cookie.Value) <= 64 {
		return cookie.Value
	}
	if !create {
		return ""
	}
	id := rand.Text()
	s.setCookie(ctx, pairCookie, id, time.Time{}, true)
	return id
}

func (s *Server) pairAction(ctx context.Context, action string, in accountInput, user *storage.GuestIdentity, label string) (any, error) {
	numericJoin := action == "pair/join" && in.ID == ""
	browser := s.pairBrowser(ctx, numericJoin || action == "recovery/prepare" || action == "pair/start" && in.QR)
	switch action {
	case "pair/start":
		return s.pairs.start(in.QR, user, label, browser)
	case "pair/join", "recovery/prepare":
		guess := numericJoin || action == "recovery/prepare" && in.Code != ""
		if guess {
			if err := s.pairs.attempt(browser); err != nil {
				return nil, err
			}
		}
		var ticket pairTicket
		var err error
		if action == "pair/join" {
			ticket, err = s.pairs.join(in, user, label, browser)
		} else {
			ticket, err = s.prepareRecovery(ctx, in, user, browser)
		}
		if err == nil && guess {
			s.pairs.clearAttempts(browser)
		}
		return ticket, err
	case "pair/status", "pair/decision", "pair/claim", "recovery/confirm":
	default:
		return nil, problem(http.StatusNotFound, "未知操作")
	}
	req, err := s.pairs.access(action, in, user, browser)
	if err != nil {
		return nil, err
	}
	switch action {
	case "pair/status":
		state := "waiting"
		if req.approved {
			state = "approved"
		} else if req.claimKey != "" && req.sourceKey != "" {
			state = "pending"
		}
		var account storage.Account
		var version string
		if req.approved || in.Key == req.sourceKey {
			account, err = s.store.Account(ctx, req.player)
			if err != nil {
				return nil, err
			}
			version = s.activeVersion(req.player)
		}
		return map[string]any{
			"state": state, "label": req.label, "started": req.started.UnixMilli(),
			"expires": req.expires.UnixMilli(), "name": account.Name,
			"uid": account.UID, "version": version,
		}, nil
	case "pair/decision":
		return struct{}{}, nil
	}
	var device string
	if req.isRecovery() && req.oldHash == "" {
		err = s.saveRecovery(ctx, user, req.newHash)
	} else {
		device, err = s.switchAccount(ctx, user, req.player, req.sourceDevice, req.oldHash, req.newHash, label, in.Version, req.issuedDevice, in.Temporary)
		if err == nil && req.oldHash != "" {
			s.pairs.revoke(req.player, device)
		}
	}
	s.pairs.finish(req.id, device, err)
	return struct{}{}, err
}
