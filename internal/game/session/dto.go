package session

import (
	"time"

	"github.com/palemoky/fight-the-landlord/internal/apperrors"
	"github.com/palemoky/fight-the-landlord/internal/game/card"
	"github.com/palemoky/fight-the-landlord/internal/game/room"
	"github.com/palemoky/fight-the-landlord/internal/game/rule"
	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/protocol/codec"
	"github.com/palemoky/fight-the-landlord/internal/protocol/convert"
	"github.com/palemoky/fight-the-landlord/internal/types"
)

// ReconnectClient serializes connection replacement with game decisions and broadcasts.
func (gs *GameSession) ReconnectClient(manager *room.RoomManager, client types.ClientInterface, sessions *SessionManager, payload *protocol.ReconnectedPayload) error {
	gs.mu.Lock()
	defer gs.mu.Unlock()
	if gs.stopped {
		return apperrors.ErrNotInRoom
	}
	if gs.pending != nil {
		if err := gs.commitPendingLocked(); err != nil {
			return err
		}
	}
	if err := manager.ReconnectPlayer(client, client); err != nil {
		return err
	}
	gs.playerOnlineLocked(client.GetID(), time.Now())
	if gs.pending != nil {
		return ErrPersistenceUnavailable
	}
	payload.Casual = gs.CasualPlayer != ""
	if !payload.Casual {
		payload.PracticeTier = gs.PracticeTier
	}
	payload.RoomCode = gs.room.Code
	payload.GameState = gs.buildGameStateDTOLocked(client.GetID(), sessions)
	client.SendMessage(codec.MustNewMessage(protocol.MsgReconnected, *payload))
	gs.resendTurnToLocked(client)
	if gs.state == GameStateEnded && gs.lastResult != nil {
		client.SendMessage(gs.gameOverMessage())
		client.SetRoom("")
	}
	return nil
}

// BuildGameStateDTO 构建游戏状态 DTO（用于重连等场景）
func (gs *GameSession) BuildGameStateDTO(playerID string, sessionManager *SessionManager) *protocol.GameStateDTO {
	gs.mu.RLock()
	defer gs.mu.RUnlock()
	return gs.buildGameStateDTOLocked(playerID, sessionManager)
}

func (gs *GameSession) buildGameStateDTOLocked(playerID string, sessionManager *SessionManager) *protocol.GameStateDTO {
	if gs.pending != nil {
		return nil
	}
	var hand []card.Card
	found := false
	for _, p := range gs.players {
		if p.ID == playerID {
			found = true
			hand = p.Hand
			break
		}
	}
	if !found {
		return nil
	}
	players := gs.snapshotPlayersLocked(sessionManager)
	phase, currentTurnID := gs.snapshotPhaseAndTurnLocked()
	var lastPlayed []card.Card
	lastPlayerID := ""
	lastType := ""
	if !gs.lastPlayedHand.IsEmpty() {
		lastPlayed = gs.lastPlayedHand.Cards
		lastPlayerID = gs.players[gs.lastPlayerIdx].ID
		lastType = gs.lastPlayedHand.Type.String()
	}
	bottomCards := gs.bottomCards
	if gs.state == GameStateBidding || gs.state == GameStateDealing {
		bottomCards = nil
	}
	mustPlay := gs.lastPlayerIdx == gs.currentPlayer || gs.lastPlayedHand.IsEmpty()
	canBeat := false
	if gs.state == GameStatePlaying && currentTurnID == playerID {
		canBeat = mustPlay || rule.CanBeatWithHand(hand, gs.lastPlayedHand)
	}
	deadline, paused := gs.snapshotTurnTiming()
	plays := make([]protocol.PublicPlay, len(gs.publicPlays))
	for i, p := range gs.publicPlays {
		plays[i] = p
		plays[i].Cards = append([]protocol.CardInfo{}, p.Cards...)
	}
	bids := make([]protocol.PublicBid, len(gs.bidHistory))
	for i, b := range gs.bidHistory {
		bids[i] = protocol.PublicBid{
			PlayerID:   b.PlayerID,
			PlayerName: b.PlayerName,
			Bid:        b.Bid,
			IsGrab:     b.IsGrab,
			Multiplier: b.Multiplier,
		}
	}
	return &protocol.GameStateDTO{
		BidHistory:      bids,
		LastActionToken: gs.actionReceipts[playerID],
		GameID:          gs.gameID, StateVersion: gs.revision, TurnToken: gs.playToken,
		BaseScore: baseScore, Multiplier: gs.multiplier(), PublicPlays: plays,
		TurnDeadline: deadline, TurnPaused: paused, LastHandType: lastType,
		DealID:       gs.dealID,
		DealStartAt:  gs.dealStartAt.UnixMilli(),
		DealEndAt:    gs.dealEndAt.UnixMilli(),
		ServerTime:   time.Now().UnixMilli(),
		Phase:        phase,
		Players:      players,
		Hand:         convert.CardsToInfos(hand),
		BottomCards:  convert.CardsToInfos(bottomCards),
		CurrentTurn:  currentTurnID,
		LastPlayed:   convert.CardsToInfos(lastPlayed),
		LastPlayerID: lastPlayerID,
		MustPlay:     mustPlay,
		CanBeat:      canBeat,
	}
}

// Snapshot helpers run with gs.mu held, preserving one consistent game view.
func (gs *GameSession) snapshotPlayersLocked(sessionManager *SessionManager) []protocol.PlayerInfo {
	players := make([]protocol.PlayerInfo, len(gs.players))
	for i, p := range gs.players {
		isBot := gs.room.IsPlayerBot(p.ID)
		players[i] = protocol.PlayerInfo{
			ID:         p.ID,
			Name:       p.Name,
			Seat:       p.Seat,
			IsLandlord: p.IsLandlord,
			CardsCount: len(p.Hand),
			Online:     sessionManager.IsOnline(p.ID) || isBot,
			IsBot:      isBot,
		}
	}
	return players
}

func (gs *GameSession) snapshotPhaseAndTurnLocked() (phase, currentTurn string) {
	switch gs.state {
	case GameStateDealing:
		return "dealing", ""
	case GameStateBidding:
		return "bidding", gs.players[gs.currentBidder].ID
	case GameStatePlaying:
		return "playing", gs.players[gs.currentPlayer].ID
	case GameStateEnded:
		return "ended", ""
	default:
		return "waiting", ""
	}
}

func (gs *GameSession) snapshotTurnTiming() (deadline int64, paused bool) {
	gs.timerMu.Lock()
	defer gs.timerMu.Unlock()
	// Commit effects run before the physical timers are armed.
	if gs.timerMode == "turn" {
		deadline = gs.timerStartTime.Add(gs.remainingTime).UnixMilli()
	}
	return deadline, gs.timerMode == "offline"
}

func (gs *GameSession) syncObserverTimers(actorID string) {
	turn := gs.turnID
	gs.effect(func() {
		if turn != gs.turnID {
			return // A queued presence change superseded this timer before commit.
		}
		for _, client := range gs.room.GetClients() {
			if client.GetID() != actorID && !client.IsBot() {
				gs.resendTurnToLocked(client)
			}
		}
	})
}

// ResendTurnTo 在重连后向指定玩家补发"当前回合"通知（叫地主/出牌），携带计时器的剩余时间。它只向单个客户端发送、不广播、不重启计时器，用于恢复重连玩家的操作提示（按钮、倒计时、叫/抢区分）。
func (gs *GameSession) ResendTurnTo(client types.ClientInterface) {
	gs.mu.RLock()
	defer gs.mu.RUnlock()
	if gs.pending != nil || gs.stopped {
		return
	}
	gs.resendTurnToLocked(client)
}

func (gs *GameSession) resendTurnToLocked(client types.ClientInterface) {
	deadline, _ := gs.snapshotTurnTiming()
	switch gs.state {
	case GameStateBidding:
		player := gs.players[gs.currentBidder]
		client.SendMessage(codec.MustNewMessage(protocol.MsgBidTurn, protocol.BidTurnPayload{
			ServerTime:   time.Now().UnixMilli(),
			TurnDeadline: deadline,
			BidToken:     gs.bidToken,
			PlayerID:     player.ID,
			Timeout:      gs.remainingTurnSeconds(gs.gameConfig.BidTimeout),
			IsGrab:       gs.landlordCaller != -1,
			Multiplier:   gs.bidMultiplier,
		}))
	case GameStatePlaying:
		player := gs.players[gs.currentPlayer]
		mustPlay := gs.lastPlayerIdx == gs.currentPlayer || gs.lastPlayedHand.IsEmpty()
		canBeat := mustPlay
		if !mustPlay {
			canBeat = rule.CanBeatWithHand(player.Hand, gs.lastPlayedHand)
		}
		client.SendMessage(codec.MustNewMessage(protocol.MsgPlayTurn, protocol.PlayTurnPayload{
			ServerTime:   time.Now().UnixMilli(),
			TurnDeadline: deadline,
			TurnToken:    gs.playToken,
			PlayerID:     player.ID,
			Timeout:      gs.remainingTurnSeconds(gs.gameConfig.TurnTimeout),
			MustPlay:     mustPlay,
			CanBeat:      canBeat && client.GetID() == player.ID,
		}))
	}
}

// remainingTurnSeconds 返回当前回合计时器剩余秒数；无计时器时回退到 fallback
func (gs *GameSession) remainingTurnSeconds(fallback int) int {
	gs.timerMu.Lock()
	defer gs.timerMu.Unlock()

	if gs.timerMode == "offline" {
		return 0
	}
	if gs.timerMode != "turn" || gs.timerStartTime.IsZero() {
		return fallback
	}
	remaining := time.Until(gs.timerStartTime.Add(gs.remainingTime))
	if remaining <= 0 {
		return 0
	}
	return int((remaining + time.Second - 1) / time.Second)
}

// WithReadLock 在读锁内检查状态
func (gs *GameSession) WithReadLock(serialize func()) {
	gs.mu.RLock()
	defer gs.mu.RUnlock()
	serialize()
}

// GetStateForSerialization 获取state用于序列化
func (gs *GameSession) GetStateForSerialization() GameState {
	return gs.state
}

// GetCurrentPlayerForSerialization 获取currentPlayer用于序列化
func (gs *GameSession) GetCurrentPlayerForSerialization() int {
	return gs.currentPlayer
}

// GetCurrentBidderForSerialization 获取当前叫/抢地主玩家索引
func (gs *GameSession) GetCurrentBidderForSerialization() int {
	return gs.currentBidder
}

// GetPlayersForSerialization 获取players用于序列化
func (gs *GameSession) GetPlayersForSerialization() []*GamePlayer {
	return gs.players
}
