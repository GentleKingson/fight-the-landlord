package handler

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/protocol/codec"
	"github.com/palemoky/fight-the-landlord/internal/storage"
	"github.com/palemoky/fight-the-landlord/internal/testutil"
)

func TestHandleGetLeaderboard_ForwardsTypeOffsetAndNormalizesUnknownType(t *testing.T) {
	mr, err := miniredis.Run()
	require.NoError(t, err)
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = rdb.Close() }()

	ldb := storage.NewLeaderboardManager(rdb)
	ctx := context.Background()

	// Historical player only in total leaderboard
	require.NoError(t, ldb.RecordGameResultOnce(ctx, storage.GameResult{
		GameID: "old", PlayerID: "legacy", PlayerName: "Legacy", IsWinner: true, Score: 200, EndedAt: time.Now().AddDate(0, 0, -14),
	}))

	// Active today/weekly players
	require.NoError(t, ldb.RecordGameResultOnce(ctx, storage.GameResult{GameID: "new", PlayerID: "p1", PlayerName: "Alice", IsLandlord: true, IsWinner: true, Score: 30, EndedAt: time.Now()}))
	require.NoError(t, ldb.RecordGameResultOnce(ctx, storage.GameResult{GameID: "new", PlayerID: "p2", PlayerName: "Bob", IsWinner: true, Score: 15, EndedAt: time.Now()}))

	h := NewHandler(HandlerDeps{Leaderboard: ldb})
	client := testutil.NewSimpleClient("p1", "Alice")

	// 1. Daily offset=1 limit=1 returns Rank=2 (Bob) and Type="daily"
	h.Handle(client, codec.MustNewMessage(protocol.MsgGetLeaderboard, protocol.GetLeaderboardPayload{
		Type:   "daily",
		Offset: 1,
		Limit:  1,
	}))
	msgs := client.Messages
	require.Len(t, msgs, 1)
	dailyRes, err := codec.ParsePayload[protocol.LeaderboardResultPayload](msgs[0])
	require.NoError(t, err)
	require.Equal(t, "daily", dailyRes.Type)
	require.Len(t, dailyRes.Entries, 1)
	require.Equal(t, "p2", dailyRes.Entries[0].PlayerID)
	require.Equal(t, 2, dailyRes.Entries[0].Rank)

	// 2. Unknown Type normalizes to "total" in both query and response payload
	h.Handle(client, codec.MustNewMessage(protocol.MsgGetLeaderboard, protocol.GetLeaderboardPayload{
		Type:   "bogus",
		Offset: 0,
		Limit:  2,
	}))
	msgs = client.Messages
	require.Len(t, msgs, 2)
	totalRes, err := codec.ParsePayload[protocol.LeaderboardResultPayload](msgs[1])
	require.NoError(t, err)
	require.Equal(t, "total", totalRes.Type)
	require.Len(t, totalRes.Entries, 2)
	require.Equal(t, "legacy", totalRes.Entries[0].PlayerID)
	require.Equal(t, 1, totalRes.Entries[0].Rank)
	require.Equal(t, "p1", totalRes.Entries[1].PlayerID)
	require.Equal(t, 2, totalRes.Entries[1].Rank)
}
