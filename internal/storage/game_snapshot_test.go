package storage

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func testGameRecord(id string, revision int64) *GameRecord {
	return &GameRecord{Version: 2, ID: id, RoomCode: "123456", Revision: revision, SavedAt: time.Now(), State: json.RawMessage(`{}`)}
}

func TestGameSnapshotRejectsStaleAndConflictingWrites(t *testing.T) {
	store, mr := newTestRedisStore(t)
	defer mr.Close()
	ctx := context.Background()
	first := testGameRecord("game", 1)
	require.NoError(t, store.SaveGame(ctx, first))
	require.NoError(t, store.SaveGame(ctx, first), "lost responses can retry the identical candidate")
	next := testGameRecord("game", 2)
	require.NoError(t, store.SaveGame(ctx, next))
	require.ErrorIs(t, store.SaveGame(ctx, first), ErrStaleGame)
	conflicting := *next
	conflicting.State = json.RawMessage(`{"different":true}`)
	require.ErrorIs(t, store.SaveGame(ctx, &conflicting), ErrStaleGame)
	loaded, err := store.LoadGame(ctx, "game")
	require.NoError(t, err)
	require.Equal(t, next.State, loaded.State)
	mr.SetError("ERR unavailable")
	require.Error(t, store.SaveGame(ctx, testGameRecord("game", 3)))
	mr.SetError("")
	loaded, err = store.LoadGame(ctx, "game")
	require.NoError(t, err)
	require.EqualValues(t, 2, loaded.Revision)
}

func TestDurableSettlementOutboxSurvivesRepeatedRecovery(t *testing.T) {
	store, mr := newTestRedisStore(t)
	defer mr.Close()
	lb := NewLeaderboardManager(store.client)
	ctx := context.Background()
	for i, delta := range []int{-8, 2} {
		id := []string{"first", "second"}[i]
		record := testGameRecord(id, 1)
		record.Ended, record.ExpiresAt = true, time.Now().Add(-time.Minute)
		record.Results = []GameResult{testResult(id, "player", true, delta), testResult(id, "left", false, -delta/2), testResult(id, "right", false, -delta/2)}
		for i := range record.Results {
			record.Results[i].EndedAt = record.SavedAt
		}
		if i == 0 {
			require.NoError(t, mr.Set(pendingGamesKey, "invalid queue type"))
			require.Error(t, store.SaveGame(ctx, record))
			loaded, err := store.LoadGame(ctx, id)
			require.NoError(t, err)
			require.Nil(t, loaded, "a retry must not mistake an unqueued terminal revision for a committed game")
			mr.Del(pendingGamesKey)
		}
		require.NoError(t, store.SaveGame(ctx, record))
		require.NoError(t, store.DeleteExpiredGame(ctx, record))
		kept, err := store.LoadGame(ctx, id)
		require.NoError(t, err)
		require.NotNil(t, kept, "room expiration must not discard a pending settlement")
	}
	mr.SetError("ERR unavailable")
	require.Error(t, store.DrainSettlements(ctx, lb))
	mr.SetError("")
	require.NoError(t, store.DrainSettlements(ctx, lb))
	stats, err := lb.GetPlayerStats(ctx, "player")
	require.NoError(t, err)
	require.Equal(t, -6, stats.Score)
	require.Equal(t, 1, stats.CurrentStreak)
	// Simulate a crash after committing statistics but before acknowledging the
	// outbox, then a much later recovery. Deduplication must not expire after 24h.
	mr.FastForward(48 * time.Hour)
	_, err = store.client.Do(ctx, "ZADD", pendingGamesKey, 1, "first", 2, "second").Result()
	require.NoError(t, err)
	for range 3 {
		require.NoError(t, store.DrainSettlements(ctx, NewLeaderboardManager(store.client)))
	}
	after, err := lb.GetPlayerStats(ctx, "player")
	require.NoError(t, err)
	require.Equal(t, stats, after)
}

func TestLegacyPendingSettlements(t *testing.T) {
	const legacyState = `{"EndedAt":"2024-12-29T16:00:00Z","Players":[{"ID":"a","IsBot":false},{"ID":"b","IsBot":false},{"ID":"c","IsBot":false}],"LastResult":{"scores":[{"player_id":"a","is_landlord":true,"score":-8},{"player_id":"b","is_landlord":false,"score":4},{"player_id":"c","is_landlord":false,"score":4}]}}`
	for _, tc := range []struct {
		name  string
		state string
	}{
		{"ranked", legacyState},
		{"mixed", strings.Replace(legacyState, `"IsBot":false`, `"IsBot":true`, 1)},
		{"invalid", strings.Replace(legacyState, `"score":4`, `"unavailable":4`, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, mr := newTestRedisStore(t)
			defer mr.Close()
			ctx := context.Background()
			record := testGameRecord("old", 1)
			record.Ended, record.State = true, json.RawMessage(tc.state)
			record.Results = []GameResult{{GameID: "old", PlayerID: "b", IsWinner: true}}
			data, err := json.Marshal(record)
			require.NoError(t, err)
			require.NoError(t, store.client.HSet(ctx, gameKeyPrefix+"old", "revision", 1, "data", data, "settlement", "pending").Err())
			require.NoError(t, store.client.Do(ctx, "ZADD", pendingGamesKey, 1, "old").Err())
			require.NoError(t, mr.Set("result:recorded:old:a", "old-marker"))
			require.NoError(t, mr.Set("player:stats:a", `{"score":30}`))
			lb := NewLeaderboardManager(store.client)
			if tc.name == "invalid" {
				require.Error(t, store.DrainSettlements(ctx, lb))
				require.Equal(t, "pending", mr.HGet(gameKeyPrefix+"old", "settlement"))
				require.False(t, mr.Exists(leaderboardKey))
				return
			}
			record.Revision++ // Presence changes keep the old-format results.
			require.NoError(t, store.SaveGame(ctx, record))
			require.NoError(t, store.DrainSettlements(ctx, lb))
			require.Equal(t, "done", mr.HGet(gameKeyPrefix+"old", "settlement"))
			if tc.name == "mixed" {
				require.False(t, mr.Exists(leaderboardKey))
				return
			}
			for id, want := range map[string]int{"a": -8, "b": 4, "c": 4} {
				stats, err := lb.GetPlayerStats(ctx, id)
				require.NoError(t, err)
				require.Equal(t, want, stats.Score)
				for _, board := range []string{dailyLeaderboard + "2024-12-30", weeklyLeaderboard + "2025-W01"} {
					score, err := mr.ZScore(board, id)
					require.NoError(t, err)
					require.Equal(t, float64(want), score)
				}
			}
			old, err := mr.Get("player:stats:a")
			require.NoError(t, err)
			require.Equal(t, `{"score":30}`, old)
			marker, err := mr.Get("result:recorded:old:a")
			require.NoError(t, err)
			require.Equal(t, "old-marker", marker)
		})
	}
}
