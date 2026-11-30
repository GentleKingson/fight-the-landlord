package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/palemoky/fight-the-landlord/internal/game/rule"
	"github.com/palemoky/fight-the-landlord/internal/protocol"
)

type settlementSeat struct {
	ID, Name   string
	IsBot      *bool
	IsLandlord *bool
	Hand       []protocol.CardInfo
}

type settlementResult struct {
	protocol.GameOverPayload
	BaseScore *int `json:"base_score,omitempty"`
}

// ValidateSettlement checks the same authority used by the outbox before a
// terminal snapshot may be replayed to clients.
func (r *GameRecord) ValidateSettlement() error {
	_, err := r.rankedResults()
	return err
}

func (r *GameRecord) rankedResults() ([]GameResult, error) {
	if !r.Ended {
		if len(r.Results) != 0 {
			return nil, errors.New("unfinished game has settlement rows")
		}
		return nil, nil
	}
	var state struct {
		EndedAt                                              time.Time
		Players                                              []settlementSeat
		BidMultiplier, BombCount, LandlordPlays, FarmerPlays int
		PublicPlays                                          []protocol.PublicPlay
		Bids                                                 []protocol.BidResultPayload
		LastResult                                           *settlementResult
	}
	if err := json.Unmarshal(r.State, &state); err != nil {
		return nil, err
	}
	result := state.LastResult
	if state.EndedAt.IsZero() || result == nil || len(state.Players) != 3 || len(result.Scores) != 3 || len(result.PlayerHands) != 3 {
		return nil, errors.New("incomplete terminal settlement")
	}
	seats := make(map[string]settlementSeat, 3)
	ranked, landlords := true, 0
	for _, p := range state.Players {
		if p.ID == "" || seats[p.ID].ID != "" || p.IsBot == nil || p.IsLandlord == nil {
			return nil, errors.New("invalid terminal roster")
		}
		seats[p.ID] = p
		ranked = ranked && !*p.IsBot
		if *p.IsLandlord {
			landlords++
		}
		if (len(p.Hand) == 0) != (p.ID == result.WinnerID) {
			return nil, errors.New("winner must be the only seat with no remaining cards")
		}
	}
	winner := seats[result.WinnerID]
	if landlords != 1 || winner.ID == "" || *winner.IsLandlord != result.IsLandlord || winner.Name != result.WinnerName {
		return nil, errors.New("invalid winning seat or side")
	}

	var bombs, rockets, landlordPlays, farmerPlays, grabs int
	for _, bid := range state.Bids {
		if bid.IsGrab && bid.Bid {
			grabs++
		}
	}
	lastPlayedBy := ""
	for _, play := range state.PublicPlays {
		if play.Type != "play" {
			continue
		}
		p := seats[play.PlayerID]
		if p.ID == "" {
			return nil, errors.New("unknown player in terminal history")
		}
		lastPlayedBy = p.ID
		if *p.IsLandlord {
			landlordPlays++
		} else {
			farmerPlays++
		}
		switch play.HandType {
		case rule.Bomb.String():
			bombs++
		case rule.Rocket.String():
			rockets++
		}
	}
	bid, doublings, spring := state.BidMultiplier, bombs+rockets, ""
	if result.IsLandlord && farmerPlays == 0 {
		spring = "spring"
	} else if !result.IsLandlord && landlordPlays == 1 {
		spring = "anti_spring"
	}
	if spring != "" {
		doublings++
	}
	// One grab per seat, at most 13 ordinary bombs and one rocket in a deck.
	if lastPlayedBy != winner.ID || grabs > 3 || bid != 1<<grabs || bombs > 13 || rockets > 1 ||
		state.BombCount != bombs+rockets || state.LandlordPlays != landlordPlays || state.FarmerPlays != farmerPlays ||
		result.Multiplier != bid<<doublings || result.SpringType != spring {
		return nil, errors.New("inconsistent terminal multiplier")
	}
	legacyBreakdown := result.BaseScore == nil && result.BidMultiplier == 0 && result.BombCount == 0 && result.RocketCount == 0 && !result.Ranked
	if !legacyBreakdown && (result.BaseScore == nil || *result.BaseScore != 1 || result.BidMultiplier != bid ||
		result.BombCount != bombs || result.RocketCount != rockets || result.Ranked != ranked) {
		return nil, errors.New("inconsistent settlement breakdown or eligibility")
	}

	seenHands := make(map[string]bool, 3)
	for _, h := range result.PlayerHands {
		p := seats[h.PlayerID]
		if p.ID == "" || seenHands[p.ID] || p.Name != h.PlayerName || !slices.Equal(p.Hand, h.Cards) {
			return nil, errors.New("invalid settlement hands")
		}
		seenHands[p.ID] = true
	}
	rows := make(map[string]GameResult, 3)
	canonical := make([]GameResult, 0, 3)
	for _, s := range result.Scores {
		p := seats[s.PlayerID]
		if p.ID == "" || rows[p.ID].PlayerID != "" || p.Name != s.PlayerName || *p.IsLandlord != s.IsLandlord {
			return nil, errors.New("invalid settlement score roster")
		}
		win := s.IsLandlord == result.IsLandlord
		want := result.Multiplier
		if s.IsLandlord {
			want *= 2
		}
		if !win {
			want = -want
		}
		if s.Score != want {
			return nil, fmt.Errorf("inconsistent signed score for player %s", p.ID)
		}
		row := GameResult{GameID: r.ID, PlayerID: p.ID, PlayerName: p.Name, IsLandlord: s.IsLandlord,
			IsWinner: win, Score: want, EndedAt: state.EndedAt}
		rows[p.ID] = row
		canonical = append(canonical, row)
	}

	// Old outbox rows omit time and score, and list only humans even in practice.
	// Their deltas come from the validated snapshot, never the current clock.
	legacyRows := legacyBreakdown
	if len(r.Results) > 0 {
		legacyRows = r.Results[0].Score == 0 && r.Results[0].EndedAt.IsZero()
	}
	seenRows := make(map[string]bool, 3)
	for _, row := range r.Results {
		want, ok := rows[row.PlayerID]
		if !ok || seenRows[row.PlayerID] || *seats[row.PlayerID].IsBot ||
			row.GameID != want.GameID || row.PlayerName != want.PlayerName || row.IsLandlord != want.IsLandlord || row.IsWinner != want.IsWinner ||
			(legacyRows && (row.Score != 0 || !row.EndedAt.IsZero())) ||
			(!legacyRows && (legacyBreakdown || !ranked || row.Score != want.Score || !row.EndedAt.Equal(want.EndedAt))) {
			return nil, errors.New("outbox rows do not match terminal settlement")
		}
		seenRows[row.PlayerID] = true
	}
	if ranked && !legacyRows && len(r.Results) != 3 {
		return nil, errors.New("missing ranked outbox rows")
	}
	if !ranked {
		return nil, nil
	}
	return canonical, nil
}
