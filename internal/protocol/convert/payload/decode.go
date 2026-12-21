package payload

import (
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/protocol/convert"
	"github.com/palemoky/fight-the-landlord/internal/protocol/pb"
)

// DecodePayload 从 protobuf bytes 解码为 Go struct
func DecodePayload(msgType protocol.MessageType, data []byte, target any) error {
	if hasNoPayload(msgType) {
		if len(data) != 0 {
			return fmt.Errorf("message %q does not accept a payload", msgType)
		}
		return nil
	}

	for _, decode := range [...]func(protocol.MessageType, []byte, any) (bool, error){
		decodeClientPayload, decodeConnectionMessages, decodeInfoMessages,
		decodePlayerStateMessages, decodeRoomStateMessages, decodeBiddingMessages, decodePlayingMessages,
	} {
		if handled, err := decode(msgType, data, target); handled {
			return err
		}
	}

	return fmt.Errorf("unknown message type %q", msgType)
}

func assignPayload[T any](target any, value T) error {
	dest, ok := target.(*T)
	if !ok || dest == nil {
		return fmt.Errorf("expected non-nil *%T target, got %T", value, target)
	}
	*dest = value
	return nil
}

// decodeClientPayload 解码客户端发送的消息
// 返回 (是否处理了该消息类型, 错误)
func decodeClientPayload(msgType protocol.MessageType, data []byte, target any) (bool, error) {
	switch msgType {
	case protocol.MsgPing:
		var pbMsg pb.PingPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.PingPayload{
			Timestamp: pbMsg.Timestamp,
		})
	case protocol.MsgPracticeMatch:
		var pbMsg pb.PracticeMatchPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.PracticeMatchPayload{Tier: pbMsg.Tier, Casual: pbMsg.Casual})
	case protocol.MsgJoinRoom:
		var pbMsg pb.JoinRoomPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.JoinRoomPayload{
			RoomCode: pbMsg.RoomCode,
		})
	case protocol.MsgBid:
		var pbMsg pb.BidPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.BidPayload{
			BidToken: pbMsg.BidToken,
			Bid:      pbMsg.Bid,
		})
	case protocol.MsgPlayCards, protocol.MsgPass:
		var pbMsg pb.PlayCardsPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.PlayCardsPayload{
			TurnToken: pbMsg.TurnToken,
			Cards:     convert.ProtoToCards(pbMsg.Cards),
		})
	case protocol.MsgGetLeaderboard:
		var pbMsg pb.GetLeaderboardPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.GetLeaderboardPayload{
			Type:   pbMsg.Type,
			Offset: int(pbMsg.Offset),
			Limit:  int(pbMsg.Limit),
		})
	}
	return false, nil
}

// decodeConnectionMessages 解码连接相关消息
func decodeConnectionMessages(msgType protocol.MessageType, data []byte, target any) (bool, error) {
	switch msgType {
	case protocol.MsgBotFillStatus:
		var status pb.BotFillStatusPayload
		if err := proto.Unmarshal(data, &status); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.BotFillStatusPayload{ServerTime: status.ServerTime, Deadline: status.Deadline})
	case protocol.MsgConnected:
		var pbMsg pb.ConnectedPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.ConnectedPayload{
			DefaultTier: pbMsg.DefaultTier,
			PlayerID:    pbMsg.PlayerId,
			PlayerName:  pbMsg.PlayerName,
		})
	case protocol.MsgPong:
		var pbMsg pb.PongPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.PongPayload{
			ClientTimestamp: pbMsg.ClientTimestamp,
			ServerTimestamp: pbMsg.ServerTimestamp,
		})
	case protocol.MsgReconnected:
		var pbMsg pb.ReconnectedPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		var gameState *protocol.GameStateDTO
		if pbMsg.GameState != nil {
			gameState = convert.ProtoToGameStateDTO(pbMsg.GameState)
		}
		return true, assignPayload(target, protocol.ReconnectedPayload{
			Casual:       pbMsg.Casual,
			PracticeTier: pbMsg.PracticeTier,
			PlayerID:     pbMsg.PlayerId,
			PlayerName:   pbMsg.PlayerName,
			RoomCode:     pbMsg.RoomCode,
			GameState:    gameState,
		})
	case protocol.MsgError:
		var pbMsg pb.ErrorPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.ErrorPayload{
			Code:        int(pbMsg.Code),
			Message:     pbMsg.Message,
			RequestType: protocol.MessageType(pbMsg.RequestType),
		})
	}
	return false, nil
}

// decodeInfoMessages 解码信息查询相关消息
func decodeInfoMessages(msgType protocol.MessageType, data []byte, target any) (bool, error) {
	switch msgType {
	case protocol.MsgOnlineCount:
		var pbMsg pb.OnlineCountPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.OnlineCountPayload{
			Count: int(pbMsg.Count),
		})
	case protocol.MsgMaintenancePull:
		var pbMsg pb.MaintenanceStatusPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.MaintenanceStatusPayload{
			Maintenance: pbMsg.Maintenance,
		})
	case protocol.MsgMaintenancePush:
		var pbMsg pb.MaintenancePayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.MaintenancePayload{
			Maintenance: pbMsg.Maintenance,
		})
	case protocol.MsgStatsResult:
		var pbMsg pb.StatsResultPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.StatsResultPayload{
			PlayerID:      pbMsg.PlayerId,
			PlayerName:    pbMsg.PlayerName,
			TotalGames:    int(pbMsg.TotalGames),
			Wins:          int(pbMsg.Wins),
			Losses:        int(pbMsg.Losses),
			WinRate:       pbMsg.WinRate,
			LandlordGames: int(pbMsg.LandlordGames),
			LandlordWins:  int(pbMsg.LandlordWins),
			FarmerGames:   int(pbMsg.FarmerGames),
			FarmerWins:    int(pbMsg.FarmerWins),
			Score:         int(pbMsg.Score),
			Rank:          int(pbMsg.Rank),
			CurrentStreak: int(pbMsg.CurrentStreak),
			MaxWinStreak:  int(pbMsg.MaxWinStreak),
		})
	case protocol.MsgLeaderboardResult:
		var pbMsg pb.LeaderboardResultPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.LeaderboardResultPayload{
			Type:    pbMsg.Type,
			Entries: convert.ProtoToLeaderboardEntries(pbMsg.Entries),
		})
	}
	return false, nil
}

// decodePlayerStateMessages 解码玩家状态消息
func decodePlayerStateMessages(msgType protocol.MessageType, data []byte, target any) (bool, error) {
	switch msgType {
	case protocol.MsgPlayerOffline:
		var pbMsg pb.PlayerOfflinePayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.PlayerOfflinePayload{
			PlayerID:   pbMsg.PlayerId,
			PlayerName: pbMsg.PlayerName,
			Timeout:    int(pbMsg.Timeout),
		})
	case protocol.MsgPlayerOnline:
		var pbMsg pb.PlayerOnlinePayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.PlayerOnlinePayload{
			PlayerID:   pbMsg.PlayerId,
			PlayerName: pbMsg.PlayerName,
		})
	case protocol.MsgPlayerJoined:
		var pbMsg pb.PlayerJoinedPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.PlayerJoinedPayload{
			Player: convert.ProtoToPlayerInfo(pbMsg.Player),
		})
	case protocol.MsgPlayerLeft:
		var pbMsg pb.PlayerLeftPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.PlayerLeftPayload{
			PlayerID:   pbMsg.PlayerId,
			PlayerName: pbMsg.PlayerName,
			OwnerID:    pbMsg.OwnerId,
		})
	case protocol.MsgPlayerReady:
		var pbMsg pb.PlayerReadyPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.PlayerReadyPayload{
			PlayerID: pbMsg.PlayerId,
			Ready:    pbMsg.Ready,
		})
	}
	return false, nil
}

// decodeRoomStateMessages 解码房间状态消息
func decodeRoomStateMessages(msgType protocol.MessageType, data []byte, target any) (bool, error) {
	switch msgType {
	case protocol.MsgRoomCreated:
		var pbMsg pb.RoomCreatedPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.RoomCreatedPayload{
			RoomCode: pbMsg.RoomCode,
			Player:   convert.ProtoToPlayerInfo(pbMsg.Player),
			OwnerID:  pbMsg.OwnerId,
		})
	case protocol.MsgRoomJoined:
		var pbMsg pb.RoomJoinedPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.RoomJoinedPayload{
			RoomCode: pbMsg.RoomCode,
			Player:   convert.ProtoToPlayerInfo(pbMsg.Player),
			Players:  convert.ProtoToPlayerInfos(pbMsg.Players),
			OwnerID:  pbMsg.OwnerId,
		})
	case protocol.MsgRoomListResult:
		var pbMsg pb.RoomListResultPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.RoomListResultPayload{
			Rooms: convert.ProtoToRoomListItems(pbMsg.Rooms),
		})
	}
	return false, nil
}

// decodeBiddingMessages 解码叫地主阶段消息
func decodeBiddingMessages(msgType protocol.MessageType, data []byte, target any) (bool, error) {
	switch msgType {
	case protocol.MsgGameStart:
		var pbMsg pb.GameStartPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.GameStartPayload{
			Players: convert.ProtoToPlayerInfos(pbMsg.Players),
		})
	case protocol.MsgDealCards:
		var pbMsg pb.DealCardsPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.DealCardsPayload{
			BaseScore:   int(pbMsg.BaseScore),
			Multiplier:  int(pbMsg.Multiplier),
			DealID:      pbMsg.DealId,
			DealStartAt: pbMsg.DealStartAt,
			DealEndAt:   pbMsg.DealEndAt,
			ServerTime:  pbMsg.ServerTime,
			Cards:       convert.ProtoToCards(pbMsg.Cards),
			BottomCards: convert.ProtoToCards(pbMsg.BottomCards),
		})
	case protocol.MsgBidTurn:
		var pbMsg pb.BidTurnPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.BidTurnPayload{
			TurnDeadline: pbMsg.TurnDeadline,
			ServerTime:   pbMsg.ServerTime,
			BidToken:     pbMsg.BidToken,
			PlayerID:     pbMsg.PlayerId,
			Timeout:      int(pbMsg.Timeout),
			IsGrab:       pbMsg.IsGrab,
			Multiplier:   int(pbMsg.Multiplier),
		})
	case protocol.MsgBidResult:
		var pbMsg pb.BidResultPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.BidResultPayload{
			ActionToken: pbMsg.ActionToken,
			PlayerID:    pbMsg.PlayerId,
			PlayerName:  pbMsg.PlayerName,
			Bid:         pbMsg.Bid,
			IsGrab:      pbMsg.IsGrab,
			Multiplier:  int(pbMsg.Multiplier),
		})
	case protocol.MsgLandlord:
		var pbMsg pb.LandlordPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.LandlordPayload{
			PlayerID:    pbMsg.PlayerId,
			PlayerName:  pbMsg.PlayerName,
			BottomCards: convert.ProtoToCards(pbMsg.BottomCards),
			Multiplier:  int(pbMsg.Multiplier),
		})
	}
	return false, nil
}

// decodePlayingMessages 解码出牌阶段消息
func decodePlayingMessages(msgType protocol.MessageType, data []byte, target any) (bool, error) {
	switch msgType {
	case protocol.MsgPlayTurn:
		var pbMsg pb.PlayTurnPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.PlayTurnPayload{
			TurnDeadline: pbMsg.TurnDeadline,
			ServerTime:   pbMsg.ServerTime,
			TurnToken:    pbMsg.TurnToken,
			PlayerID:     pbMsg.PlayerId,
			Timeout:      int(pbMsg.Timeout),
			MustPlay:     pbMsg.MustPlay,
			CanBeat:      pbMsg.CanBeat,
		})
	case protocol.MsgCardPlayed:
		var pbMsg pb.CardPlayedPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.CardPlayedPayload{
			ActionToken: pbMsg.ActionToken,
			PlayerID:    pbMsg.PlayerId,
			PlayerName:  pbMsg.PlayerName,
			Cards:       convert.ProtoToCards(pbMsg.Cards),
			CardsLeft:   int(pbMsg.CardsLeft),
			HandType:    pbMsg.HandType,
			Multiplier:  int(pbMsg.Multiplier),
		})
	case protocol.MsgPlayerPass:
		var pbMsg pb.PlayerPassPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.PlayerPassPayload{
			ActionToken: pbMsg.ActionToken,
			PlayerID:    pbMsg.PlayerId,
			PlayerName:  pbMsg.PlayerName,
		})
	case protocol.MsgGameOver:
		var pbMsg pb.GameOverPayload
		if err := proto.Unmarshal(data, &pbMsg); err != nil {
			return true, err
		}
		return true, assignPayload(target, protocol.GameOverPayload{
			WinnerID:      pbMsg.WinnerId,
			WinnerName:    pbMsg.WinnerName,
			IsLandlord:    pbMsg.IsLandlord,
			PlayerHands:   convert.ProtoToPlayerHands(pbMsg.PlayerHands),
			Multiplier:    int(pbMsg.Multiplier),
			Scores:        convert.ProtoToPlayerScores(pbMsg.Scores),
			SpringType:    pbMsg.SpringType,
			BaseScore:     int(pbMsg.BaseScore),
			BidMultiplier: int(pbMsg.BidMultiplier),
			BombCount:     int(pbMsg.BombCount),
			RocketCount:   int(pbMsg.RocketCount),
			Ranked:        pbMsg.Ranked,
			GameID:        pbMsg.GameId,
		})
	}
	return false, nil
}
