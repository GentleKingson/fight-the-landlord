package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

var ErrStaleGame = errors.New("game snapshot revision conflict")

// GameRecord is never a wire payload: State contains every player's private hand.
// Revision fences delayed writers; ID remains stable across deals and restarts.
type GameRecord struct {
	Casual    *CasualResult   `json:"-"`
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

func encodeGame(record *GameRecord) ([]byte, bool, error) {
	if record == nil || record.Version != 2 || record.ID == "" || record.Revision < 1 {
		return nil, false, errors.New("invalid game snapshot")
	}
	results, err := record.rankedResults()
	if err != nil {
		return nil, false, err
	}
	data, err := json.Marshal(record)
	if err != nil {
		return nil, false, err
	}
	return data, len(results) > 0, nil
}

func decodeGame(id string, data []byte) (*GameRecord, error) {
	var record GameRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, err
	}
	if record.Version != 2 || record.ID != id || record.Revision < 1 {
		return nil, fmt.Errorf("unsupported or invalid game snapshot %s", id)
	}
	return &record, nil
}

func (s *SQLiteStore) drainSettlements(ctx context.Context, ids []string) error {
	blocked := make(map[string]bool)
	var firstError error
	for _, id := range ids {
		record, err := s.LoadGame(ctx, id)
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
			err := s.writeResults(ctx, id, results)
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

func pendingStatus(data []byte, gameID, playerID string) (string, error) {
	var record GameRecord
	if err := json.Unmarshal(data, &record); err != nil {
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
