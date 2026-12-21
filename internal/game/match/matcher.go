package match

import (
	"context"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/palemoky/fight-the-landlord/internal/bot"
	"github.com/palemoky/fight-the-landlord/internal/config"
	"github.com/palemoky/fight-the-landlord/internal/game/room"
	"github.com/palemoky/fight-the-landlord/internal/game/session"
	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/protocol/codec"
	"github.com/palemoky/fight-the-landlord/internal/storage"
	"github.com/palemoky/fight-the-landlord/internal/types"
)

// SessionRegistrationFunc 游戏会话注册回调
type SessionRegistrationFunc func(roomCode string, gs *session.GameSession)

// Matcher 匹配系统
type Matcher struct {
	workers         sync.WaitGroup
	withClients     func([]types.ClientInterface, func()) bool
	roomManager     *room.RoomManager
	store           *storage.SQLiteStore
	gameConfig      config.GameConfig
	botEngine       bot.DecisionEngine
	botCfg          config.BotConfig
	registerSession SessionRegistrationFunc
	queue           []types.ClientInterface
	practicePending map[string]bool
	botFillTimer    *time.Timer
	stopped         bool
	mu              sync.Mutex
}

// MatcherDeps 匹配器依赖
type MatcherDeps struct {
	WithClients     func([]types.ClientInterface, func()) bool
	RoomManager     *room.RoomManager
	Store           *storage.SQLiteStore
	GameConfig      config.GameConfig
	BotEngine       bot.DecisionEngine
	BotConfig       config.BotConfig
	RegisterSession SessionRegistrationFunc
}

// NewMatcher 创建匹配器
func NewMatcher(deps MatcherDeps) *Matcher {
	return &Matcher{
		roomManager:     deps.RoomManager,
		withClients:     deps.WithClients,
		store:           deps.Store,
		gameConfig:      deps.GameConfig,
		botEngine:       deps.BotEngine,
		botCfg:          deps.BotConfig,
		registerSession: deps.RegisterSession,
		queue:           make([]types.ClientInterface, 0),
		practicePending: make(map[string]bool),
	}
}

func (m *Matcher) queueIndexLocked(id string) int {
	return slices.IndexFunc(m.queue, func(c types.ClientInterface) bool { return c.GetID() == id })
}

// AddToQueue 加入匹配队列
func (m *Matcher) AddToQueue(client types.ClientInterface) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.stopped || client.GetRoom() != "" || m.practicePending[client.GetID()] || m.queueIndexLocked(client.GetID()) >= 0 {
		return
	}

	m.queue = append(m.queue, client)
	log.Printf("🔍 玩家 %s 加入匹配队列，当前队列长度: %d", client.GetName(), len(m.queue))

	m.tryMatch()
}

// RemoveFromQueue 从匹配队列移除
func (m *Matcher) RemoveFromQueue(client types.ClientInterface) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	i := m.queueIndexLocked(client.GetID())
	if i < 0 {
		return false
	}
	m.queue = slices.Delete(m.queue, i, i+1)
	log.Printf("🔍 玩家 %s 离开匹配队列", client.GetName())
	if len(m.queue) == 0 {
		m.cancelBotFillTimer()
	}
	return true
}

func (m *Matcher) startBotFillTimer() {
	timeout := time.Duration(m.botCfg.BotFillTimeout) * time.Second
	log.Printf("🤖 等待玩家加入（%ds 后由 Bot 填充剩余座位）", m.botCfg.BotFillTimeout)
	var timer *time.Timer
	timer = time.AfterFunc(timeout, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.botFillTimer != timer {
			return // Stop raced with a callback already waiting on m.mu.
		}
		m.botFillTimer = nil
		for len(m.queue) < 3 {
			bot := bot.NewBotClient(m.botEngine)
			m.queue = append(m.queue, bot)
			log.Printf("🤖 Bot %s 加入匹配队列", bot.GetName())
		}
		m.tryMatch()
	})
	m.botFillTimer = timer
}

func (m *Matcher) cancelBotFillTimer() {
	if m.botFillTimer != nil {
		m.botFillTimer.Stop()
		m.botFillTimer = nil
	}
}

// Stop prevents pending callbacks from refilling the queue during shutdown.
func (m *Matcher) Stop() {
	m.mu.Lock()
	m.stopped = true
	m.cancelBotFillTimer()
	m.queue = nil
	m.mu.Unlock()
	m.workers.Wait()
}

// tryMatch runs under m.mu. Give each worker its own seats before clearing
// the corresponding references in the queue's backing array.
func (m *Matcher) tryMatch() {
	for len(m.queue) >= 3 {
		m.cancelBotFillTimer()
		players := slices.Clone(m.queue[:3])
		m.queue = slices.Delete(m.queue, 0, 3)
		m.workers.Go(func() { m.createMatchRoom(players, "", "", false) })
	}
	if len(m.queue) > 0 && m.botCfg.Enabled && m.botEngine != nil && m.botFillTimer == nil {
		m.startBotFillTimer()
	}
}

func (m *Matcher) createMatchRoom(players []types.ClientInterface, tier, casualPlayer string, practice bool) {
	created := false
	create := func() {
		created = m.createMatchRoomLocked(players, tier, casualPlayer)
	}
	if m.withClients != nil {
		m.withClients(players, create)
	} else {
		create()
	}
	if created {
		return
	}

	// Recheck each socket under its own reservation: it might have been
	// replaced or joined another room since the failed group check.
	for _, player := range players {
		if player.IsBot() {
			player.Close()
			continue
		}
		recoverSeat := func() {
			if practice {
				player.SendMessage(codec.NewRequestError(protocol.MsgPracticeMatch, protocol.ErrCodeUnknown, "练习房间创建失败"))
				return
			}
			m.AddToQueue(player)
		}
		if m.withClients != nil {
			m.withClients([]types.ClientInterface{player}, recoverSeat)
		} else {
			recoverSeat()
		}
	}
}

func (m *Matcher) createMatchRoomLocked(players []types.ClientInterface, tier, casualPlayer string) bool {
	room, err := m.roomManager.CreateMatchedRoom(players)
	if err != nil {
		log.Printf("匹配创建房间失败: %v", err)
		return false
	}

	// 创建游戏会话并开始
	gs := session.NewGameSession(room, m.store, m.gameConfig)
	gs.PracticeTier = tier
	gs.CasualPlayer = casualPlayer

	// 将 session 注入机器人（BotClient 通过 SessionInterface 回调出牌）
	for _, client := range players {
		if bot, ok := client.(*bot.BotClient); ok {
			bot.SetSession(gs)
		}
	}

	// 注册游戏会话
	if m.registerSession != nil {
		m.registerSession(room.Code, gs)
	}

	gs.Start()
	return true
}

func (m *Matcher) DefaultTier() string {
	if m == nil || !m.botCfg.Enabled || !m.botCfg.DouZeroEnabled {
		return ""
	}
	return m.botCfg.DefaultTier
}

// PracticeMatch 人机练习：立即为玩家创建含 2 个机器人的房间
func (m *Matcher) PracticeMatch(client types.ClientInterface, tier string, casual bool) {
	var casualPlayer string
	if casual {
		casualPlayer = client.GetID()
		if m.store == nil || casualPlayer == "" || client.IsBot() || m.DefaultTier() == "" {
			client.SendMessage(codec.NewRequestError(protocol.MsgPracticeMatch, protocol.ErrCodeInvalidMsg, "休闲模式不可用"))
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		var err error
		tier, err = m.store.CasualTier(ctx, casualPlayer)
		if err != nil {
			client.SendMessage(codec.NewRequestError(protocol.MsgPracticeMatch, protocol.ErrCodeUnknown, "读取休闲战绩失败，请稍后重试"))
			return
		}
	}

	m.mu.Lock()
	id := client.GetID()
	if m.stopped || m.practicePending[id] || client.GetRoom() != "" || m.queueIndexLocked(id) >= 0 {
		m.mu.Unlock()
		client.SendMessage(codec.NewRequestError(protocol.MsgPracticeMatch, protocol.ErrCodeInvalidMsg, "已在匹配或对局中"))
		return
	}
	m.practicePending[id] = true
	m.workers.Add(1)
	m.mu.Unlock()

	engine := bot.WithTier(m.botEngine, tier)
	if engine == nil {
		engine = bot.NewHeuristicEngine()
	}
	bot1 := bot.NewBotClient(engine)
	bot2 := bot.NewBotClient(engine)
	go func() {
		defer m.workers.Done()
		defer func() {
			m.mu.Lock()
			delete(m.practicePending, id)
			m.mu.Unlock()
		}()
		m.createMatchRoom([]types.ClientInterface{client, bot1, bot2}, tier, casualPlayer, true)
	}()
}

// GetQueueLength 获取队列长度
func (m *Matcher) GetQueueLength() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.queue)
}

// IsMatching includes practice requests still waiting for their room.
func (m *Matcher) IsMatching(player string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.queueIndexLocked(player) >= 0 || m.practicePending[player]
}
