package session

import (
	"cmp"
	"crypto/rand"
	"log"
	"slices"
	"time"

	"github.com/palemoky/fight-the-landlord/internal/game/card"
	"github.com/palemoky/fight-the-landlord/internal/game/room"
	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/protocol/codec"
	"github.com/palemoky/fight-the-landlord/internal/protocol/convert"
	"github.com/palemoky/fight-the-landlord/internal/securerand"
	"github.com/palemoky/fight-the-landlord/internal/storage"
)

// Start 开始游戏
func (gs *GameSession) Start() {
	gs.mu.Lock()
	defer gs.mu.Unlock()

	// Disconnect/expiry can remove a matched room before session registration.
	if gs.state != GameStateInit || gs.room.GetState() == room.RoomStateEnded {
		return
	}
	gs.startBiddingRound()
}

// DealDuration is shared by first deals and redeals, independently of clients.
const DealDuration = 3870 * time.Millisecond

// startBiddingRound requires gs.mu.
func (gs *GameSession) startBiddingRound() {
	if gs.store != nil && !gs.inTransition {
		_ = gs.transition(func() error { gs.startBiddingRound(); return nil })
		return
	}
	gs.stopTimer()
	gs.cancelBotTurn()
	gs.stopDealTimer()
	gs.turnID++
	gs.bidToken = ""
	gs.dealID = rand.Text()
	gs.state = GameStateDealing
	gs.setRoomState(room.RoomStateDealing)
	gs.dealStartAt = time.Now()
	gs.dealEndAt = gs.dealStartAt.Add(DealDuration)
	gs.currentBidder = securerand.New().IntN(3)
	gs.dealNewRound()
	dealID := gs.dealID
	gs.timerMode = "deal"
	if !gs.inTransition {
		gs.dealTimer = time.AfterFunc(time.Until(gs.dealEndAt), func() { gs.finishDeal(dealID) })
	}
}

func (gs *GameSession) finishDeal(dealID string) {
	gs.mu.Lock()
	defer gs.mu.Unlock()
	if gs.state != GameStateDealing || gs.dealID != dealID || gs.room.GetState() == room.RoomStateEnded {
		return
	}
	_ = gs.transition(func() error {
		gs.stopDealTimer()
		gs.state = GameStateBidding
		gs.setRoomState(room.RoomStateBidding)
		gs.notifyBidTurn()
		return nil
	})
}

// stopDealTimer requires gs.mu. State and dealID also fence callbacks already queued.
func (gs *GameSession) stopDealTimer() {
	if gs.dealTimer != nil {
		gs.dealTimer.Stop()
		gs.dealTimer = nil
	}
}

// dealNewRound 重置本局状态并发牌（不进入叫地主流程；调用方需持有 gs.mu）
func (gs *GameSession) dealNewRound() {
	gs.publicPlays = nil
	gs.bidHistory = nil
	// 重置叫抢与倍数状态
	gs.landlordCaller = -1
	gs.landlordCandidate = -1
	gs.bidPasses = 0
	gs.declinedCall = [3]bool{}
	gs.grabDecided = [3]bool{}
	gs.bidMultiplier = 1
	gs.bombCount = 0
	gs.landlordPlays = 0
	gs.farmerPlays = 0
	for _, p := range gs.players {
		p.Hand = nil
		p.IsLandlord = false
	}
	gs.effect(func() { gs.room.ResetLandlords() })

	// 创建并洗牌
	gs.deck = card.NewDeck()
	gs.deck.Shuffle()

	// 发牌
	gs.deal()
	gs.startRecording()
}

// redeal 流局（无人叫地主）重新发牌（调用方需持有 gs.mu）
// 经典三人场（无明牌）：无论连续流局多少次，都重新叫地主。
func (gs *GameSession) redeal() {
	gs.finishRecording("redeal", nil)
	gs.redealCount++

	log.Printf("🔄 房间 %s 无人叫地主，第 %d 次流局，重新发牌", gs.room.Code, gs.redealCount)
	gs.startBiddingRound()
}

// deal 发牌
func (gs *GameSession) deal() {
	// 每人发 17 张
	for range 17 {
		for i := range 3 {
			gs.players[i].Hand = append(gs.players[i].Hand, gs.deck[0])
			gs.deck = gs.deck[1:]
		}
	}

	// 剩余 3 张为底牌
	gs.bottomCards = gs.deck

	// 排序手牌
	for _, p := range gs.players {
		slices.SortFunc(p.Hand, func(a, b card.Card) int {
			return cmp.Compare(b.Rank, a.Rank)
		})
	}

	// 发送手牌给各玩家（先不显示底牌）
	for _, p := range gs.players {
		gs.sendToPlayer(p.ID, codec.MustNewMessage(protocol.MsgDealCards, protocol.DealCardsPayload{
			DealID:      gs.dealID,
			DealStartAt: gs.dealStartAt.UnixMilli(),
			DealEndAt:   gs.dealEndAt.UnixMilli(),
			ServerTime:  time.Now().UnixMilli(),
			Cards:       convert.CardsToInfos(p.Hand),
			BottomCards: make([]protocol.CardInfo, 3), // 暂时不显示
		}))
	}
}

// endGame 结束游戏
func (gs *GameSession) endGame(winner *GamePlayer) {
	gs.stopDealTimer()
	gs.stopTimer()
	gs.cancelBotTurn()
	gs.finishRecording("completed", winner)
	// Enqueue before exposing the ended state or releasing seats for a new game.
	gs.recordGameResults(winner)
	gs.endedAt = time.Now()
	gs.state = GameStateEnded
	gs.setRoomState(room.RoomStateEnded)

	// 计算最终倍数与各玩家得分
	multiplier := gs.finalMultiplier(winner)
	scores := gs.computeScores(winner, multiplier)

	// 收集所有玩家剩余手牌
	playerHands := make([]protocol.PlayerHand, len(gs.players))
	for i, p := range gs.players {
		playerHands[i] = protocol.PlayerHand{
			PlayerID:   p.ID,
			PlayerName: p.Name,
			Cards:      convert.CardsToInfos(p.Hand),
		}
	}

	// 广播游戏结束
	gs.lastResult = codec.MustNewMessage(protocol.MsgGameOver, protocol.GameOverPayload{
		WinnerID:    winner.ID,
		WinnerName:  winner.Name,
		IsLandlord:  winner.IsLandlord,
		PlayerHands: playerHands,
		Multiplier:  multiplier,
		Scores:      scores,
		SpringType:  gs.springType(winner),
	})
	gs.broadcast(gs.lastResult)

	role := "农民"
	if winner.IsLandlord {
		role = "地主"
	}
	log.Printf("🎮 游戏结束！房间 %s，获胜者: %s (%s)，倍数: %d",
		gs.room.Code, winner.Name, role, multiplier)

	// 游戏结束，解散房间
	for _, p := range gs.players {
		playerID := p.ID
		gs.effect(func() {
			if client := gs.room.GetClient(playerID); client != nil {
				client.SetRoom("")
			}
		})
	}
}

// finalMultiplier 计算本局最终倍数：底倍 × 炸弹/王炸 × 春天/反春天
func (gs *GameSession) finalMultiplier(winner *GamePlayer) int {
	mult := max(gs.bidMultiplier, 1)

	// 炸弹与王炸：每个翻一倍
	for range gs.bombCount {
		mult *= 2
	}

	if gs.springType(winner) != "" {
		mult *= 2
	}
	return mult
}

func (gs *GameSession) springType(winner *GamePlayer) string {
	switch {
	case winner.IsLandlord && gs.farmerPlays == 0:
		return "spring"
	case !winner.IsLandlord && gs.landlordPlays == 1:
		return "anti_spring"
	default:
		return ""
	}
}

// computeScores 按最终倍数计算各玩家得分（地主独自对抗两名农民）
func (gs *GameSession) computeScores(winner *GamePlayer, mult int) []protocol.PlayerScore {
	landlordWins := winner.IsLandlord
	scores := make([]protocol.PlayerScore, len(gs.players))
	for i, p := range gs.players {
		var score int
		switch {
		case p.IsLandlord && landlordWins:
			score = 2 * mult
		case p.IsLandlord && !landlordWins:
			score = -2 * mult
		case !p.IsLandlord && landlordWins:
			score = -mult
		default: // 农民获胜
			score = mult
		}
		scores[i] = protocol.PlayerScore{
			PlayerID:   p.ID,
			PlayerName: p.Name,
			IsLandlord: p.IsLandlord,
			Score:      score,
		}
	}
	return scores
}

// recordGameResults 记录游戏结果到排行榜
func (gs *GameSession) recordGameResults(winner *GamePlayer) {
	if gs.store != nil {
		return
	} // The terminal snapshot contains the durable outbox.
	gameID := gs.dealID
	if gameID == "" {
		gameID = rand.Text()
	}
	leaderboard := gs.leaderboard
	if leaderboard == nil || !leaderboard.IsReady() {
		return
	}

	// 计算获胜方
	landlordWins := winner.IsLandlord

	for _, p := range gs.players {
		client := gs.room.GetClient(p.ID)
		if client != nil && client.IsBot() {
			continue // Bot 不计入排行榜
		}

		isWinner := false
		if landlordWins {
			isWinner = p.IsLandlord
		} else {
			isWinner = !p.IsLandlord
		}

		// 获取玩家名称
		playerName := p.Name
		if client != nil {
			playerName = client.GetName()
		}

		leaderboard.QueueGameResult(storage.GameResult{
			GameID: gameID, PlayerID: p.ID, PlayerName: playerName,
			IsLandlord: p.IsLandlord, IsWinner: isWinner,
		})
	}
}

// BelongsToRoom distinguishes successive games that reuse the same room code.
// The room pointer is immutable for the lifetime of a session.
func (gs *GameSession) BelongsToRoom(r *room.Room) bool { return gs.room == r }
