package storage

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/assert"
)

func newTestLeaderboardManager(t *testing.T) (*LeaderboardManager, *miniredis.Miniredis) {
	t.Helper()
	store, mr := newTestRedisStore(t)
	return NewLeaderboardManager(store.client), mr
}

func testResult(game, player string, landlord bool, delta int) GameResult {
	return GameResult{GameID: game, PlayerID: player, PlayerName: player, IsLandlord: landlord,
		IsWinner: delta > 0, Score: delta, EndedAt: time.Now()}
}

func TestLeaderboard_RecordGameResult_NewPlayer(t *testing.T) {
	t.Parallel()

	lm, mr := newTestLeaderboardManager(t)
	defer mr.Close()
	ctx := context.Background()

	// Record result for new player
	// Landlord, Win
	err := lm.RecordGameResultOnce(ctx, testResult("first", "p1", true, 30))
	assert.NoError(t, err)

	stats, err := lm.GetPlayerStats(ctx, "p1")
	assert.NoError(t, err)

	assert.Equal(t, "p1", stats.PlayerID)
	assert.Equal(t, 1, stats.TotalGames)
	assert.Equal(t, 1, stats.Wins)
	assert.Equal(t, 1, stats.LandlordGames)
	assert.Equal(t, 1, stats.LandlordWins)
	assert.Equal(t, 30, stats.Score)
	assert.Equal(t, 1, stats.CurrentStreak)
}

func TestLeaderboard_RecordGameResult_Update(t *testing.T) {
	t.Parallel()

	lm, mr := newTestLeaderboardManager(t)
	defer mr.Close()
	ctx := context.Background()

	// Initial record (Farmer Win) -> Score 15
	err := lm.RecordGameResultOnce(ctx, testResult("first", "p1", false, 15))
	assert.NoError(t, err)

	// Negative balances are not clamped.
	err = lm.RecordGameResultOnce(ctx, testResult("second", "p1", true, -20))
	assert.NoError(t, err)

	stats, err := lm.GetPlayerStats(ctx, "p1")
	assert.NoError(t, err)

	assert.Equal(t, 2, stats.TotalGames)
	assert.Equal(t, 1, stats.Wins)
	assert.Equal(t, 1, stats.Losses)
	assert.Equal(t, -5, stats.Score)
	assert.Equal(t, -1, stats.CurrentStreak)
}

func TestLeaderboard_StreakWithoutScoreBonus(t *testing.T) {
	t.Parallel()

	lm, mr := newTestLeaderboardManager(t)
	defer mr.Close()
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		err := lm.RecordGameResultOnce(ctx, testResult(strconv.Itoa(i), "p1", false, 4))
		assert.NoError(t, err)
	}

	stats, _ := lm.GetPlayerStats(ctx, "p1")

	assert.Equal(t, 12, stats.Score)
	assert.Equal(t, 3, stats.CurrentStreak)
}

func TestLeaderboard_GetLeaderboard(t *testing.T) {
	t.Parallel()

	lm, mr := newTestLeaderboardManager(t)
	defer mr.Close()
	ctx := context.Background()

	// Create p1: Score 30 (present in total/daily/weekly)
	err := lm.RecordGameResultOnce(ctx, testResult("first", "p1", true, 30))
	assert.NoError(t, err)
	// A prior win puts p2 above p1 on the total board, but not on either period board.
	priorWin := testResult("prior", "p2", false, 64)
	priorWin.EndedAt = priorWin.EndedAt.AddDate(0, 0, -14)
	assert.NoError(t, lm.RecordGameResultOnce(ctx, priorWin))
	err = lm.RecordGameResultOnce(ctx, testResult("first", "p2", false, -4))
	assert.NoError(t, err)

	// Seed a historical player only on total leaderboard (not active today/this week)
	old := testResult("old", "p0", true, 100)
	old.EndedAt = old.EndedAt.AddDate(0, 0, -14)
	assert.NoError(t, lm.RecordGameResultOnce(ctx, old))

	entries, err := lm.GetLeaderboard(ctx, "total", 0, 10)
	assert.NoError(t, err)
	assert.Len(t, entries, 3)
	assert.Equal(t, "p0", entries[0].PlayerID)
	assert.Equal(t, 1, entries[0].Rank)
	assert.Equal(t, "p2", entries[1].PlayerID)
	assert.Equal(t, 60, entries[1].Score)
	assert.Equal(t, 50.0, entries[1].WinRate)
	assert.Equal(t, 2, entries[1].Rank)
	assert.Equal(t, "p1", entries[2].PlayerID)
	assert.Equal(t, 3, entries[2].Rank)

	// Offset pagination preserves global Rank (offset + i + 1)
	paged, err := lm.GetLeaderboard(ctx, "total", 1, 2)
	assert.NoError(t, err)
	assert.Len(t, paged, 2)
	assert.Equal(t, "p2", paged[0].PlayerID)
	assert.Equal(t, 2, paged[0].Rank)
	assert.Equal(t, "p1", paged[1].PlayerID)
	assert.Equal(t, 3, paged[1].Rank)

	// Daily & weekly leaderboards only include players updated in that period
	daily, err := lm.GetLeaderboard(ctx, "daily", 0, 10)
	assert.NoError(t, err)
	assert.Len(t, daily, 2)
	assert.Equal(t, "p1", daily[0].PlayerID)
	assert.Equal(t, 1, daily[0].Rank)

	weekly, err := lm.GetLeaderboard(ctx, "weekly", 1, 1)
	assert.NoError(t, err)
	assert.Len(t, weekly, 1)
	assert.Equal(t, "p2", weekly[0].PlayerID)
	assert.Equal(t, 2, weekly[0].Rank)
	for _, row := range []*LeaderboardEntry{daily[1], weekly[0]} {
		assert.Equal(t, -4, row.Score)
		assert.Zero(t, row.Wins)
		assert.Zero(t, row.WinRate)
	}
}

func TestLeaderboard_GetPlayerRank(t *testing.T) {
	t.Parallel()

	lm, mr := newTestLeaderboardManager(t)
	defer mr.Close()
	ctx := context.Background()

	err := lm.RecordGameResultOnce(ctx, testResult("first", "p1", true, 30))
	assert.NoError(t, err)
	err = lm.RecordGameResultOnce(ctx, testResult("first", "p2", false, 15))
	assert.NoError(t, err)

	rank, err := lm.GetPlayerRank(ctx, "p1")
	assert.NoError(t, err)
	assert.Equal(t, int64(1), rank)

	rank, err = lm.GetPlayerRank(ctx, "p2")
	assert.NoError(t, err)
	assert.Equal(t, int64(2), rank)

	_, err = lm.GetPlayerRank(ctx, "p3")
	assert.NoError(t, err) // Returns -1, nil if not exists (based on implementation)
	// Wait, let's verify GetPlayerRank implementation returns -1 or error for nil
	// Implementation: if err == redis.Nil return -1, nil.
}
