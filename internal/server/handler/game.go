package handler

import (
	"errors"

	"github.com/palemoky/fight-the-landlord/internal/apperrors"
	"github.com/palemoky/fight-the-landlord/internal/game/session"
	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/protocol/codec"
	"github.com/palemoky/fight-the-landlord/internal/types"
)

func (h *Handler) turnSession(client types.ClientInterface, request protocol.MessageType) *session.GameSession {
	if h.roomManager == nil {
		rejectRoomAction(client, request, apperrors.ErrGameNotStart)
		return nil
	}
	room := h.roomManager.GetRoom(client.GetRoom())
	if room == nil {
		rejectRoomAction(client, request, apperrors.ErrNotInRoom)
		return nil
	}
	gameSession := h.GetGameSession(room.Code)
	if gameSession == nil {
		rejectRoomAction(client, request, apperrors.ErrGameNotStart)
	}
	return gameSession
}

func rejectTurn(client types.ClientInterface, request protocol.MessageType, gs *session.GameSession, err error) {
	rejectRoomAction(client, request, err)
	if errors.Is(err, apperrors.ErrNotYourTurn) {
		gs.ResendTurnTo(client)
	}
}

// handleBid 处理叫地主
func (h *Handler) handleBid(client types.ClientInterface, msg *protocol.Message) {
	payload, err := codec.ParsePayload[protocol.BidPayload](msg)
	if err != nil {
		client.SendMessage(codec.NewRequestError(msg.Type, protocol.ErrCodeInvalidMsg, protocol.ErrorMessages[protocol.ErrCodeInvalidMsg]))
		return
	}
	gs := h.turnSession(client, msg.Type)
	if gs == nil {
		return
	}
	if err := gs.HandleBidTurn(client.GetID(), payload.Bid, payload.BidToken); err != nil {
		rejectTurn(client, msg.Type, gs, err)
	}
}

// 出牌和不出共用回合令牌。
func (h *Handler) handlePlayCards(client types.ClientInterface, msg *protocol.Message) {
	payload, err := codec.ParsePayload[protocol.PlayCardsPayload](msg)
	if err != nil {
		client.SendMessage(codec.NewRequestError(msg.Type, protocol.ErrCodeInvalidMsg, protocol.ErrorMessages[protocol.ErrCodeInvalidMsg]))
		return
	}
	gameSession := h.turnSession(client, msg.Type)
	if gameSession == nil {
		return
	}
	if msg.Type == protocol.MsgPass {
		err = gameSession.HandlePassTurn(client.GetID(), payload.TurnToken)
	} else {
		err = gameSession.HandlePlayCardsTurn(client.GetID(), payload.Cards, payload.TurnToken)
	}
	if err != nil {
		rejectTurn(client, msg.Type, gameSession, err)
	}
}
