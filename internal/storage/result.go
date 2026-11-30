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

// Redis does not roll back script errors. Prepare all writes for all seats
// before applying any of them, including the outbox acknowledgement.
var recordResultScript = redis.NewScript(`
local game = ARGV[1]
local firstKey = 1
if game ~= '' then
  if not redis.call('ZSCORE', KEYS[2], game) then return 0 end
  local status = redis.call('HGET', KEYS[1], 'settlement')
  if status == 'done' then return redis.call('ZREM', KEYS[2], game) end
  if status ~= 'pending' then return redis.error_reply('missing settlement state') end
  firstKey = 3
end
local writes = {}
local function stage(...)
  writes[#writes + 1] = {...}
end
local function player(k, a)
  local marker = redis.call('GET', KEYS[k])
  if marker and marker ~= '1' and marker ~= 'credited' then return redis.error_reply('invalid settlement marker') end
  if not marker then
    local id, name = ARGV[a], ARGV[a+1]
    local role = ARGV[a+2] == '1' and 'landlord' or 'farmer'
    local win, delta, ended = tonumber(ARGV[a+3]), tonumber(ARGV[a+4]), tonumber(ARGV[a+5])
    local raw = redis.call('GET', KEYS[k+1])
    local s = {
      player_id=id, created_at=ended, total_games=0, wins=0, losses=0, score=0,
      landlord_games=0, landlord_wins=0, farmer_games=0, farmer_wins=0,
      current_streak=0, max_win_streak=0
    }
    if raw then s = cjson.decode(raw) end
    if type(s) ~= 'table' or s.player_id ~= id then error('invalid player stats') end
    s.player_name, s.last_played_at = name, ended
    s.total_games, s.score = s.total_games + 1, s.score + delta
    s[role..'_games'] = s[role..'_games'] + 1
    s[role..'_wins'] = s[role..'_wins'] + win
    s.wins, s.losses = s.wins + win, s.losses + 1 - win
    if win == 1 then s.current_streak = math.max(1, s.current_streak + 1)
    else s.current_streak = math.min(-1, s.current_streak - 1) end
    s.max_win_streak = math.max(s.max_win_streak, s.current_streak)
    redis.call('ZSCORE', KEYS[k+2], id) -- verify lifetime board type
    stage('SET', KEYS[k+1], cjson.encode(s))
    stage('ZADD', KEYS[k+2], s.score, id)
    local function period(board, counts, ttl)
      local savedScore = redis.call('ZSCORE', board, id)
      local score = 0
      if savedScore then score = tonumber(savedScore) end
      if not score then error('invalid period score') end
      local row = redis.call('HGET', counts, id)
      local c = {games=0, wins=0}
      if row then c = cjson.decode(row) end
      if type(c) ~= 'table' then error('invalid period stats') end
      c.games, c.wins, c.name = c.games + 1, c.wins + win, name
      local nextScore = score + delta
      if nextScore ~= nextScore or math.abs(nextScore) == math.huge then error('invalid period score') end
      stage('ZADD', board, nextScore, id)
      stage('HSET', counts, id, cjson.encode(c))
      stage('EXPIRE', board, ttl)
      stage('EXPIRE', counts, ttl)
    end
    period(KEYS[k+3], KEYS[k+4], 172800)
    period(KEYS[k+5], KEYS[k+6], 691200)
  end
  if game ~= '' or not marker then
    stage('SET', KEYS[k], game ~= '' and 'credited' or '1')
  end
end
for k = firstKey, #KEYS, 7 do
  local err = player(k, 2 + (k-firstKey)/7*6)
  if err then return err end
end
if game ~= '' then
  stage('HSET', KEYS[1], 'settlement', 'done')
  stage('ZREM', KEYS[2], game)
end
for _, cmd in ipairs(writes) do redis.call(unpack(cmd)) end
return 1
`)

// RecordGameResultOnce commits statistics, ranks and the deduplication marker
// together. Retrying after a lost Redis response cannot count the same game twice.
func (lm *LeaderboardManager) RecordGameResultOnce(ctx context.Context, r GameResult) error {
	if err := r.validate(r.GameID); err != nil {
		return err
	}
	return writeResults(ctx, lm.redis, "", []GameResult{r})
}

func resultMarker(gameID, playerID string) string {
	return "result:v2:recorded:" + gameID + ":" + playerID
}

func writeResults(ctx context.Context, client *redis.Client, gameID string, rows []GameResult) error {
	var keys []string
	args := []any{gameID}
	if gameID != "" {
		keys = append(keys, gameKeyPrefix+gameID, pendingGamesKey)
	}
	for _, r := range rows {
		day, week := periodKeys(r.EndedAt)
		keys = append(keys, resultMarker(r.GameID, r.PlayerID), playerStatsKey+r.PlayerID, leaderboardKey, day, day+":counts", week, week+":counts")
		args = append(args, r.PlayerID, r.PlayerName, r.IsLandlord, r.IsWinner, r.Score, r.EndedAt.Unix())
	}
	return recordResultScript.Run(ctx, client, keys, args...).Err()
}
