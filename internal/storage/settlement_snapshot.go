package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// The old v2 outbox had only identity/role/win flags. Never interpret its
// absent Score as zero, or use the drain clock as the end of the game.
func (r *GameRecord) rankedResults() ([]GameResult, error) {
	if !r.Ended {
		return nil, errors.New("cannot settle an unfinished game")
	}
	results := r.Results
	if len(results) == 0 || (results[0].EndedAt.IsZero() && results[0].Score == 0) {
		for _, p := range results {
			if !p.EndedAt.IsZero() || p.Score != 0 {
				return nil, errors.New("mixed settlement formats")
			}
		}
		var err error
		results, err = r.legacyRankedResults()
		if err != nil || len(results) == 0 {
			return nil, err
		}
	}
	if len(results) != 3 {
		return nil, errors.New("ranked settlement must contain three players")
	}
	seen := make(map[string]bool, 3)
	landlords, sum := 0, 0
	for _, p := range results {
		if err := p.validate(r.ID); err != nil {
			return nil, err
		}
		if seen[p.PlayerID] || !p.EndedAt.Equal(results[0].EndedAt) {
			return nil, errors.New("duplicate player or inconsistent settlement time")
		}
		seen[p.PlayerID] = true
		if p.IsLandlord {
			landlords++
		}
		sum += p.Score
	}
	if landlords != 1 || sum != 0 {
		return nil, errors.New("ranked settlement requires one landlord and zero-sum scores")
	}
	return results, nil
}

func (r *GameRecord) legacyRankedResults() ([]GameResult, error) {
	// Decode just the authoritative legacy fields (not private hands or deck).
	var state struct {
		EndedAt time.Time
		Players []struct {
			ID    string
			IsBot *bool
		}
		LastResult struct {
			Scores []struct {
				PlayerID   string `json:"player_id"`
				PlayerName string `json:"player_name"`
				IsLandlord *bool  `json:"is_landlord"`
				Score      int    `json:"score"`
			}
		}
	}
	if err := json.Unmarshal(r.State, &state); err != nil {
		return nil, err
	}
	if len(state.Players) != 3 {
		return nil, errors.New("missing legacy roster")
	}
	seats := make(map[string]bool, 3)
	mixed := false
	for _, p := range state.Players {
		if p.ID == "" || seats[p.ID] || p.IsBot == nil {
			return nil, errors.New("invalid legacy seat identity or eligibility")
		}
		seats[p.ID] = true
		mixed = mixed || *p.IsBot
	}
	if mixed {
		return nil, nil // No seat on a practice table counts, even the humans.
	}
	results := make([]GameResult, 0, len(state.LastResult.Scores))
	for _, p := range state.LastResult.Scores {
		if !seats[p.PlayerID] || p.IsLandlord == nil {
			return nil, fmt.Errorf("invalid legacy score identity or role: %q", p.PlayerID)
		}
		results = append(results, GameResult{GameID: r.ID, PlayerID: p.PlayerID, PlayerName: p.PlayerName,
			IsLandlord: *p.IsLandlord, IsWinner: p.Score > 0, Score: p.Score, EndedAt: state.EndedAt})
	}
	if len(results) != 3 {
		return nil, errors.New("missing legacy settlement scores")
	}
	return results, nil
}
