package session

import (
	"context"
	"time"

	"github.com/palemoky/fight-the-landlord/internal/apperrors"
	"github.com/palemoky/fight-the-landlord/internal/game/room"
	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/storage"
	"github.com/palemoky/fight-the-landlord/internal/types"
)

func playerTurns(plays []protocol.PublicPlay, id string) int {
	n := 0
	for _, play := range plays {
		if play.PlayerID == id {
			n++
		}
	}
	return n
}

func (gs *GameSession) casualResult() *storage.CasualResult {
	if gs.CasualPlayer == "" || gs.lastResult == nil || gs.lastResult.Ranked || gs.autoTurns*2 > playerTurns(gs.publicPlays, gs.CasualPlayer) {
		return nil
	}
	for _, score := range gs.lastResult.Scores {
		if score.PlayerID == gs.CasualPlayer {
			return &storage.CasualResult{PlayerID: score.PlayerID, Tier: gs.PracticeTier, Won: score.Score > 0, Landlord: score.IsLandlord, Rules: gs.gameConfig.Casual}
		}
	}
	return nil
}

// LeaveCasual serializes voluntary exit with the final play. A disconnect
// never invokes this path and can resume from the last committed snapshot.
func (gs *GameSession) LeaveCasual(client types.ClientInterface) error {
	gs.mu.Lock()
	defer gs.mu.Unlock()
	if gs.CasualPlayer == "" || client.GetID() != gs.CasualPlayer || client.GetRoom() != gs.room.Code || gs.room.GetClient(gs.CasualPlayer) != client || client.IsBot() {
		return apperrors.ErrNotInRoom
	}
	if gs.stopped || gs.state == GameStateEnded || gs.state == GameStateInit {
		return apperrors.ErrGameStarted
	}
	store, ok := gs.store.(*storage.SQLiteStore)
	if gs.pending != nil || !ok {
		return ErrPersistenceUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := store.AbortCasual(ctx, gs.gameID, gs.revision); err != nil {
		return ErrPersistenceUnavailable
	}
	gs.stopped = true
	gs.cancelBotTurn()
	gs.stopPhysicalTimers()
	gs.room.SetState(room.RoomStateEnded)
	client.SetRoom("")
	return nil
}
