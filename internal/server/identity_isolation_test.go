package server

import (
	"context"
	"database/sql/driver"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"modernc.org/sqlite"

	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/protocol/codec"
	"github.com/palemoky/fight-the-landlord/internal/storage"
	"github.com/palemoky/fight-the-landlord/internal/testutil"
)

// Block a real standings read while other identities use the same WAL database.
var slowPlayers sync.Map

type blockedRead struct {
	entered, release chan struct{}
	once             sync.Once
}

func init() {
	sqlite.MustRegisterScalarFunction("wait_for_player", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		if v, ok := slowPlayers.Load(args[0]); ok {
			h := v.(*blockedRead)
			h.once.Do(func() { close(h.entered) })
			<-h.release
		}
		return args[0], nil
	})
}

func TestSlowSQLiteQueryDoesNotBlockOtherIdentity(t *testing.T) {
	for _, query := range []protocol.MessageType{protocol.MsgGetStats, protocol.MsgGetLeaderboard} {
		t.Run(string(query), func(t *testing.T) {
			file := testutil.NewSQLite(t)
			s, web := identityServer(t, file)
			a, aCookies := dialIdentity(t, web.URL, nil)
			identityA := receivePayload[protocol.ReconnectedPayload](t, a, protocol.MsgReconnected)
			oldA := s.GetClientByID(identityA.PlayerID).(*Client)
			b, cookies := dialIdentity(t, web.URL, nil)
			identityB := receivePayload[protocol.ReconnectedPayload](t, b, protocol.MsgReconnected)
			require.NoError(t, s.store.RecordGameResultOnce(context.Background(), storage.GameResult{GameID: "seed", PlayerID: identityA.PlayerID, PlayerName: "A", IsWinner: true, Score: 2, EndedAt: time.Now()}))
			hook := &blockedRead{entered: make(chan struct{}), release: make(chan struct{})}
			slowPlayers.Store(identityA.PlayerID, hook)
			defer slowPlayers.Delete(identityA.PlayerID)
			file.Exec(t, "ALTER TABLE standings RENAME TO scores")
			file.Exec(t, "CREATE VIEW standings AS SELECT * FROM scores WHERE wait_for_player(player)=player")
			defer close(hook.release)
			var payload any
			if query == protocol.MsgGetLeaderboard {
				payload = protocol.GetLeaderboardPayload{Type: "total", Limit: 10}
			}
			sendIdentityMessage(t, a, query, payload)
			select {
			case <-hook.entered:
			case <-time.After(time.Second):
				t.Fatal("query never reached SQLite")
			}
			// A's SQLite call stays blocked for all of B's operations, including
			// replacement and disconnect, not merely a read-only heartbeat.
			sendIdentityMessage(t, b, protocol.MsgPing, protocol.PingPayload{Timestamp: 123})
			require.NoError(t, b.SetReadDeadline(time.Now().Add(time.Second)))
			_, data, err := b.ReadMessage()
			require.NoError(t, err, "another identity must not wait for the query")
			msg, err := codec.Decode(data)
			require.NoError(t, err)
			require.Equal(t, protocol.MsgPong, msg.Type)
			codec.PutMessage(msg)
			sendIdentityMessage(t, b, protocol.MsgCreateRoom, nil)
			created := receivePayload[protocol.RoomCreatedPayload](t, b, protocol.MsgRoomCreated)
			next, _ := dialIdentity(t, web.URL, cookies[0])
			restored := receivePayload[protocol.ReconnectedPayload](t, next, protocol.MsgReconnected)
			require.Equal(t, created.RoomCode, restored.RoomCode)
			require.NoError(t, next.Close())
			require.Eventually(t, func() bool { return !s.sessionManager.IsOnline(identityB.PlayerID) }, time.Second, time.Millisecond)
			// Even the querying identity can refresh while its old query is blocked.
			// The displaced socket must still be unable to mutate room/match state.
			replacement, _ := dialIdentity(t, web.URL, aCookies[0])
			recovered := receivePayload[protocol.ReconnectedPayload](t, replacement, protocol.MsgReconnected)
			require.Equal(t, identityA.PlayerID, recovered.PlayerID)
			oldA.handleMessage(codec.MustNewMessage(protocol.MsgCreateRoom, nil))
			oldA.handleMessage(codec.MustNewMessage(protocol.MsgQuickMatch, nil))
			require.Empty(t, s.GetClientByID(identityA.PlayerID).GetRoom())
			require.Zero(t, s.matcher.GetQueueLength())
		})
	}
}
