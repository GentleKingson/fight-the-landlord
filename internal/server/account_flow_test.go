package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/testutil"
)

// Each browser shares a cookie jar between account requests and WebSocket upgrades.
type accountBrowser struct {
	t      *testing.T
	origin string
	client *http.Client
}

func newAccountBrowser(t *testing.T, origin string) accountBrowser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return accountBrowser{t, origin, &http.Client{Jar: jar, Timeout: 5 * time.Second}}
}

type accountReply struct {
	ID, Key, Code, State               string
	Player, UID, Name, Device, Version string
	Devices                            []struct{ ID string }
	SignedOut, Recovery                bool
	Error                              string
	cookies                            []*http.Cookie
}

type accountFields map[string]any

func (r accountReply) credentials() accountFields {
	return accountFields{"id": r.ID, "key": r.Key}
}

func (b accountBrowser) request(action string, fields accountFields, origin string) (accountReply, int) {
	b.t.Helper()
	if fields == nil {
		fields = accountFields{}
	}
	body, err := json.Marshal(fields)
	require.NoError(b.t, err)
	req, err := http.NewRequestWithContext(b.t.Context(), http.MethodPost, b.origin+"/api/account/"+action, bytes.NewReader(body))
	require.NoError(b.t, err)
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", "application/json")
	res, err := b.client.Do(req)
	require.NoError(b.t, err)
	defer res.Body.Close()
	var reply accountReply
	require.NoError(b.t, json.NewDecoder(res.Body).Decode(&reply), "%s: HTTP %d", action, res.StatusCode)
	reply.cookies = res.Cookies()
	return reply, res.StatusCode
}

func (b accountBrowser) post(action string, fields accountFields) accountReply {
	b.t.Helper()
	reply, status := b.request(action, fields, b.origin)
	require.Equal(b.t, http.StatusOK, status, "%s: %s", action, reply.Error)
	return reply
}

func (b accountBrowser) denied(action string, fields accountFields) {
	b.t.Helper()
	reply, status := b.request(action, fields, b.origin)
	require.Contains(b.t, []int{400, 401, 403, 409, 410}, status, "%s: %s", action, reply.Error)
	require.NotEmpty(b.t, reply.Error)
}

func (b accountBrowser) dial() *websocket.Conn {
	b.t.Helper()
	dialer := websocket.Dialer{Jar: b.client.Jar, HandshakeTimeout: 5 * time.Second}
	conn, res, err := dialer.Dial("ws"+strings.TrimPrefix(b.origin, "http")+"/ws", http.Header{"Origin": {b.origin}})
	if res != nil {
		_ = res.Body.Close()
	}
	require.NoError(b.t, err)
	b.t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func requireAccountClose(t *testing.T, conn *websocket.Conn, code int) {
	t.Helper()
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(3*time.Second)))
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			require.True(t, websocket.IsCloseError(err, code), "expected close %d, got %v", code, err)
			return
		}
	}
}

func TestAccountNumericPairTakeoverAndRevoke(t *testing.T) {
	_, web := identityServer(t, testutil.NewSQLite(t))
	phone := newAccountBrowser(t, web.URL)
	desktop := newAccountBrowser(t, web.URL)
	phone.post("guest", nil)
	phone.post("profile", accountFields{"name": "  小 林 🐱  "})
	first := phone.dial()
	connected := receivePayload[protocol.ConnectedPayload](t, first, protocol.MsgConnected)
	sendIdentityMessage(t, first, protocol.MsgCreateRoom, nil)
	room := receivePayload[protocol.RoomCreatedPayload](t, first, protocol.MsgRoomCreated)
	owner := phone.post("me", nil)
	require.Equal(t, connected.PlayerID, owner.Player)
	require.NotEmpty(t, owner.Version)
	require.Regexp(t, "^[0-9]+$", owner.UID)

	requireAccountClose(t, phone.dial(), 4002)
	desktop.post("guest", nil)
	backup := desktop.post("recovery/prepare", nil)
	desktop.post("recovery/confirm", backup.credentials())
	old := desktop.dial()
	previousPlayer := receivePayload[protocol.ConnectedPayload](t, old, protocol.MsgConnected)
	previous := desktop.post("me", nil)
	require.Equal(t, previous.Player, previousPlayer.PlayerID)
	require.NotEqual(t, owner.UID, previous.UID)
	source := phone.post("pair/start", nil)
	require.Regexp(t, "^[0-9]{6}$", source.Code)
	claimant := desktop.post("pair/join", accountFields{"code": source.Code[:3] + " " + source.Code[3:]})
	require.Equal(t, source.ID, claimant.ID)
	require.NotEqual(t, source.Key, claimant.Key)
	require.Equal(t, "pending", phone.post("pair/status", source.credentials()).State)
	desktop.denied("pair/claim", claimant.credentials())
	desktop.denied("pair/decision", accountFields{"id": claimant.ID, "key": claimant.Key, "approve": true})
	phone.post("pair/decision", accountFields{"id": source.ID, "key": source.Key, "approve": true})
	status := desktop.post("pair/status", claimant.credentials())
	require.Equal(t, "approved", status.State)
	require.Equal(t, owner.UID, status.UID)
	require.Equal(t, "小 林 🐱", status.Name)
	require.Equal(t, owner.Version, status.Version)
	desktop.denied("pair/claim", claimant.credentials())
	require.Equal(t, previous.UID, desktop.post("me", nil).UID)
	claim := claimant.credentials()
	claim["version"] = status.Version
	// The claimant may have entered a room after seeing the approval.
	sendIdentityMessage(t, old, protocol.MsgCreateRoom, nil)
	receivePayload[protocol.RoomCreatedPayload](t, old, protocol.MsgRoomCreated)
	desktop.denied("pair/claim", claim)
	require.Equal(t, previous.UID, desktop.post("me", nil).UID)
	sendIdentityMessage(t, old, protocol.MsgLeaveRoom, nil)
	sendIdentityMessage(t, old, protocol.MsgPing, protocol.PingPayload{Timestamp: 1})
	receivePayload[protocol.PongPayload](t, old, protocol.MsgPong)
	desktop.post("pair/claim", claim)
	requireAccountClose(t, old, 4003)
	other := newAccountBrowser(t, web.URL)
	require.Equal(t, previous.UID, other.post("recovery/prepare", accountFields{"code": backup.Code}).UID)
	second := desktop.dial()
	restored := receivePayload[protocol.ReconnectedPayload](t, second, protocol.MsgReconnected)
	require.Equal(t, owner.Player, restored.PlayerID)
	require.Equal(t, room.RoomCode, restored.RoomCode)
	requireAccountClose(t, first, 4001)

	// A background reconnect and a stale confirmation must both leave the new seat untouched.
	requireAccountClose(t, phone.dial(), 4002)
	phone.denied("takeover", accountFields{"version": owner.Version})
	current := desktop.post("me", nil)
	require.NotEmpty(t, current.Version)
	require.NotEqual(t, owner.Version, current.Version)
	require.Len(t, current.Devices, 2)
	permit := phone.post("takeover", accountFields{"version": current.Version})
	require.NotEmpty(t, permit.cookies)
	require.Equal(t, "ddz_takeover", permit.cookies[0].Name)
	require.True(t, permit.cookies[0].HttpOnly)
	third := phone.dial()
	require.Equal(t, room.RoomCode, receivePayload[protocol.ReconnectedPayload](t, third, protocol.MsgReconnected).RoomCode)
	requireAccountClose(t, second, 4001)

	desktop.post("revoke", accountFields{"id": owner.Device})
	requireAccountClose(t, third, 4003)
	requireAccountClose(t, phone.dial(), 4003)
	require.True(t, phone.post("me", nil).SignedOut)
	phone.denied("profile", accountFields{"name": "removed"})
	require.Len(t, desktop.post("me", nil).Devices, 1)
}

func TestAccountQRRequiresApprovalAndPrivateClaimKey(t *testing.T) {
	_, web := identityServer(t, testutil.NewSQLite(t))
	phone := newAccountBrowser(t, web.URL)
	desktop := newAccountBrowser(t, web.URL)
	observer := newAccountBrowser(t, web.URL)
	phone.post("guest", nil)
	owner := phone.post("me", nil)
	qr := desktop.post("pair/start", accountFields{"qr": true})
	require.NotEmpty(t, qr.Key)
	require.Empty(t, desktop.post("me", nil).UID)
	observer.denied("pair/join", accountFields{"id": qr.ID})
	scan := phone.post("pair/join", accountFields{"id": qr.ID})
	desktop.denied("pair/claim", qr.credentials())
	phone.post("pair/decision", accountFields{"id": scan.ID, "key": scan.Key, "approve": true})
	observer.denied("pair/claim", accountFields{"id": qr.ID})
	observer.denied("pair/claim", qr.credentials())
	phone.denied("pair/claim", scan.credentials())
	require.Equal(t, owner.UID, desktop.post("pair/status", qr.credentials()).UID)
	claim := qr.credentials()
	claim["temporary"] = true
	// Replay the exact pre-claim cookies to simulate a dropped Set-Cookie response.
	origin, err := url.Parse(web.URL)
	require.NoError(t, err)
	lost := newAccountBrowser(t, web.URL)
	lost.client.Jar.SetCookies(origin, desktop.client.Jar.Cookies(origin))
	lost.post("pair/claim", claim)
	login := desktop.post("pair/claim", claim)
	require.True(t, lost.post("me", nil).SignedOut)
	require.Len(t, phone.post("me", nil).Devices, 2)
	require.NotEmpty(t, login.cookies)
	require.Equal(t, "ddz_session", login.cookies[0].Name)
	require.True(t, login.cookies[0].HttpOnly)
	require.Zero(t, login.cookies[0].MaxAge)
	require.True(t, login.cookies[0].Expires.IsZero())
	require.Equal(t, owner.UID, desktop.post("me", nil).UID)
	phone.post("revoke", accountFields{"others": true})
	require.True(t, desktop.post("me", nil).SignedOut)
}

func TestAccountRecoveryRotatesCodeAndInvalidatesPendingPair(t *testing.T) {
	_, web := identityServer(t, testutil.NewSQLite(t))
	phone := newAccountBrowser(t, web.URL)
	desktop := newAccountBrowser(t, web.URL)
	other := newAccountBrowser(t, web.URL)
	phone.post("guest", nil)
	first := phone.dial()
	connected := receivePayload[protocol.ConnectedPayload](t, first, protocol.MsgConnected)
	saved := phone.post("recovery/prepare", nil)
	require.NotEmpty(t, saved.Code)
	require.False(t, phone.post("me", nil).Recovery)
	phone.post("recovery/confirm", saved.credentials())
	require.True(t, phone.post("me", nil).Recovery)
	source := phone.post("pair/start", nil)
	join := other.post("pair/join", accountFields{"code": source.Code})
	phone.post("pair/decision", accountFields{"id": source.ID, "key": source.Key, "approve": true})

	recovery := desktop.post("recovery/prepare", accountFields{"code": saved.Code})
	require.NotEmpty(t, recovery.Code)
	require.NotEqual(t, saved.Code, recovery.Code)
	stale := other.post("recovery/prepare", accountFields{"code": saved.Code})
	desktop.post("recovery/confirm", recovery.credentials())
	requireAccountClose(t, first, 4003)
	require.True(t, phone.post("me", nil).SignedOut)
	other.denied("recovery/confirm", stale.credentials())
	other.denied("pair/claim", join.credentials())
	other.denied("recovery/prepare", accountFields{"code": saved.Code})
	me := desktop.post("me", nil)
	require.Equal(t, connected.PlayerID, me.Player)
	require.Len(t, me.Devices, 1)
	desktop.post("logout", nil)
	require.Empty(t, desktop.post("me", nil).UID)
	require.Equal(t, me.UID, other.post("recovery/prepare", accountFields{"code": recovery.Code}).UID)
}

func TestAccountRejectsCrossOriginAndUnknownFields(t *testing.T) {
	_, web := identityServer(t, testutil.NewSQLite(t))
	browser := newAccountBrowser(t, web.URL)
	_, status := browser.request("guest", nil, "https://other.example")
	require.Equal(t, http.StatusForbidden, status)
	browser.denied("guest", accountFields{"unexpected": true})
	require.Empty(t, browser.post("me", nil).UID)
}

func TestAccountUpgradeKeepsLegacySeatAndRevokesBothCookies(t *testing.T) {
	_, web := identityServer(t, testutil.NewSQLite(t))
	legacy, cookies := dialIdentity(t, web.URL, nil)
	original := receivePayload[protocol.ConnectedPayload](t, legacy, protocol.MsgConnected)
	origin, err := url.Parse(web.URL)
	require.NoError(t, err)
	browser := newAccountBrowser(t, web.URL)
	browser.client.Jar.SetCookies(origin, cookies)
	me := browser.post("me", nil)
	require.Equal(t, original.PlayerID, me.Player)
	require.Len(t, me.Devices, 1)
	current := browser.client.Jar.Cookies(origin)
	require.Len(t, current, 1)
	require.Equal(t, sessionCookie, current[0].Name)
	requireAccountClose(t, browser.dial(), 4002)
	browser.post("takeover", accountFields{"version": me.Version})
	modern := browser.dial()
	require.Equal(t, original.PlayerID, receivePayload[protocol.ReconnectedPayload](t, modern, protocol.MsgReconnected).PlayerID)
	requireAccountClose(t, legacy, 4001)
	browser.post("logout", nil)
	requireAccountClose(t, modern, 4003)
	for _, previous := range [][]*http.Cookie{cookies, current} {
		stale := newAccountBrowser(t, web.URL)
		stale.client.Jar.SetCookies(origin, previous)
		require.True(t, stale.post("me", nil).SignedOut)
	}
}
