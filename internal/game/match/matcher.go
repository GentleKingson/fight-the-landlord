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

	if m.practicePending[client.GetID()] || m.queueIndexLocked(client.GetID()) >= 0 {
		return
	}

	m.queue = append(m.queue, client)
	log.Printf("🔍 玩家 %s 加入匹配队列，当前队列长度: %d", client.GetName(), len(m.queue))

	switch {
	case len(m.queue) >= 3:
		m.cancelBotFillTimer()
		m.tryMatch()
	case m.botCfg.Enabled && m.botEngine != nil && m.botFillTimer == nil:
		m.startBotFillTimer()
	default:
		m.tryMatch()
	}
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
	m.botFillTimer = time.AfterFunc(timeout, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.botFillTimer = nil
		if len(m.queue) == 0 {
			return
		}
		for len(m.queue) < 3 {
			bot := bot.NewBotClient(m.botEngine)
			m.queue = append(m.queue, bot)
			log.Printf("🤖 Bot %s 加入匹配队列", bot.GetName())
		}
		m.tryMatch()
	})
}

func (m *Matcher) cancelBotFillTimer() {
	if m.botFillTimer != nil {
		m.botFillTimer.Stop()
		m.botFillTimer = nil
	}
}

// tryMatch 尝试匹配
func (m *Matcher) tryMatch() {
	if len(m.queue) < 3 {
		return
	}

	// 取出前 3 个玩家
	players := m.queue[:3]
	m.queue = m.queue[3:]

	// 创建房间
	go m.createMatchRoom(players, "", "")
}

// createMatchRoom 创建匹配房间
func (m *Matcher) createMatchRoom(players []types.ClientInterface, tier, casualPlayer string) {
	if m.withClients != nil {
		if !m.withClients(players, func() { m.createMatchRoomLocked(players, tier, casualPlayer) }) {
			for _, p := range players {
				if p.IsBot() {
					p.Close()
				} else {
					p.SendMessage(codec.NewErrorMessageWithText(protocol.ErrCodeUnknown, "匹配玩家已离线，请重新匹配"))
				}
			}
		}
		return
	}
	m.createMatchRoomLocked(players, tier, casualPlayer)
}

func (m *Matcher) createMatchRoomLocked(players []types.ClientInterface, tier, casualPlayer string) {
	// Reserve all seats and send the lobby/start messages in one room transaction.
	room, err := m.roomManager.CreateMatchedRoom(players)
	if err != nil {
		log.Printf("匹配创建房间失败: %v", err)
		m.mu.Lock()
		for _, player := range players {
			if player.IsBot() {
				player.Close()
			} else if player.GetRoom() == "" {
				m.queue = append(m.queue, player)
			}
		}
		m.mu.Unlock()
		return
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
	if m.practicePending[id] || client.GetRoom() != "" || m.queueIndexLocked(id) >= 0 {
		m.mu.Unlock()
		client.SendMessage(codec.NewRequestError(protocol.MsgPracticeMatch, protocol.ErrCodeInvalidMsg, "已在匹配或对局中"))
		return
	}
	m.practicePending[id] = true
	m.mu.Unlock()

	engine := bot.WithTier(m.botEngine, tier)
	if engine == nil {
		engine = bot.NewHeuristicEngine()
	}
	bot1 := bot.NewBotClient(engine)
	bot2 := bot.NewBotClient(engine)
	go func() {
		defer func() {
			m.mu.Lock()
			delete(m.practicePending, id)
			m.mu.Unlock()
		}()
		m.createMatchRoom([]types.ClientInterface{client, bot1, bot2}, tier, casualPlayer)
	}()
}

// GetQueueLength 获取队列长度
func (m *Matcher) GetQueueLength() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.queue)
}
