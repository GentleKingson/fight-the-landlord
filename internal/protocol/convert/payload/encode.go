package payload

import (
	"encoding/json"

	"google.golang.org/protobuf/proto"

	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/protocol/convert"
	"github.com/palemoky/fight-the-landlord/internal/protocol/pb"
)

// protocol.EncodePayload 将 Go struct payload 编码为 protobuf bytes
func EncodePayload(msgType protocol.MessageType, payload any) ([]byte, error) {
	if payload == nil {
		return nil, nil
	}

	for _, encode := range [...]func(protocol.MessageType, any) (proto.Message, bool){
		encodeClientRequests, encodeServerSystemMessages, encodeServerRoomMessages, encodeServerGameMessages,
	} {
		if msg, handled := encode(msgType, payload); handled {
			if msg == nil {
				return nil, nil
			}
			return proto.Marshal(msg)
		}
	}

	// 未知类型，回退到 JSON
	return json.Marshal(payload)
}

// encodeClientRequests 编码客户端请求
func encodeClientRequests(msgType protocol.MessageType, payload any) (proto.Message, bool) {
	switch msgType {
	case protocol.MsgPing:
		p := payload.(protocol.PingPayload)
		return &pb.PingPayload{
			Timestamp: p.Timestamp,
		}, true
	case protocol.MsgPracticeMatch:
		p := payload.(protocol.PracticeMatchPayload)
		return &pb.PracticeMatchPayload{Tier: p.Tier, Casual: p.Casual}, true
	case protocol.MsgJoinRoom:
		p := payload.(protocol.JoinRoomPayload)
		return &pb.JoinRoomPayload{
			RoomCode: p.RoomCode,
		}, true
	case protocol.MsgBid:
		p := payload.(protocol.BidPayload)
		return &pb.BidPayload{
			BidToken: p.BidToken,
			Bid:      p.Bid,
		}, true
	case protocol.MsgPlayCards, protocol.MsgPass:
		p := payload.(protocol.PlayCardsPayload)
		return &pb.PlayCardsPayload{
			TurnToken: p.TurnToken,
			Cards:     convert.CardsToProto(p.Cards),
		}, true
	case protocol.MsgGetLeaderboard:
		p := payload.(protocol.GetLeaderboardPayload)
		return &pb.GetLeaderboardPayload{
			Type:   p.Type,
			Offset: int64(p.Offset),
			Limit:  int64(p.Limit),
		}, true
	case protocol.MsgGetOnlineCount, protocol.MsgGetMaintenanceStatus:
		// No payload needed for these messages
		return nil, true
	}
	return nil, false
}

// encodeServerSystemMessages 编码系统相关消息
func encodeServerSystemMessages(msgType protocol.MessageType, payload any) (proto.Message, bool) {
	switch msgType {
	case protocol.MsgConnected:
		p := payload.(protocol.ConnectedPayload)
		return &pb.ConnectedPayload{
			DefaultTier: p.DefaultTier,
			PlayerId:    p.PlayerID,
			PlayerName:  p.PlayerName,
		}, true
	case protocol.MsgReconnected:
		p := payload.(protocol.ReconnectedPayload)
		var gameState *pb.GameStateDTO
		if p.GameState != nil {
			gameState = convert.GameStateDTOToProto(p.GameState)
		}
		return &pb.ReconnectedPayload{
			Casual: p.Casual, PracticeTier: p.PracticeTier,
			PlayerId:   p.PlayerID,
			PlayerName: p.PlayerName,
			RoomCode:   p.RoomCode,
			GameState:  gameState,
		}, true
	case protocol.MsgPong:
		p := payload.(protocol.PongPayload)
		return &pb.PongPayload{
			ClientTimestamp: p.ClientTimestamp,
			ServerTimestamp: p.ServerTimestamp,
		}, true
	case protocol.MsgOnlineCount:
		p := payload.(protocol.OnlineCountPayload)
		return &pb.OnlineCountPayload{
			Count: int64(p.Count),
		}, true
	case protocol.MsgMaintenancePull:
		p := payload.(protocol.MaintenanceStatusPayload)
		return &pb.MaintenanceStatusPayload{
			Maintenance: p.Maintenance,
		}, true
	case protocol.MsgMaintenancePush:
		p := payload.(protocol.MaintenancePayload)
		return &pb.MaintenancePayload{
			Maintenance: p.Maintenance,
		}, true
	case protocol.MsgStatsResult:
		p := payload.(protocol.StatsResultPayload)
		return &pb.StatsResultPayload{
			PlayerId:      p.PlayerID,
			PlayerName:    p.PlayerName,
			TotalGames:    int64(p.TotalGames),
			Wins:          int64(p.Wins),
			Losses:        int64(p.Losses),
			WinRate:       p.WinRate,
			LandlordGames: int64(p.LandlordGames),
			LandlordWins:  int64(p.LandlordWins),
			FarmerGames:   int64(p.FarmerGames),
			FarmerWins:    int64(p.FarmerWins),
			Score:         int64(p.Score),
			Rank:          int64(p.Rank),
			CurrentStreak: int64(p.CurrentStreak),
			MaxWinStreak:  int64(p.MaxWinStreak),
		}, true
	case protocol.MsgLeaderboardResult:
		p := payload.(protocol.LeaderboardResultPayload)
		return &pb.LeaderboardResultPayload{
			Type:    p.Type,
			Entries: convert.LeaderboardEntriesToProto(p.Entries),
		}, true
	case protocol.MsgError:
		p := payload.(protocol.ErrorPayload)
		return &pb.ErrorPayload{
			Code:        int64(p.Code),
			Message:     p.Message,
			RequestType: string(p.RequestType),
		}, true
	}
	return nil, false
}

// encodeServerRoomMessages 编码房间及玩家状态消息
func encodeServerRoomMessages(msgType protocol.MessageType, payload any) (proto.Message, bool) {
	switch msgType {
	case protocol.MsgPlayerOffline:
		p := payload.(protocol.PlayerOfflinePayload)
		return &pb.PlayerOfflinePayload{
			PlayerId:   p.PlayerID,
			PlayerName: p.PlayerName,
			Timeout:    int64(p.Timeout),
		}, true
	case protocol.MsgPlayerOnline:
		p := payload.(protocol.PlayerOnlinePayload)
		return &pb.PlayerOnlinePayload{
			PlayerId:   p.PlayerID,
			PlayerName: p.PlayerName,
		}, true
	case protocol.MsgRoomCreated:
		p := payload.(protocol.RoomCreatedPayload)
		return &pb.RoomCreatedPayload{
			RoomCode: p.RoomCode,
			Player:   convert.PlayerInfoToProto(&p.Player),
			OwnerId:  p.OwnerID,
		}, true
	case protocol.MsgRoomJoined:
		p := payload.(protocol.RoomJoinedPayload)
		return &pb.RoomJoinedPayload{
			RoomCode: p.RoomCode,
			Player:   convert.PlayerInfoToProto(&p.Player),
			Players:  convert.PlayerInfosToProto(p.Players),
			OwnerId:  p.OwnerID,
		}, true
	case protocol.MsgPlayerJoined:
		p := payload.(protocol.PlayerJoinedPayload)
		return &pb.PlayerJoinedPayload{
			Player: convert.PlayerInfoToProto(&p.Player),
		}, true
	case protocol.MsgPlayerLeft:
		p := payload.(protocol.PlayerLeftPayload)
		return &pb.PlayerLeftPayload{
			PlayerId:   p.PlayerID,
			PlayerName: p.PlayerName,
			OwnerId:    p.OwnerID,
		}, true
	case protocol.MsgPlayerReady:
		p := payload.(protocol.PlayerReadyPayload)
		return &pb.PlayerReadyPayload{
			PlayerId: p.PlayerID,
			Ready:    p.Ready,
		}, true
	case protocol.MsgRoomListResult:
		p := payload.(protocol.RoomListResultPayload)
		return &pb.RoomListResultPayload{
			Rooms: convert.RoomListItemsToProto(p.Rooms),
		}, true
	}
	return nil, false
}

// encodeServerGameMessages 编码游戏逻辑相关消息
func encodeServerGameMessages(msgType protocol.MessageType, payload any) (proto.Message, bool) {
	switch msgType {
	case protocol.MsgGameStart:
		p := payload.(protocol.GameStartPayload)
		return &pb.GameStartPayload{
			Players: convert.PlayerInfosToProto(p.Players),
		}, true
	case protocol.MsgDealCards:
		p := payload.(protocol.DealCardsPayload)
		return &pb.DealCardsPayload{
			BaseScore:   int64(p.BaseScore),
			Multiplier:  int64(p.Multiplier),
			DealId:      p.DealID,
			DealStartAt: p.DealStartAt,
			DealEndAt:   p.DealEndAt,
			ServerTime:  p.ServerTime,
			Cards:       convert.CardsToProto(p.Cards),
			BottomCards: convert.CardsToProto(p.BottomCards),
		}, true
	case protocol.MsgBidTurn:
		p := payload.(protocol.BidTurnPayload)
		return &pb.BidTurnPayload{
			TurnDeadline: p.TurnDeadline,
			ServerTime:   p.ServerTime,
			BidToken:     p.BidToken,
			PlayerId:     p.PlayerID,
			Timeout:      int64(p.Timeout),
			IsGrab:       p.IsGrab,
			Multiplier:   int64(p.Multiplier),
		}, true
	case protocol.MsgBidResult:
		p := payload.(protocol.BidResultPayload)
		return &pb.BidResultPayload{
			ActionToken: p.ActionToken,
			PlayerId:    p.PlayerID,
			PlayerName:  p.PlayerName,
			Bid:         p.Bid,
			IsGrab:      p.IsGrab,
			Multiplier:  int64(p.Multiplier),
		}, true
	case protocol.MsgLandlord:
		p := payload.(protocol.LandlordPayload)
		return &pb.LandlordPayload{
			PlayerId:    p.PlayerID,
			PlayerName:  p.PlayerName,
			BottomCards: convert.CardsToProto(p.BottomCards),
			Multiplier:  int64(p.Multiplier),
		}, true
	case protocol.MsgPlayTurn:
		p := payload.(protocol.PlayTurnPayload)
		return &pb.PlayTurnPayload{
			TurnDeadline: p.TurnDeadline,
			ServerTime:   p.ServerTime,
			TurnToken:    p.TurnToken,
			PlayerId:     p.PlayerID,
			Timeout:      int64(p.Timeout),
			MustPlay:     p.MustPlay,
			CanBeat:      p.CanBeat,
		}, true
	case protocol.MsgCardPlayed:
		p := payload.(protocol.CardPlayedPayload)
		return &pb.CardPlayedPayload{
			ActionToken: p.ActionToken,
			PlayerId:    p.PlayerID,
			PlayerName:  p.PlayerName,
			Cards:       convert.CardsToProto(p.Cards),
			CardsLeft:   int64(p.CardsLeft),
			HandType:    p.HandType,
			Multiplier:  int64(p.Multiplier),
		}, true
	case protocol.MsgPlayerPass:
		p := payload.(protocol.PlayerPassPayload)
		return &pb.PlayerPassPayload{
			ActionToken: p.ActionToken,
			PlayerId:    p.PlayerID,
			PlayerName:  p.PlayerName,
		}, true
	case protocol.MsgGameOver:
		p := payload.(protocol.GameOverPayload)
		return &pb.GameOverPayload{
			WinnerId:      p.WinnerID,
			WinnerName:    p.WinnerName,
			IsLandlord:    p.IsLandlord,
			PlayerHands:   convert.PlayerHandsToProto(p.PlayerHands),
			Multiplier:    int64(p.Multiplier),
			Scores:        convert.PlayerScoresToProto(p.Scores),
			SpringType:    p.SpringType,
			BaseScore:     int64(p.BaseScore),
			BidMultiplier: int64(p.BidMultiplier),
			BombCount:     int64(p.BombCount),
			RocketCount:   int64(p.RocketCount),
			Ranked:        p.Ranked,
			GameId:        p.GameID,
		}, true
	}
	return nil, false
}
