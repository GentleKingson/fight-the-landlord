package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"github.com/palemoky/fight-the-landlord/internal/game/room"
	"github.com/palemoky/fight-the-landlord/internal/game/rule"
	"github.com/palemoky/fight-the-landlord/internal/game/session"
	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/protocol/codec"
	"github.com/palemoky/fight-the-landlord/internal/protocol/convert"
	"github.com/palemoky/fight-the-landlord/internal/testutil"
	"github.com/palemoky/fight-the-landlord/internal/types"
)

func connectedRecoveryGame(t *testing.T, file *testutil.SQLiteFixture) (server *Server, httpServer *httptest.Server, guestCookies []*http.Cookie, gameRoom *room.Room, game *session.GameSession) {
	t.Helper()
	s, web := identityServer(t, file)
	cookies := make([]*http.Cookie, 3)
	players := make([]types.ClientInterface, 3)
	for i := range players {
		conn, handshake := dialIdentity(t, web.URL, nil)
		identity := receivePayload[protocol.ConnectedPayload](t, conn, protocol.MsgConnected)
		cookies[i] = handshake[0]
		players[i] = s.GetClientByID(identity.PlayerID)
	}
	s.connectionMu.Lock()
	defer s.connectionMu.Unlock()
	r, err := s.roomManager.CreateMatchedRoom(players)
	require.NoError(t, err)
	gs := session.NewGameSession(r, s.store, s.config.Game)
	s.handler.SetGameSession(r.Code, gs)
	gs.Start()
	return s, web, cookies, r, gs
}

func completeRecoveryGame(t *testing.T, gs *session.GameSession, sm *session.SessionManager, playerID string) {
	t.Helper()
	require.Eventually(t, func() bool { return gs.BuildGameStateDTO(playerID, sm).Phase == "bidding" }, 5*time.Second, time.Millisecond)
	dto := gs.BuildGameStateDTO(playerID, sm)
	require.NoError(t, gs.HandleBid(dto.CurrentTurn, true))
	for range 2 {
		dto = gs.BuildGameStateDTO(playerID, sm)
		require.NoError(t, gs.HandleBid(dto.CurrentTurn, false))
	}
	for turn := 0; turn < 300; turn++ {
		dto = gs.BuildGameStateDTO(playerID, sm)
		if dto.Phase == "ended" {
			return
		}
		own := gs.BuildGameStateDTO(dto.CurrentTurn, sm)
		var opponent rule.ParsedHand
		if !own.MustPlay {
			var err error
			opponent, err = rule.ParseHand(convert.InfosToCards(own.LastPlayed))
			require.NoError(t, err)
		}
		cards := rule.FindSmallestBeatingCards(convert.InfosToCards(own.Hand), opponent)
		if len(cards) == 0 {
			require.NoError(t, gs.HandlePass(dto.CurrentTurn))
		} else {
			require.NoError(t, gs.HandlePlayCards(dto.CurrentTurn, convert.CardsToInfos(cards)))
		}
	}
	t.Fatal("game did not finish")
}

func TestRecoveredSettlementCleanupPreservesNewActiveGame(t *testing.T) {
	file := testutil.NewSQLite(t)
	original, _, cookies, oldRoom, oldGame := connectedRecoveryGame(t, file)
	id := oldRoom.PlayerOrder[0]
	completeRecoveryGame(t, oldGame, original.sessionManager, id)
	original.connectionMu.Lock()
	players := make([]types.ClientInterface, 3)
	for i, playerID := range oldRoom.PlayerOrder {
		players[i] = original.GetClientByID(playerID)
	}
	newRoom, err := original.roomManager.CreateMatchedRoom(players)
	require.NoError(t, err)
	newGame := session.NewGameSession(newRoom, original.store, original.config.Game)
	original.handler.SetGameSession(newRoom.Code, newGame)
	newGame.Start()
	original.connectionMu.Unlock()
	expected := newGame.BuildGameStateDTO(id, original.sessionManager)
	original.SuspendRecovery()

	restarted, web := identityServer(t, file)
	require.Len(t, restarted.handler.GameSessions(), 2)
	require.Equal(t, newRoom.Code, restarted.sessionManager.Snapshot(id).RoomCode)
	retained := restarted.roomManager.GetRoom(oldRoom.Code)
	require.NotNil(t, retained)
	placeholder := retained.Players[id].Client
	require.Equal(t, oldRoom.Code, placeholder.GetRoom())
	// This is the expiry cleanup's exact client operation. Its local RoomID
	// still names A, while the shared identity has already been restored to B.
	placeholder.SetRoom("")
	require.Empty(t, placeholder.GetRoom())
	require.Equal(t, newRoom.Code, restarted.sessionManager.Snapshot(id).RoomCode)
	require.Empty(t, restarted.sessionManager.Snapshot(id).LastRoomCode)

	conn, _ := dialIdentity(t, web.URL, cookies[0])
	recovered := receivePayload[protocol.ReconnectedPayload](t, conn, protocol.MsgReconnected)
	require.Equal(t, newRoom.Code, recovered.RoomCode)
	require.Equal(t, expected.GameID, recovered.GameState.GameID)
	require.Equal(t, expected.Hand, recovered.GameState.Hand)
	sendIdentityMessage(t, conn, protocol.MsgPracticeMatch, nil)
	receivePayload[protocol.ErrorPayload](t, conn, protocol.MsgError)
	require.Equal(t, 1, restarted.roomManager.GetActiveGamesCount())
}

func TestPendingSettlementSurvivesRestartAndReconnect(t *testing.T) {
	file := testutil.NewSQLite(t)
	original, web, cookies, r, gs := connectedRecoveryGame(t, file)
	playerID := r.PlayerOrder[0]
	file.Exec(t, "CREATE TRIGGER fail_score BEFORE INSERT ON standings WHEN new.player=(SELECT id FROM guests ORDER BY rowid LIMIT 1 OFFSET 2) BEGIN SELECT RAISE(ABORT,'invalid stats'); END")
	completeRecoveryGame(t, gs, original.sessionManager, playerID)
	gameID := gs.BuildGameStateDTO(playerID, original.sessionManager).GameID
	require.Error(t, original.store.DrainSettlements(t.Context()))
	status := func(server *Server, cookie *http.Cookie) int {
		req := httptest.NewRequest(http.MethodGet, "/api/points/"+gameID, http.NoBody)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res := httptest.NewRecorder()
		server.routes().ServeHTTP(res, req)
		return res.Code
	}
	require.Equal(t, http.StatusAccepted, status(original, cookies[0]))
	require.Equal(t, http.StatusUnauthorized, status(original, nil))
	_, outsider := dialIdentity(t, web.URL, nil)
	require.Equal(t, http.StatusNotFound, status(original, outsider[0]))
	original.SuspendRecovery()

	restarted, reopened := identityServer(t, file)
	conn, _ := dialIdentity(t, reopened.URL, cookies[0])
	recovered := receivePayload[protocol.ReconnectedPayload](t, conn, protocol.MsgReconnected)
	require.Equal(t, gameID, recovered.GameState.GameID)
	result := receivePayload[protocol.GameOverPayload](t, conn, protocol.MsgGameOver)
	require.Equal(t, gameID, result.GameID)
	require.Equal(t, http.StatusAccepted, status(restarted, cookies[0]))
	file.Exec(t, "DROP TRIGGER fail_score")
	require.Eventually(t, func() bool { return status(restarted, cookies[0]) == http.StatusNoContent }, 5*time.Second, 20*time.Millisecond)
	for _, score := range result.Scores {
		stats, err := restarted.store.GetPlayerStats(t.Context(), score.PlayerID)
		require.NoError(t, err)
		require.NotNil(t, stats)
		require.Equal(t, score.Score, stats.Score)
		require.Equal(t, 1, stats.TotalGames)
	}
}

func TestFailedRecoveryClosesSocketAndRetryRestoresSnapshot(t *testing.T) {
	for _, pendingBeforeReplacement := range []bool{true, false} {
		t.Run(fmt.Sprintf("pending_before_replacement=%v", pendingBeforeReplacement), func(t *testing.T) {
			file := testutil.NewSQLite(t)
			s, web, cookies, r, gs := connectedRecoveryGame(t, file)
			id := r.PlayerOrder[0]
			expected := gs.BuildGameStateDTO(id, s.sessionManager)
			previous := s.GetClientByID(id)
			file.FailWrites(t, pendingBeforeReplacement)
			previous.Close()
			require.Eventually(t, func() bool { return s.GetClientByID(id) == nil }, time.Second, time.Millisecond)
			file.FailWrites(t, true)

			failed, _ := dialIdentity(t, web.URL, cookies[0])
			receivePayload[protocol.ConnectedPayload](t, failed, protocol.MsgConnected)
			receivePayload[protocol.ErrorPayload](t, failed, protocol.MsgError)
			_, _, err := failed.ReadMessage()
			require.True(t, websocket.IsCloseError(err, websocket.CloseNormalClosure), "failed recovery must trigger automatic reconnect, got %v", err)
			require.Eventually(t, func() bool { return s.GetClientByID(id) == nil }, time.Second, time.Millisecond)
			require.Equal(t, r.Code, s.sessionManager.Snapshot(id).RoomCode)
			r.WithReadLock(func() {
				if pendingBeforeReplacement {
					require.Same(t, previous, r.Players[id].Client)
				} else {
					require.NotSame(t, previous, r.Players[id].Client)
				}
			})

			file.FailWrites(t, false)
			retry, _ := dialIdentity(t, web.URL, cookies[0])
			restored := receivePayload[protocol.ReconnectedPayload](t, retry, protocol.MsgReconnected)
			require.Equal(t, r.Code, restored.RoomCode)
			require.Equal(t, expected.GameID, restored.GameState.GameID)
			require.Equal(t, expected.Hand, restored.GameState.Hand)
			r.Broadcast(codec.MustNewMessage(protocol.MsgPong, protocol.PongPayload{ServerTimestamp: 123}))
			received := receivePayload[protocol.PongPayload](t, retry, protocol.MsgPong)
			require.EqualValues(t, 123, received.ServerTimestamp, "broadcasts must reach the replacement socket")
		})
	}
}

func TestReconnectClearsMissingRoomAssociation(t *testing.T) {
	s, web := identityServer(t, testutil.NewSQLite(t))
	first, cookies := dialIdentity(t, web.URL, nil)
	identity := receivePayload[protocol.ConnectedPayload](t, first, protocol.MsgConnected)
	s.sessionManager.SetRoom(identity.PlayerID, "missing-room")
	retry, _ := dialIdentity(t, web.URL, cookies[0])
	restored := receivePayload[protocol.ReconnectedPayload](t, retry, protocol.MsgReconnected)
	require.Empty(t, restored.RoomCode)
	require.Empty(t, s.sessionManager.Snapshot(identity.PlayerID).RoomCode)
}
