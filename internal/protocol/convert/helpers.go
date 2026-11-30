package convert

import (
	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/protocol/pb"
)

// --- Card conversion ---

func CardToProto(c protocol.CardInfo) *pb.CardInfo {
	return &pb.CardInfo{
		Suit:  int64(c.Suit),
		Rank:  int64(c.Rank),
		Color: int64(c.Color),
	}
}

func CardsToProto(cards []protocol.CardInfo) []*pb.CardInfo {
	result := make([]*pb.CardInfo, len(cards))
	for i, c := range cards {
		result[i] = CardToProto(c)
	}
	return result
}

func ProtoToCard(pb *pb.CardInfo) protocol.CardInfo {
	return protocol.CardInfo{
		Suit:  int(pb.Suit),
		Rank:  int(pb.Rank),
		Color: int(pb.Color),
	}
}

func ProtoToCards(pbs []*pb.CardInfo) []protocol.CardInfo {
	result := make([]protocol.CardInfo, len(pbs))
	for i, pb := range pbs {
		result[i] = ProtoToCard(pb)
	}
	return result
}

// --- PlayerInfo conversion ---

func PlayerInfoToProto(p *protocol.PlayerInfo) *pb.PlayerInfo {
	return &pb.PlayerInfo{
		Id:         p.ID,
		Name:       p.Name,
		Seat:       int64(p.Seat),
		Ready:      p.Ready,
		IsLandlord: p.IsLandlord,
		CardsCount: int64(p.CardsCount),
		Online:     p.Online,
		IsBot:      p.IsBot,
	}
}

func PlayerInfosToProto(players []protocol.PlayerInfo) []*pb.PlayerInfo {
	result := make([]*pb.PlayerInfo, len(players))
	for i, p := range players {
		result[i] = PlayerInfoToProto(&p)
	}
	return result
}

func ProtoToPlayerInfo(pb *pb.PlayerInfo) protocol.PlayerInfo {
	return protocol.PlayerInfo{
		ID:         pb.Id,
		Name:       pb.Name,
		Seat:       int(pb.Seat),
		Ready:      pb.Ready,
		IsLandlord: pb.IsLandlord,
		CardsCount: int(pb.CardsCount),
		Online:     pb.Online,
		IsBot:      pb.IsBot,
	}
}

func ProtoToPlayerInfos(pbs []*pb.PlayerInfo) []protocol.PlayerInfo {
	result := make([]protocol.PlayerInfo, len(pbs))
	for i, pb := range pbs {
		result[i] = ProtoToPlayerInfo(pb)
	}
	return result
}

// --- GameState conversion ---

func GameStateDTOToProto(gs *protocol.GameStateDTO) *pb.GameStateDTO {
	return &pb.GameStateDTO{
		BaseScore:       int64(gs.BaseScore),
		BidHistory:      PublicBidsToProto(gs.BidHistory),
		LastActionToken: gs.LastActionToken,
		GameId:          gs.GameID, StateVersion: gs.StateVersion, TurnToken: gs.TurnToken,
		Multiplier: int64(gs.Multiplier), PublicPlays: PublicPlaysToProto(gs.PublicPlays),
		TurnDeadline: gs.TurnDeadline, TurnPaused: gs.TurnPaused, LastHandType: gs.LastHandType,
		DealId:       gs.DealID,
		DealStartAt:  gs.DealStartAt,
		DealEndAt:    gs.DealEndAt,
		ServerTime:   gs.ServerTime,
		Phase:        gs.Phase,
		Players:      PlayerInfosToProto(gs.Players),
		Hand:         CardsToProto(gs.Hand),
		BottomCards:  CardsToProto(gs.BottomCards),
		CurrentTurn:  gs.CurrentTurn,
		LastPlayed:   CardsToProto(gs.LastPlayed),
		LastPlayerId: gs.LastPlayerID,
		MustPlay:     gs.MustPlay,
		CanBeat:      gs.CanBeat,
	}
}

func ProtoToGameStateDTO(pb *pb.GameStateDTO) *protocol.GameStateDTO {
	return &protocol.GameStateDTO{
		BaseScore:       int(pb.BaseScore),
		BidHistory:      ProtoToPublicBids(pb.BidHistory),
		LastActionToken: pb.LastActionToken,
		GameID:          pb.GameId, StateVersion: pb.StateVersion, TurnToken: pb.TurnToken,
		Multiplier: int(pb.Multiplier), PublicPlays: ProtoToPublicPlays(pb.PublicPlays),
		TurnDeadline: pb.TurnDeadline, TurnPaused: pb.TurnPaused, LastHandType: pb.LastHandType,
		DealID:       pb.DealId,
		DealStartAt:  pb.DealStartAt,
		DealEndAt:    pb.DealEndAt,
		ServerTime:   pb.ServerTime,
		Phase:        pb.Phase,
		Players:      ProtoToPlayerInfos(pb.Players),
		Hand:         ProtoToCards(pb.Hand),
		BottomCards:  ProtoToCards(pb.BottomCards),
		CurrentTurn:  pb.CurrentTurn,
		LastPlayed:   ProtoToCards(pb.LastPlayed),
		LastPlayerID: pb.LastPlayerId,
		MustPlay:     pb.MustPlay,
		CanBeat:      pb.CanBeat,
	}
}

// --- PlayerHand conversion ---

func PlayerHandsToProto(hands []protocol.PlayerHand) []*pb.PlayerHand {
	result := make([]*pb.PlayerHand, len(hands))
	for i, h := range hands {
		result[i] = &pb.PlayerHand{
			PlayerId:   h.PlayerID,
			PlayerName: h.PlayerName,
			Cards:      CardsToProto(h.Cards),
		}
	}
	return result
}

func ProtoToPlayerHands(pbs []*pb.PlayerHand) []protocol.PlayerHand {
	result := make([]protocol.PlayerHand, len(pbs))
	for i, pb := range pbs {
		result[i] = protocol.PlayerHand{
			PlayerID:   pb.PlayerId,
			PlayerName: pb.PlayerName,
			Cards:      ProtoToCards(pb.Cards),
		}
	}
	return result
}

// --- PlayerScore conversion ---

func PlayerScoresToProto(scores []protocol.PlayerScore) []*pb.PlayerScore {
	result := make([]*pb.PlayerScore, len(scores))
	for i, s := range scores {
		result[i] = &pb.PlayerScore{
			PlayerId:   s.PlayerID,
			PlayerName: s.PlayerName,
			IsLandlord: s.IsLandlord,
			Score:      int64(s.Score),
		}
	}
	return result
}

func ProtoToPlayerScores(pbs []*pb.PlayerScore) []protocol.PlayerScore {
	result := make([]protocol.PlayerScore, len(pbs))
	for i, pb := range pbs {
		result[i] = protocol.PlayerScore{
			PlayerID:   pb.PlayerId,
			PlayerName: pb.PlayerName,
			IsLandlord: pb.IsLandlord,
			Score:      int(pb.Score),
		}
	}
	return result
}

// --- Leaderboard conversion ---

func LeaderboardEntriesToProto(entries []protocol.LeaderboardEntry) []*pb.LeaderboardEntry {
	result := make([]*pb.LeaderboardEntry, len(entries))
	for i, e := range entries {
		result[i] = &pb.LeaderboardEntry{
			Rank:       int64(e.Rank),
			PlayerId:   e.PlayerID,
			PlayerName: e.PlayerName,
			Score:      int64(e.Score),
			Wins:       int64(e.Wins),
			WinRate:    e.WinRate,
		}
	}
	return result
}

func ProtoToLeaderboardEntries(pbs []*pb.LeaderboardEntry) []protocol.LeaderboardEntry {
	result := make([]protocol.LeaderboardEntry, len(pbs))
	for i, pb := range pbs {
		result[i] = protocol.LeaderboardEntry{
			Rank:       int(pb.Rank),
			PlayerID:   pb.PlayerId,
			PlayerName: pb.PlayerName,
			Score:      int(pb.Score),
			Wins:       int(pb.Wins),
			WinRate:    pb.WinRate,
		}
	}
	return result
}

// --- RoomList conversion ---

func RoomListItemsToProto(rooms []protocol.RoomListItem) []*pb.RoomListItem {
	result := make([]*pb.RoomListItem, len(rooms))
	for i, r := range rooms {
		result[i] = &pb.RoomListItem{
			RoomCode:    r.RoomCode,
			PlayerCount: int64(r.PlayerCount),
			MaxPlayers:  int64(r.MaxPlayers),
		}
	}
	return result
}

func ProtoToRoomListItems(pbs []*pb.RoomListItem) []protocol.RoomListItem {
	result := make([]protocol.RoomListItem, len(pbs))
	for i, pb := range pbs {
		result[i] = protocol.RoomListItem{
			RoomCode:    pb.RoomCode,
			PlayerCount: int(pb.PlayerCount),
			MaxPlayers:  int(pb.MaxPlayers),
		}
	}
	return result
}

func PublicPlaysToProto(plays []protocol.PublicPlay) []*pb.PublicPlay {
	result := make([]*pb.PublicPlay, len(plays))
	for i, p := range plays {
		result[i] = &pb.PublicPlay{Type: p.Type, PlayerId: p.PlayerID, PlayerName: p.PlayerName, Cards: CardsToProto(p.Cards), HandType: p.HandType, NewTrick: p.NewTrick}
	}
	return result
}
func ProtoToPublicPlays(plays []*pb.PublicPlay) []protocol.PublicPlay {
	result := make([]protocol.PublicPlay, len(plays))
	for i, p := range plays {
		result[i] = protocol.PublicPlay{Type: p.Type, PlayerID: p.PlayerId, PlayerName: p.PlayerName, Cards: ProtoToCards(p.Cards), HandType: p.HandType, NewTrick: p.NewTrick}
	}
	return result
}

func PublicBidsToProto(bids []protocol.PublicBid) []*pb.PublicBid {
	result := make([]*pb.PublicBid, len(bids))
	for i, b := range bids {
		result[i] = &pb.PublicBid{
			PlayerId:   b.PlayerID,
			PlayerName: b.PlayerName,
			Bid:        b.Bid,
			IsGrab:     b.IsGrab,
			Multiplier: int64(b.Multiplier),
		}
	}
	return result
}

func ProtoToPublicBids(bids []*pb.PublicBid) []protocol.PublicBid {
	result := make([]protocol.PublicBid, len(bids))
	for i, b := range bids {
		result[i] = protocol.PublicBid{
			PlayerID:   b.PlayerId,
			PlayerName: b.PlayerName,
			Bid:        b.Bid,
			IsGrab:     b.IsGrab,
			Multiplier: int(b.Multiplier),
		}
	}
	return result
}
