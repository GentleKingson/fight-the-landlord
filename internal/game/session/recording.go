package session

// Training records are server-authoritative, seat-based, and never sent to clients.
// Each deal has its own file; only a successfully synced terminal record publishes
// the .jsonl file. A crash or I/O error leaves a .partial file for inspection.
import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"

	"github.com/palemoky/fight-the-landlord/internal/game/card"
	"github.com/palemoky/fight-the-landlord/internal/protocol"
)

type gameRecording struct {
	file     *os.File
	id       string
	sequence int
}

type trainingSeat struct {
	Seat              int    `json:"seat"`
	IsBot             bool   `json:"is_bot"`
	Hand              []int  `json:"hand"`
	AnonymousPlayerID string `json:"anonymous_player_id,omitempty"`
}

func (gs *GameSession) startRecording() {
	if !gs.gameConfig.CollectTrainingData {
		return
	}
	// Pure bot games provide no human demonstrations.
	humans := 0
	players := make([]trainingSeat, len(gs.players))
	for i, p := range gs.players {
		isBot := gs.room.IsPlayerBot(p.ID)
		if !isBot {
			humans++
		}
		players[i] = trainingSeat{Seat: i, IsBot: isBot, Hand: trainingCards(p.Hand)}
	}
	if humans == 0 {
		return
	}
	if gs.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		key, err := gs.store.TrainingPlayerKey(ctx)
		cancel()
		if err != nil {
			log.Printf("training data: anonymous player IDs unavailable: %v", err)
		} else {
			for i, p := range gs.players {
				if players[i].IsBot {
					continue
				}
				mac := hmac.New(sha256.New, key)
				mac.Write([]byte(p.ID))
				players[i].AnonymousPlayerID = hex.EncodeToString(mac.Sum(nil))
			}
		}
	}
	id := uuid.NewString()
	dir := filepath.Join(gs.gameConfig.TrainingDataDir, time.Now().UTC().Format("2006-01-02"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Printf("training data: %v", err)
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, id+".jsonl.partial"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		log.Printf("training data: %v", err)
		return
	}
	gs.recording = &gameRecording{file: f, id: id}
	gs.recordEvent("deal", map[string]any{"players": players, "bottom_cards": trainingCards(gs.bottomCards), "redeal_count": gs.redealCount, "card_encoding": "douzero-ranks-v1"})
}

func (gs *GameSession) recordEvent(kind string, data map[string]any) {
	r := gs.recording
	if r == nil {
		return
	}
	// Capture observation time now, but publish only after the state transition
	// commits, just like client notifications. Failed commits cannot enter training.
	data["timestamp"] = time.Now().UTC().Format(time.RFC3339Nano)
	gs.effect(func() {
		if gs.recording != r {
			return
		}
		data["schema_version"] = 1
		data["game_id"] = r.id
		data["seq"] = r.sequence
		data["type"] = kind
		if err := json.NewEncoder(r.file).Encode(data); err != nil {
			log.Printf("training data write failed (%s): %v", r.id, err)
			_ = r.file.Close()
			gs.recording = nil
			return
		}
		r.sequence++
	})
}

func (gs *GameSession) finishRecording(status string, result *protocol.GameOverPayload) {
	if gs.recording == nil {
		return
	}
	data := map[string]any{"status": status}
	if result != nil {
		rewards, scores := make([]int, 3), make([]int, 3)
		for i, p := range result.Scores {
			scores[i] = p.Score
			rewards[i] = -1
			if p.Score > 0 {
				rewards[i] = 1
			}
			if p.PlayerID == result.WinnerID {
				data["winner_seat"] = i
			}
		}
		data["landlord_seat"] = gs.landlordSeat()
		data["rewards"], data["scores"] = rewards, scores
		data["multiplier"] = result.Multiplier
	}
	gs.recordEvent("end", data)
	r := gs.recording
	if r == nil {
		return
	}
	gs.recording = nil
	err := r.file.Sync()
	closeErr := r.file.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(r.file.Name(), r.file.Name()[:len(r.file.Name())-len(".partial")])
	}
	if err != nil {
		log.Printf("training data finalize failed (%s): %v", r.id, err)
	}
}

func (gs *GameSession) landlordSeat() int {
	for i, p := range gs.players {
		if p.IsLandlord {
			return i
		}
	}
	return -1
}

func (gs *GameSession) recordDecision(kind string, p *GamePlayer, cards []card.Card, bid bool, source string) {
	if gs.recording == nil {
		return
	}
	if source == "" {
		source = "human"
		if gs.room.IsPlayerBot(p.ID) {
			source = "bot"
		}
	}
	counts := make([]int, len(gs.players))
	for i, other := range gs.players {
		counts[i] = len(other.Hand)
	}
	gs.recordEvent(kind, map[string]any{
		"seat": p.Seat, "source": source, "hand": trainingCards(p.Hand),
		"action": trainingCards(cards), "bid": bid, "is_grab": gs.landlordCaller != -1,
		"landlord_seat": gs.landlordSeat(), "num_cards_left": counts,
		"last_move": trainingCards(gs.lastPlayedHand.Cards), "last_seat": gs.lastPlayerIdx,
		"must_play":  gs.lastPlayerIdx == p.Seat || gs.lastPlayedHand.IsEmpty(),
		"bomb_count": gs.bombCount, "bid_multiplier": gs.bidMultiplier,
		"elapsed_ms": time.Since(gs.decisionStarted).Milliseconds(),
	})
}

func trainingCards(cards []card.Card) []int {
	return card.DouZeroCards(cards)
}
