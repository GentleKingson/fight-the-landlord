package server

import (
	"context"
	"encoding/base64"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/protocol/codec"
	"github.com/palemoky/fight-the-landlord/internal/types"
)

func (s *Server) resolveClientIP(r *http.Request) string {
	if s.ipResolver != nil {
		return s.ipResolver.Resolve(r)
	}
	return GetClientIP(r)
}

func headerContainsToken(h http.Header, name, token string) bool {
	for _, v := range h.Values(name) {
		for _, part := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}

func hasValidWebSocketHeaders(w http.ResponseWriter, r *http.Request) (gorillaHandled, valid bool) {
	if r.Method != http.MethodGet ||
		!headerContainsToken(r.Header, "Connection", "upgrade") ||
		!headerContainsToken(r.Header, "Upgrade", "websocket") ||
		!headerContainsToken(r.Header, "Sec-Websocket-Version", "13") {
		return true, false
	}
	if _, ok := w.(http.Hijacker); !ok {
		return true, false
	}
	rawKey := strings.TrimSpace(r.Header.Get("Sec-Websocket-Key"))
	if rawKey == "" {
		return true, false
	}
	decoded, err := base64.StdEncoding.DecodeString(rawKey)
	if err != nil || len(decoded) != 16 {
		return false, false
	}
	return false, true
}

func (s *Server) checkWebSocketAdmission(w http.ResponseWriter, r *http.Request, clientIP string) bool {
	if s.IsMaintenanceMode() {
		log.Printf("🔧 维护模式，拒绝新连接: %s", clientIP)
		http.Error(w, "Server is under maintenance, please try again later", http.StatusServiceUnavailable)
		return false
	}
	if !s.ipFilter.IsAllowed(clientIP) {
		log.Printf("🚫 IP %s 被过滤器拒绝", clientIP)
		http.Error(w, "Forbidden", http.StatusForbidden)
		return false
	}
	if !s.originChecker.Check(r) {
		log.Printf("🚫 来源验证失败: %s (IP: %s)", r.Header.Get("Origin"), clientIP)
		http.Error(w, "Origin not allowed", http.StatusForbidden)
		return false
	}
	if !s.rateLimiter.Allow(clientIP) {
		log.Printf("🚫 IP %s 请求过于频繁", clientIP)
		http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
		return false
	}
	return true
}

func (s *Server) acquireConnectionSlot(w http.ResponseWriter, clientIP string) (func(), bool) {
	var releaseOnce sync.Once
	releaseSlot := func() {
		if s.semaphore != nil {
			releaseOnce.Do(func() { <-s.semaphore })
		}
	}
	if s.semaphore != nil {
		select {
		case s.semaphore <- struct{}{}:
		default:
			log.Printf("🚫 达到最大连接数限制 (%d), IP: %s", s.maxConnections, clientIP)
			http.Error(w, "Server Full", http.StatusServiceUnavailable)
			return nil, false
		}
	}
	return releaseSlot, true
}

// handleWebSocket 处理 WebSocket 连接
func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	// 获取真实客户端IP（默认仅使用直连对端，仅信任已配置的可信代理）
	clientIP := s.resolveClientIP(r)
	if !s.checkWebSocketAdmission(w, r, clientIP) {
		return
	}

	upgrade := upgrader
	upgrade.CheckOrigin = s.originChecker.Check

	// 在创建持久身份前先校验合法 WebSocket 升级请求，防止普通 HTTP 请求污染 SQLite
	if gorillaHandled, valid := hasValidWebSocketHeaders(w, r); !valid {
		if gorillaHandled {
			_, _ = upgrade.Upgrade(w, r, nil)
		} else {
			http.Error(w, "websocket: invalid Sec-WebSocket-Key", http.StatusBadRequest)
		}
		return
	}

	// 连接数限制检查：槽位生命周期覆盖整个存活连接，而非仅限握手阶段
	releaseSlot, ok := s.acquireConnectionSlot(w, clientIP)
	if !ok {
		return
	}
	handedOff := false
	defer func() {
		if !handedOff {
			releaseSlot()
		}
	}()

	identity, headers, created, err := s.resolveIdentity(r)
	if err != nil {
		http.Error(w, "Identity service unavailable", http.StatusServiceUnavailable)
		return
	}
	conn, err := upgrade.Upgrade(w, r, headers)
	if err != nil {
		if created && identity != nil {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = s.store.DeleteIdentity(cleanupCtx, identity.DeviceID)
			cancel()
		}
		log.Printf("WebSocket 升级失败: %v", err)
		return
	}

	// 创建客户端并移交信号量槽位释放职责
	if identity == nil {
		rejectSocket(conn, 4003)
		return
	}
	defer s.reservePlayers(identity.ID)()
	_, sessionErr := r.Cookie(sessionCookie)
	if !created {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		verified, err := s.verifyCookieIdentity(ctx, r)
		if err != nil {
			rejectSocket(conn, 1011)
			return
		}
		if verified == nil {
			rejectSocket(conn, 4003)
			return
		}
		identity = verified
		if active := s.live(identity.ID); active != nil && (sessionErr == nil || active.device != identity.DeviceID || active.modern) {
			grant, err := r.Cookie(takeoverCookie)
			if err != nil || grant.Value != active.grantID || identity.DeviceID != active.grantDevice || !time.Now().Before(active.grantUntil) {
				rejectSocket(conn, 4002)
				return
			}
		}
	}
	client := NewClient(s, conn)
	client.modern = sessionErr == nil
	client.version = client.ID
	client.device = identity.DeviceID
	client.expiry.Store(identity.ExpiresAt.UnixMilli())
	client.onConnClose = releaseSlot
	handedOff = true
	client.IP = clientIP // 记录客户端 IP
	client.ID, client.Name = identity.ID, identity.Name
	s.sessionManager.EnsureSession(client.ID, client.Name)
	s.restoreReserved(client.ID, client, func() {
		client.SendMessage(codec.MustNewMessage(protocol.MsgConnected, protocol.ConnectedPayload{
			PlayerID: client.ID, PlayerName: client.Name, DefaultTier: s.matcher.DefaultTier(),
		}))
		s.handler.RestoreConnection(client, client.ID)
	})

	log.Printf("✅ 玩家 %s (%s) 已连接", client.GetName(), client.ID)

	// 启动客户端读写协程
	go client.ReadPump()
	go client.WritePump()
}

// handleHealth 健康检查接口
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}

// registerClient 注册客户端
func (s *Server) registerClient(client *Client) {
	s.clientsMu.Lock()
	defer s.clientsMu.Unlock()
	s.clients[client.ID] = client
}

// unregisterClient 注销客户端
func (s *Server) unregisterClient(client *Client) {
	s.clientsMu.Lock()
	defer s.clientsMu.Unlock()

	if current, ok := s.clients[client.GetID()]; ok && current == client {
		delete(s.clients, client.GetID())
		log.Printf("❌ 玩家 %s (%s) 已断开", client.GetName(), client.ID)
	}
}

// Interface implementations for types.ServerContext

func (s *Server) GetClientByID(id string) types.ClientInterface {
	s.clientsMu.RLock()
	defer s.clientsMu.RUnlock()
	if c := s.clients[id]; c != nil {
		return c
	}
	return nil
}

// reservePlayers and reserveRoom use disjoint keys even for arbitrary player IDs.
func (s *Server) reservePlayers(ids ...string) func() {
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = "player:" + id
	}
	return s.reserve(keys...)
}

// reserve orders operations on overlapping identities without holding a mutex
// during callbacks. Reserve all seats at once so overlapping batches cannot deadlock.
func (s *Server) reserve(keys ...string) func() {
retry:
	for {
		s.connectionMu.Lock()
		if s.activeOperations == nil {
			s.activeOperations = make(map[string]chan struct{})
		}
		for _, key := range keys {
			if done := s.activeOperations[key]; done != nil {
				s.connectionMu.Unlock()
				<-done
				continue retry
			}
		}
		done := make(chan struct{})
		for _, key := range keys {
			s.activeOperations[key] = done
		}
		s.connectionMu.Unlock()
		return func() {
			s.connectionMu.Lock()
			for _, key := range keys {
				delete(s.activeOperations, key)
			}
			close(done)
			s.connectionMu.Unlock()
		}
	}
}

// Always reserve identities before their room. A start must publish its game
// session before another seat disconnects or restores the room.
func (s *Server) reserveRoom(code string) func() {
	if code == "" {
		return func() {}
	}
	return s.reserve("room:" + code)
}

func (s *Server) RegisterClient(id string, client types.ClientInterface) {
	defer s.reservePlayers(id, client.GetID())()
	s.registerIdentity(id, client)
}

// RestoreClient keeps registration and room recovery ordered against other reconnects and disconnects.
func (s *Server) RestoreClient(id string, client types.ClientInterface, restore func()) {
	defer s.reservePlayers(id, client.GetID())()
	s.restoreReserved(id, client, restore)
}

func (s *Server) restoreReserved(id string, client types.ClientInterface, restore func()) {
	if c, ok := client.(*Client); ok {
		c.mu.RLock()
		closed := c.closed
		c.mu.RUnlock()
		if closed {
			return
		}
		if c.GetRoom() != "" && c.GetID() != id {
			c.SendMessage(codec.NewErrorMessage(protocol.ErrCodeGameStarted))
			return
		}
	}
	if s.sessionManager != nil {
		if saved := s.sessionManager.Snapshot(id); saved != nil {
			defer s.reserveRoom(saved.RoomCode)()
		}
	}
	s.registerIdentity(id, client)
	restore()
}

// registerIdentity requires both identity reservations; release clientsMu before invoking room recovery.
func (s *Server) registerIdentity(id string, client types.ClientInterface) {
	s.clientsMu.Lock()
	defer s.clientsMu.Unlock()
	c, ok := client.(*Client)
	if !ok {
		return
	}
	if previous := s.clients[id]; previous != nil && previous != c {
		if s.matcher != nil {
			s.matcher.RemoveFromQueue(previous)
		}
		previous.closeWithCode(closeReplaced)
	}
	oldID := c.GetID()
	if oldID != id {
		if s.matcher != nil {
			s.matcher.RemoveFromQueue(c)
		}
		delete(s.clients, oldID)
		if s.sessionManager != nil {
			s.sessionManager.DeleteSession(oldID)
		}
	}
	c.mu.Lock()
	c.ID = id
	if s.sessionManager != nil {
		if saved := s.sessionManager.Snapshot(id); saved != nil {
			c.Name = saved.PlayerName
		}
	}
	c.mu.Unlock()
	s.clients[id] = c
}

func (s *Server) UnregisterClient(id string) {
	defer s.reservePlayers(id)()
	s.clientsMu.Lock()
	defer s.clientsMu.Unlock()
	delete(s.clients, id)
}

// Matching reserves the same identities as socket replacement. A queued
// request from a replaced/disconnected client cannot create an orphaned game.
func (s *Server) withActiveClients(clients []types.ClientInterface, create func()) bool {
	ids := make([]string, 0, len(clients))
	for _, c := range clients {
		if !c.IsBot() {
			ids = append(ids, c.GetID())
		}
	}
	defer s.reservePlayers(ids...)()
	for _, c := range clients {
		if !c.IsBot() && s.GetClientByID(c.GetID()) != c {
			return false
		}
		if client, ok := c.(*Client); ok && client.isClosed() {
			return false
		}
	}
	create()
	return true
}

func rejectSocket(conn *websocket.Conn, code int) {
	_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, ""), time.Now().Add(writeWait))
	_ = conn.Close()
}
