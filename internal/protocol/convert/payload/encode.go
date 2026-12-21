package payload

import (
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/protocol/convert"
	"github.com/palemoky/fight-the-landlord/internal/protocol/pb"
)

// EncodePayload 将 Go struct payload 编码为 protobuf bytes。
func EncodePayload(msgType protocol.MessageType, payload any) ([]byte, error) {
	if hasNoPayload(msgType) {
		if payload != nil {
			return nil, fmt.Errorf("message %q does not accept a payload", msgType)
		}
		return nil, nil
	}

	switch msgType {
	case protocol.MsgBotFillStatus:
		return marshalPayload(payload, func(p protocol.BotFillStatusPayload) proto.Message {
			return &pb.BotFillStatusPayload{ServerTime: p.ServerTime, Deadline: p.Deadline}
		})
	case protocol.MsgPing:
		return marshalPayload(payload, func(p protocol.PingPayload) proto.Message {
			return &pb.PingPayload{
				Timestamp: p.Timestamp,
			}
		})
	case protocol.MsgPracticeMatch:
		return marshalPayload(payload, func(p protocol.PracticeMatchPayload) proto.Message {
			return &pb.PracticeMatchPayload{Tier: p.Tier, Casual: p.Casual}
		})
	case protocol.MsgJoinRoom:
		return marshalPayload(payload, func(p protocol.JoinRoomPayload) proto.Message {
			return &pb.JoinRoomPayload{
				RoomCode: p.RoomCode,
			}
		})
	case protocol.MsgBid:
		return marshalPayload(payload, func(p protocol.BidPayload) proto.Message {
			return &pb.BidPayload{
				BidToken: p.BidToken,
				Bid:      p.Bid,
			}
		})
	case protocol.MsgPlayCards, protocol.MsgPass:
		return marshalPayload(payload, func(p protocol.PlayCardsPayload) proto.Message {
			return &pb.PlayCardsPayload{
				TurnToken: p.TurnToken,
				Cards:     convert.CardsToProto(p.Cards),
			}
		})
	case protocol.MsgGetLeaderboard:
		return marshalPayload(payload, func(p protocol.GetLeaderboardPayload) proto.Message {
			return &pb.GetLeaderboardPayload{
				Type:   p.Type,
				Offset: int64(p.Offset),
				Limit:  int64(p.Limit),
			}
		})
	case protocol.MsgConnected:
		return marshalPayload(payload, func(p protocol.ConnectedPayload) proto.Message {
			return &pb.ConnectedPayload{
				DefaultTier: p.DefaultTier,
				PlayerId:    p.PlayerID,
				PlayerName:  p.PlayerName,
			}
		})
	case protocol.MsgReconnected:
		return marshalPayload(payload, func(p protocol.ReconnectedPayload) proto.Message {
			var gameState *pb.GameStateDTO
			if p.GameState != nil {
				gameState = convert.GameStateDTOToProto(p.GameState)
			}
			return &pb.ReconnectedPayload{
				Casual:       p.Casual,
				PracticeTier: p.PracticeTier,
				PlayerId:     p.PlayerID,
				PlayerName:   p.PlayerName,
				RoomCode:     p.RoomCode,
				GameState:    gameState,
			}
		})
	case protocol.MsgPong:
		return marshalPayload(payload, func(p protocol.PongPayload) proto.Message {
			return &pb.PongPayload{
				ClientTimestamp: p.ClientTimestamp,
				ServerTimestamp: p.ServerTimestamp,
			}
		})
	case protocol.MsgOnlineCount:
		return marshalPayload(payload, func(p protocol.OnlineCountPayload) proto.Message {
			return &pb.OnlineCountPayload{
				Count: int64(p.Count),
			}
		})
	case protocol.MsgMaintenancePull:
		return marshalPayload(payload, func(p protocol.MaintenanceStatusPayload) proto.Message {
			return &pb.MaintenanceStatusPayload{
				Maintenance: p.Maintenance,
			}
		})
	case protocol.MsgMaintenancePush:
		return marshalPayload(payload, func(p protocol.MaintenancePayload) proto.Message {
			return &pb.MaintenancePayload{
				Maintenance: p.Maintenance,
			}
		})
	case protocol.MsgStatsResult:
		return marshalPayload(payload, func(p protocol.StatsResultPayload) proto.Message {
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
			}
		})
	case protocol.MsgLeaderboardResult:
		return marshalPayload(payload, func(p protocol.LeaderboardResultPayload) proto.Message {
			return &pb.LeaderboardResultPayload{
				Type:    p.Type,
				Entries: convert.LeaderboardEntriesToProto(p.Entries),
			}
		})
	case protocol.MsgError:
		return marshalPayload(payload, func(p protocol.ErrorPayload) proto.Message {
			return &pb.ErrorPayload{
				Code:        int64(p.Code),
				Message:     p.Message,
				RequestType: string(p.RequestType),
			}
		})
	case protocol.MsgPlayerOffline:
		return marshalPayload(payload, func(p protocol.PlayerOfflinePayload) proto.Message {
			return &pb.PlayerOfflinePayload{
				PlayerId:   p.PlayerID,
				PlayerName: p.PlayerName,
				Timeout:    int64(p.Timeout),
			}
		})
	case protocol.MsgPlayerOnline:
		return marshalPayload(payload, func(p protocol.PlayerOnlinePayload) proto.Message {
			return &pb.PlayerOnlinePayload{
				PlayerId:   p.PlayerID,
				PlayerName: p.PlayerName,
			}
		})
	case protocol.MsgRoomCreated:
		return marshalPayload(payload, func(p protocol.RoomCreatedPayload) proto.Message {
			return &pb.RoomCreatedPayload{
				RoomCode: p.RoomCode,
				Player:   convert.PlayerInfoToProto(&p.Player),
				OwnerId:  p.OwnerID,
			}
		})
	case protocol.MsgRoomJoined:
		return marshalPayload(payload, func(p protocol.RoomJoinedPayload) proto.Message {
			return &pb.RoomJoinedPayload{
				RoomCode: p.RoomCode,
				Player:   convert.PlayerInfoToProto(&p.Player),
				Players:  convert.PlayerInfosToProto(p.Players),
				OwnerId:  p.OwnerID,
			}
		})
	case protocol.MsgPlayerJoined:
		return marshalPayload(payload, func(p protocol.PlayerJoinedPayload) proto.Message {
			return &pb.PlayerJoinedPayload{
				Player: convert.PlayerInfoToProto(&p.Player),
			}
		})
	case protocol.MsgPlayerLeft:
		return marshalPayload(payload, func(p protocol.PlayerLeftPayload) proto.Message {
			return &pb.PlayerLeftPayload{
				PlayerId:   p.PlayerID,
				PlayerName: p.PlayerName,
				OwnerId:    p.OwnerID,
			}
		})
	case protocol.MsgPlayerReady:
		return marshalPayload(payload, func(p protocol.PlayerReadyPayload) proto.Message {
			return &pb.PlayerReadyPayload{
				PlayerId: p.PlayerID,
				Ready:    p.Ready,
			}
		})
	case protocol.MsgRoomListResult:
		return marshalPayload(payload, func(p protocol.RoomListResultPayload) proto.Message {
			return &pb.RoomListResultPayload{
				Rooms: convert.RoomListItemsToProto(p.Rooms),
			}
		})
	case protocol.MsgGameStart:
		return marshalPayload(payload, func(p protocol.GameStartPayload) proto.Message {
			return &pb.GameStartPayload{
				Players: convert.PlayerInfosToProto(p.Players),
			}
		})
	case protocol.MsgDealCards:
		return marshalPayload(payload, func(p protocol.DealCardsPayload) proto.Message {
			return &pb.DealCardsPayload{
				BaseScore:   int64(p.BaseScore),
				Multiplier:  int64(p.Multiplier),
				DealId:      p.DealID,
				DealStartAt: p.DealStartAt,
				DealEndAt:   p.DealEndAt,
				ServerTime:  p.ServerTime,
				Cards:       convert.CardsToProto(p.Cards),
				BottomCards: convert.CardsToProto(p.BottomCards),
			}
		})
	case protocol.MsgBidTurn:
		return marshalPayload(payload, func(p protocol.BidTurnPayload) proto.Message {
			return &pb.BidTurnPayload{
				TurnDeadline: p.TurnDeadline,
				ServerTime:   p.ServerTime,
				BidToken:     p.BidToken,
				PlayerId:     p.PlayerID,
				Timeout:      int64(p.Timeout),
				IsGrab:       p.IsGrab,
				Multiplier:   int64(p.Multiplier),
			}
		})
	case protocol.MsgBidResult:
		return marshalPayload(payload, func(p protocol.BidResultPayload) proto.Message {
			return &pb.BidResultPayload{
				ActionToken: p.ActionToken,
				PlayerId:    p.PlayerID,
				PlayerName:  p.PlayerName,
				Bid:         p.Bid,
				IsGrab:      p.IsGrab,
				Multiplier:  int64(p.Multiplier),
			}
		})
	case protocol.MsgLandlord:
		return marshalPayload(payload, func(p protocol.LandlordPayload) proto.Message {
			return &pb.LandlordPayload{
				PlayerId:    p.PlayerID,
				PlayerName:  p.PlayerName,
				BottomCards: convert.CardsToProto(p.BottomCards),
				Multiplier:  int64(p.Multiplier),
			}
		})
	case protocol.MsgPlayTurn:
		return marshalPayload(payload, func(p protocol.PlayTurnPayload) proto.Message {
			return &pb.PlayTurnPayload{
				TurnDeadline: p.TurnDeadline,
				ServerTime:   p.ServerTime,
				TurnToken:    p.TurnToken,
				PlayerId:     p.PlayerID,
				Timeout:      int64(p.Timeout),
				MustPlay:     p.MustPlay,
				CanBeat:      p.CanBeat,
			}
		})
	case protocol.MsgCardPlayed:
		return marshalPayload(payload, func(p protocol.CardPlayedPayload) proto.Message {
			return &pb.CardPlayedPayload{
				ActionToken: p.ActionToken,
				PlayerId:    p.PlayerID,
				PlayerName:  p.PlayerName,
				Cards:       convert.CardsToProto(p.Cards),
				CardsLeft:   int64(p.CardsLeft),
				HandType:    p.HandType,
				Multiplier:  int64(p.Multiplier),
			}
		})
	case protocol.MsgPlayerPass:
		return marshalPayload(payload, func(p protocol.PlayerPassPayload) proto.Message {
			return &pb.PlayerPassPayload{
				ActionToken: p.ActionToken,
				PlayerId:    p.PlayerID,
				PlayerName:  p.PlayerName,
			}
		})
	case protocol.MsgGameOver:
		return marshalPayload(payload, func(p protocol.GameOverPayload) proto.Message {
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
			}
		})
	default:
		return nil, fmt.Errorf("unknown message type %q", msgType)
	}
}

func marshalPayload[T any](payload any, convertPayload func(T) proto.Message) ([]byte, error) {
	switch value := payload.(type) {
	case nil:
		return nil, nil
	case T:
		return proto.Marshal(convertPayload(value))
	case *T:
		if value != nil {
			return proto.Marshal(convertPayload(*value))
		}
	}
	var expected T
	return nil, fmt.Errorf("expected %T or non-nil *%T payload, got %T", expected, expected, payload)
}

func hasNoPayload(msgType protocol.MessageType) bool {
	switch msgType {
	case protocol.MsgCreateRoom, protocol.MsgLeaveRoom, protocol.MsgCancelMatch, protocol.MsgMatchCanceled,
		protocol.MsgHumansOnly, protocol.MsgFillBots,
		protocol.MsgQuickMatch, protocol.MsgReady, protocol.MsgCancelReady, protocol.MsgStartGame,
		protocol.MsgGetStats, protocol.MsgGetRoomList, protocol.MsgGetOnlineCount, protocol.MsgGetMaintenanceStatus,
		protocol.MsgMatchFound, protocol.MsgRoundResult:
		return true
	}
	return false
}
