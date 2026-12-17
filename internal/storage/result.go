package storage

import (
	"fmt"
	"time"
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
