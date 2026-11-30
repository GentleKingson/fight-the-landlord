package storage

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/palemoky/fight-the-landlord/internal/protocol"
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

func terminalRecord(t *testing.T, id string, at time.Time, legacy, practice, landlordWins bool) *GameRecord {
	t.Helper()
	record := testGameRecord(id, 1)
	record.Ended, record.ExpiresAt = true, at.Add(time.Minute)
	landlord, human := true, false
	players := []settlementSeat{
		{ID: "a", Name: "a", IsLandlord: &landlord, IsBot: &human, Hand: []protocol.CardInfo{{Rank: 3}}},
		{ID: "b", Name: "b", IsLandlord: &human, IsBot: &human},
		{ID: "c", Name: "c", IsLandlord: &human, IsBot: &practice, Hand: []protocol.CardInfo{{Rank: 4}}},
	}
	winner, spring, bid, mult, delta := "b", "anti_spring", 2, 4, -8
	if landlordWins {
		winner, spring, bid, mult, delta = "a", "", 1, 1, 2
		players[0].Hand, players[1].Hand = nil, players[0].Hand
	}
	result := protocol.GameOverPayload{WinnerID: winner, WinnerName: winner, IsLandlord: landlordWins,
		Multiplier: mult, SpringType: spring, BaseScore: 1, BidMultiplier: bid, Ranked: !practice}
	for i, p := range players {
		score := []int{delta, -delta / 2, -delta / 2}[i]
		result.Scores = append(result.Scores, protocol.PlayerScore{PlayerID: p.ID, PlayerName: p.Name, IsLandlord: *p.IsLandlord, Score: score})
		result.PlayerHands = append(result.PlayerHands, protocol.PlayerHand{PlayerID: p.ID, PlayerName: p.Name, Cards: p.Hand})
		if !*p.IsBot && (legacy || !practice) {
			row := testResult(id, p.ID, *p.IsLandlord, score)
			row.EndedAt = at
			if legacy {
				row.Score, row.EndedAt = 0, time.Time{}
			}
			record.Results = append(record.Results, row)
		}
	}
	if legacy {
		result.BaseScore, result.BidMultiplier, result.Ranked = 0, 0, false
	}
	other := "a"
	if landlordWins {
		other = "b"
	}
	state, err := json.Marshal(map[string]any{
		"EndedAt": at, "Players": players, "LastResult": result, "BidMultiplier": bid,
		"LandlordPlays": 1, "FarmerPlays": 1,
		"PublicPlays": []protocol.PublicPlay{{Type: "play", PlayerID: other}, {Type: "play", PlayerID: winner}},
		"Bids":        []protocol.BidResultPayload{{IsGrab: bid == 2, Bid: true}},
	})
	require.NoError(t, err)
	record.State = state
	return record
}

func TestDurableSettlementOutboxSurvivesRepeatedRecovery(t *testing.T) {
	store, mr := newTestRedisStore(t)
	defer mr.Close()
	lb := NewLeaderboardManager(store.client)
	ctx := context.Background()
	boundary := time.Date(2024, 12, 29, 16, 0, 0, 0, time.UTC) // Hong Kong Monday midnight, ISO week 1 of 2025.
	for i, id := range []string{"first", "second"} {
		record := terminalRecord(t, id, boundary.Add(time.Duration(i-1)*time.Second), false, false, i == 1)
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
	status, err := store.PointsStatus(ctx, "first", "a")
	require.NoError(t, err)
	require.Equal(t, "pending", status)
	require.NoError(t, mr.Set(playerStatsKey+"c", "malformed stats")) // Fail on the last seat after staging the others.
	require.Error(t, store.DrainSettlements(ctx))
	for _, key := range []string{playerStatsKey + "a", playerStatsKey + "b", leaderboardKey, resultMarker("first", "a")} {
		require.False(t, mr.Exists(key), key)
	}
	require.Equal(t, "pending", mr.HGet(gameKeyPrefix+"first", "settlement"))
	mr.Del(playerStatsKey + "c")
	require.NoError(t, NewRedisStore(store.client).DrainSettlements(ctx))
	stats, err := lb.GetPlayerStats(ctx, "a")
	require.NoError(t, err)
	require.Equal(t, -6, stats.Score)
	require.Equal(t, 1, stats.CurrentStreak)
	for board, want := range map[string]int{
		dailyLeaderboard + "2024-12-29": -8, weeklyLeaderboard + "2024-W52": -8,
		dailyLeaderboard + "2024-12-30": 2, weeklyLeaderboard + "2025-W01": 2,
	} {
		score, err := mr.ZScore(board, "a")
		require.NoError(t, err)
		require.EqualValues(t, want, score)
	}
	// Replay a stale queue left by a pre-atomic writer; permanent markers still fence it.
	mr.FastForward(48 * time.Hour)
	_, err = store.client.Do(ctx, "ZADD", pendingGamesKey, 1, "first", 2, "second").Result()
	require.NoError(t, err)
	require.NoError(t, store.DrainSettlements(ctx))
	after, err := lb.GetPlayerStats(ctx, "a")
	require.NoError(t, err)
	require.Equal(t, stats, after)
	first, err := store.LoadGame(ctx, "first")
	require.NoError(t, err)
	require.NoError(t, store.DeleteExpiredGame(ctx, first))
	status, err = store.PointsStatus(ctx, "first", "a")
	require.NoError(t, err)
	require.Equal(t, "credited", status)
	status, err = store.PointsStatus(ctx, "first", "not-a-seat")
	require.NoError(t, err)
	require.Empty(t, status)
}

func TestLegacyPendingSettlements(t *testing.T) {
	for _, kind := range []string{"ranked", "practice", "invalid"} {
		t.Run(kind, func(t *testing.T) {
			store, mr := newTestRedisStore(t)
			defer mr.Close()
			ctx := context.Background()
			at := time.Date(2024, 12, 29, 16, 0, 0, 0, time.UTC)
			record := terminalRecord(t, "old", at, true, kind == "practice", false)
			if kind == "ranked" {
				record.Results = record.Results[:1] // Other seats recover from the legacy snapshot.
			}
			if kind == "invalid" {
				record.State = json.RawMessage(strings.ReplaceAll(string(record.State), `"score":4`, `"score":5`))
			}
			data, err := json.Marshal(record)
			require.NoError(t, err)
			require.NoError(t, store.client.HSet(ctx, gameKeyPrefix+"old", "revision", 1, "data", data, "settlement", "pending").Err())
			require.NoError(t, store.client.Do(ctx, "ZADD", pendingGamesKey, 1, "old").Err())
			require.NoError(t, mr.Set("result:recorded:old:a", "old-marker"))
			require.NoError(t, mr.Set("player:stats:a", `{"score":30}`))
			lb := NewLeaderboardManager(store.client)
			if kind == "invalid" {
				require.Error(t, store.DrainSettlements(ctx))
				require.Equal(t, "pending", mr.HGet(gameKeyPrefix+"old", "settlement"))
				require.False(t, mr.Exists(leaderboardKey))
				return
			}
			if kind == "ranked" {
				// Pre-atomic worker got as far as the first seat on the new ledger.
				row := testResult("old", "a", true, -8)
				row.EndedAt = at
				require.NoError(t, lb.RecordGameResultOnce(ctx, row))
				for _, player := range []string{"a", "b"} {
					status, err := store.PointsStatus(ctx, "old", player)
					require.NoError(t, err)
					require.Equal(t, "pending", status)
				}
			}
			record.Revision++ // Presence changes keep the old-format results.
			require.NoError(t, store.SaveGame(ctx, record))
			require.NoError(t, store.DrainSettlements(ctx))
			require.Equal(t, "done", mr.HGet(gameKeyPrefix+"old", "settlement"))
			if kind == "practice" {
				require.False(t, mr.Exists(leaderboardKey))
				return
			}
			for id, want := range map[string]int{"a": -8, "b": 4, "c": 4} {
				stats, err := lb.GetPlayerStats(ctx, id)
				require.NoError(t, err)
				require.Equal(t, want, stats.Score)
				require.Equal(t, 1, stats.TotalGames)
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

func TestSaveGameRejectsCorruptTerminalSnapshots(t *testing.T) {
	store, mr := newTestRedisStore(t)
	defer mr.Close()
	for _, tc := range []struct{ name, from, to string }{
		{"zero-sum with unequal farmers", `"score":4`, `"score":3`},
		{"wrong winner alignment", `"winner_id":"b"`, `"winner_id":"c"`},
		{"wrong bid multiplier", `"bid_multiplier":2`, `"bid_multiplier":8`},
		{"wrong spring", `"spring_type":"anti_spring"`, `"spring_type":"spring"`},
		{"removed hand", `"player_hands":`, `"missing_hands":`},
		{"bot marked ranked", `"IsBot":false`, `"IsBot":true`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := terminalRecord(t, "bad", time.Now(), false, false, false)
			state := strings.Replace(string(record.State), tc.from, tc.to, 1)
			require.NotEqual(t, string(record.State), state)
			if tc.name == "zero-sum with unequal farmers" {
				state = strings.Replace(state, `"score":4`, `"score":5`, 1)
				record.Results[1].Score, record.Results[2].Score = 3, 5
			}
			record.State = json.RawMessage(state)
			require.Error(t, store.SaveGame(t.Context(), record))
			require.False(t, mr.Exists(gameKeyPrefix+record.ID))
			require.False(t, mr.Exists(pendingGamesKey))
		})
	}
}
