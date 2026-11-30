package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	gameKeyPrefix   = "game:v2:"
	pendingGamesKey = "game:pending-results"
)

var ErrStaleGame = errors.New("game snapshot revision conflict")

// GameRecord is never a wire payload: State contains every player's private hand.
// Revision fences delayed writers; ID remains stable across deals and restarts.
type GameRecord struct {
	Version   int             `json:"version"`
	ID        string          `json:"id"`
	RoomCode  string          `json:"room_code"`
	Revision  int64           `json:"revision"`
	SavedAt   time.Time       `json:"saved_at"`
	ExpiresAt time.Time       `json:"expires_at"`
	Ended     bool            `json:"ended"`
	State     json.RawMessage `json:"state"`
	Results   []GameResult    `json:"results,omitempty"`
}

// The snapshot and durable settlement outbox are committed together. Exact
// retries also succeed after an interrupted response; conflicting retries fail.
var saveGameScript = redis.NewScript(`
local current = redis.call('HGET', KEYS[1], 'revision')
if current and tonumber(current) == tonumber(ARGV[2]) then
  if redis.call('HGET', KEYS[1], 'data') == ARGV[3] then return 1 end
  return 0
end
if (tonumber(current) or 0) ~= tonumber(ARGV[1]) then return 0 end
if ARGV[4] == '1' and redis.call('HEXISTS', KEYS[1], 'settlement') == 0 then
  -- A Lua error does not roll back earlier writes. Check the queue type
  -- before allocating a sequence or exposing an unqueued terminal revision.
  redis.call('ZSCORE', KEYS[2], ARGV[5])
  local seq = redis.call('INCR', KEYS[3])
  redis.call('HSET', KEYS[1], 'settlement', 'pending')
  redis.call('ZADD', KEYS[2], seq, ARGV[5])
end
redis.call('HSET', KEYS[1], 'revision', ARGV[2], 'data', ARGV[3])
return 1
`)

func (rs *RedisStore) SaveGame(ctx context.Context, record *GameRecord) error {
	if record == nil || record.Version != 2 || record.ID == "" || record.Revision < 1 {
		return errors.New("invalid game snapshot")
	}
	results, err := record.rankedResults()
	if err != nil {
		return err
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	ok, err := saveGameScript.Run(ctx, rs.client, []string{gameKeyPrefix + record.ID, pendingGamesKey, "game:finish-sequence"},
		record.Revision-1, record.Revision, data, len(results) > 0, record.ID).Int()
	if err != nil {
		return err
	}
	if ok != 1 {
		return ErrStaleGame
	}
	return nil
}

func (rs *RedisStore) LoadGame(ctx context.Context, id string) (*GameRecord, error) {
	data, err := rs.client.HGet(ctx, gameKeyPrefix+id, "data").Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var record GameRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, err
	}
	if record.Version != 2 || record.ID != id || record.Revision < 1 {
		return nil, fmt.Errorf("unsupported or invalid game snapshot %s", id)
	}
	return &record, nil
}

func (rs *RedisStore) LoadGames(ctx context.Context) ([]*GameRecord, error) {
	var records []*GameRecord
	seen := make(map[string]bool)
	iter := rs.client.Scan(ctx, 0, gameKeyPrefix+"*", 100).Iterator()
	for iter.Next(ctx) {
		id := iter.Val()[len(gameKeyPrefix):]
		if seen[id] {
			continue
		}
		seen[id] = true
		record, err := rs.LoadGame(ctx, id)
		if err != nil {
			return nil, err
		}
		if record != nil {
			records = append(records, record)
		}
	}
	return records, iter.Err()
}

// DeleteExpiredGame never discards a pending settlement, even after room expiry.
func (rs *RedisStore) DeleteExpiredGame(ctx context.Context, record *GameRecord) error {
	return rs.client.Eval(ctx, `
if redis.call('HGET', KEYS[1], 'revision') ~= ARGV[1] then return 0 end
if redis.call('HGET', KEYS[1], 'settlement') == 'pending' then return 0 end
return redis.call('DEL', KEYS[1])`, []string{gameKeyPrefix + record.ID}, record.Revision).Err()
}

// DrainSettlements preserves each player's finish order without blocking other
// players behind a failing result. Only one server instance may run this worker.
func (rs *RedisStore) DrainSettlements(ctx context.Context) error {
	ids, err := rs.client.ZRange(ctx, pendingGamesKey, 0, -1).Result()
	if err != nil {
		return err
	}
	blocked := make(map[string]bool)
	var firstError error
	for _, id := range ids {
		record, err := rs.LoadGame(ctx, id)
		if err != nil {
			return err
		}
		if record == nil {
			return fmt.Errorf("missing pending settlement %s", id)
		}
		results, err := record.rankedResults()
		if err != nil {
			err = fmt.Errorf("invalid pending settlement %s: %w", id, err)
			// If the roster is known, a bad historical score must not stall
			// unrelated tables. Otherwise we cannot safely preserve order.
			var roster struct{ Players []struct{ ID string } }
			if json.Unmarshal(record.State, &roster) != nil || len(roster.Players) != 3 {
				return err
			}
			seats := make(map[string]bool, 3)
			for _, p := range roster.Players {
				if p.ID == "" || seats[p.ID] {
					return err
				}
				seats[p.ID], blocked[p.ID] = true, true
			}
			if firstError == nil {
				firstError = err
			}
			continue
		}
		if !record.Ended {
			return fmt.Errorf("unfinished game %s in settlement queue", id)
		}
		if !slices.ContainsFunc(results, func(row GameResult) bool { return blocked[row.PlayerID] }) {
			err := writeResults(ctx, rs.client, id, results)
			if err == nil {
				continue
			}
			if firstError == nil {
				firstError = fmt.Errorf("writing settlement %s: %w", id, err)
			}
		}
		for _, row := range results {
			blocked[row.PlayerID] = true
		}
	}
	return firstError
}

// PointsStatus only reports an award to a seat on that game's ranked outbox.
// The receipt survives snapshot expiry and never consults the old ledger.
func (rs *RedisStore) PointsStatus(ctx context.Context, gameID, playerID string) (string, error) {
	var marker *redis.StringCmd
	var state *redis.SliceCmd
	_, err := rs.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		marker = pipe.Get(ctx, resultMarker(gameID, playerID))
		state = pipe.HMGet(ctx, gameKeyPrefix+gameID, "settlement", "data")
		return nil
	})
	if err != nil && !errors.Is(err, redis.Nil) {
		return "", err
	}
	fields, err := state.Result()
	if err != nil {
		return "", err
	}
	if marker.Val() == "credited" || (marker.Val() == "1" && fields[0] == "done") {
		return "credited", nil
	}
	if fields[0] != "pending" {
		return "", nil
	}
	data, ok := fields[1].(string)
	if !ok {
		return "", errors.New("missing pending settlement data")
	}
	var record GameRecord
	if err := json.Unmarshal([]byte(data), &record); err != nil {
		return "", err
	}
	if record.ID != gameID || !record.Ended {
		return "", nil
	}
	// Legacy outbox rows may be incomplete. The roster, not those rows, owns eligibility.
	var roster struct {
		Players []struct {
			ID    string
			IsBot *bool
		}
	}
	if err := json.Unmarshal(record.State, &roster); err != nil {
		return "", err
	}
	member := false
	for _, seat := range roster.Players {
		if seat.IsBot == nil || *seat.IsBot {
			return "", nil
		}
		member = member || seat.ID == playerID
	}
	if len(roster.Players) == 3 && member {
		return "pending", nil
	}
	return "", nil
}

func (lm *LeaderboardManager) GameStore() *RedisStore { return NewRedisStore(lm.redis) }
