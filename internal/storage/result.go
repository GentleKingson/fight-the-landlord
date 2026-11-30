package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// GameResult is an immutable per-player settlement from an all-human game.
// Score is the signed game delta, not a lifetime total. EndedAt selects the
// period even if the durable outbox is drained long after the game ends.
type GameResult struct {
	GameID     string
	PlayerID   string
	PlayerName string
	IsLandlord bool
	IsWinner   bool
	Score      int
	EndedAt    time.Time
}

func (r GameResult) validate(gameID string) error {
	if r.GameID == "" || r.GameID != gameID || r.PlayerID == "" || r.EndedAt.IsZero() || r.Score == 0 || r.IsWinner != (r.Score > 0) {
		return fmt.Errorf("invalid settlement game=%q player=%q: expected matching game, player, finish time and signed win/loss delta", gameID, r.PlayerID)
	}
	return nil
}

// Redis does not roll back earlier commands on a script/EXEC error. Read all
// typed keys and encode both period rows before the first write, so an invalid
// counter/index cannot partially update stats and then set the retry marker.
var recordResultScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 1 then return 0 end
local id, name = ARGV[1], ARGV[2]
local landlord, win = ARGV[3] == '1', tonumber(ARGV[4])
local delta, ended = tonumber(ARGV[5]), tonumber(ARGV[6])
local raw = redis.call('GET', KEYS[2])
local s = raw and cjson.decode(raw) or {
  player_id=id, created_at=ended, total_games=0, wins=0, losses=0, score=0,
  landlord_games=0, landlord_wins=0, farmer_games=0, farmer_wins=0,
  current_streak=0, max_win_streak=0
}
s.player_name, s.last_played_at = name, ended
s.total_games, s.score = s.total_games + 1, s.score + delta
local role = landlord and 'landlord' or 'farmer'
s[role..'_games'] = s[role..'_games'] + 1
s[role..'_wins'] = s[role..'_wins'] + win
s.wins, s.losses = s.wins + win, s.losses + 1 - win
if win == 1 then s.current_streak = math.max(1, s.current_streak + 1)
else s.current_streak = math.min(-1, s.current_streak - 1) end
s.max_win_streak = math.max(s.max_win_streak, s.current_streak)
local stats = cjson.encode(s)

local function periodRow(board, counts)
  local score = tonumber(redis.call('ZSCORE', board, id)) or 0
  local row = redis.call('HGET', counts, id)
  local c = row and cjson.decode(row) or {games=0, wins=0}
  c.games, c.wins, c.name = c.games + 1, c.wins + win, name
  return score + delta, cjson.encode(c)
end
redis.call('ZSCORE', KEYS[3], id) -- verify lifetime board type before writing
local day, dayRow = periodRow(KEYS[4], KEYS[5])
local week, weekRow = periodRow(KEYS[6], KEYS[7])

local function writePeriod(board, counts, score, row, ttl)
  redis.call('ZADD', board, score, id)
  redis.call('HSET', counts, id, row)
  redis.call('EXPIRE', board, ttl)
  redis.call('EXPIRE', counts, ttl)
end
redis.call('SET', KEYS[2], stats)
redis.call('ZADD', KEYS[3], s.score, id)
writePeriod(KEYS[4], KEYS[5], day, dayRow, ARGV[7])
writePeriod(KEYS[6], KEYS[7], week, weekRow, ARGV[8])
redis.call('SET', KEYS[1], '1')
return 1
`)

// RecordGameResultOnce commits statistics, ranks and the deduplication marker
// together. Retrying after a lost Redis response cannot count the same game twice.
func (lm *LeaderboardManager) RecordGameResultOnce(ctx context.Context, r GameResult) error {
	if err := r.validate(r.GameID); err != nil {
		return err
	}
	marker := "result:v2:recorded:" + r.GameID + ":" + r.PlayerID
	day, week := periodKeys(r.EndedAt)
	return recordResultScript.Run(ctx, lm.redis, []string{marker, playerStatsKey + r.PlayerID, leaderboardKey, day, day + ":counts", week, week + ":counts"},
		r.PlayerID, r.PlayerName, r.IsLandlord, r.IsWinner, r.Score, r.EndedAt.Unix(), 2*24*3600, 8*24*3600).Err()
}
