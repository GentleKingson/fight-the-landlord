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

type queueEntry struct {
	types.ClientInterface
	timer   *time.Timer
	next    time.Time
	offered bool
}

func (entry *queueEntry) stopTimer() {
	if entry.timer != nil {
		entry.timer.Stop()
		entry.timer = nil
	}
}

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
	queue           []*queueEntry
	practicePending map[string]bool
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
		practicePending: make(map[string]bool),
	}
}

func (m *Matcher) queueIndexLocked(id string) int {
	return slices.IndexFunc(m.queue, func(c *queueEntry) bool { return c.GetID() == id })
}

// AddToQueue 加入匹配队列
func (m *Matcher) AddToQueue(client types.ClientInterface) {
	m.enqueue(&queueEntry{ClientInterface: client, next: time.Now().Add(time.Minute)})
}

func (m *Matcher) enqueue(entry *queueEntry) {
	m.mu.Lock()
	defer m.mu.Unlock()

	client := entry.ClientInterface
	if m.stopped || client.GetRoom() != "" || m.practicePending[client.GetID()] || m.queueIndexLocked(client.GetID()) >= 0 {
		return
	}

	m.queue = append(m.queue, entry)
	log.Printf("🔍 玩家 %s 加入匹配队列，当前队列长度: %d", client.GetName(), len(m.queue))

	m.tryMatch()
}

// RemoveFromQueue 从匹配队列移除
func (m *Matcher) RemoveFromQueue(client types.ClientInterface) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	i := m.queueIndexLocked(client.GetID())
	if i < 0 || m.queue[i].ClientInterface != client {
		return false
	}
	m.queue[i].stopTimer()
	m.queue = slices.Delete(m.queue, i, i+1)
	log.Printf("🔍 玩家 %s 离开匹配队列", client.GetName())
	return true
}

func (m *Matcher) schedule(entry *queueEntry) {
	var timer *time.Timer
	timer = time.AfterFunc(time.Until(entry.next), func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if entry.timer != timer {
			return // Stop raced with a callback already waiting on m.mu.
		}
		if entry.offered {
			m.fillBots(slices.Index(m.queue, entry))
			return
		}
		entry.offered = true
		now := time.Now()
		entry.next = now.Add(time.Duration(m.botCfg.BotFillTimeout) * time.Second)
		entry.SendMessage(codec.MustNewMessage(protocol.MsgBotFillStatus, protocol.BotFillStatusPayload{
			ServerTime: now.UnixMilli(), Deadline: entry.next.UnixMilli(),
		}))
		m.schedule(entry)
	})
	entry.timer = timer
}

// ChooseBotFill applies only to the caller's current quick match.
func (m *Matcher) ChooseBotFill(client types.ClientInterface, fillNow bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.queueIndexLocked(client.GetID())
	if i < 0 || m.queue[i].ClientInterface != client || !m.queue[i].offered {
		return false
	}
	if fillNow {
		m.fillBots(i)
	} else {
		entry := m.queue[i]
		entry.stopTimer()
		entry.next = time.Time{}
		entry.SendMessage(codec.MustNewMessage(protocol.MsgBotFillStatus, protocol.BotFillStatusPayload{ServerTime: time.Now().UnixMilli()}))
	}
	return true
}

// Other players must get their own full countdown before joining a bot game.
func (m *Matcher) fillBots(i int) {
	entry := m.queue[i]
	entry.stopTimer()
	m.queue = slices.Delete(m.queue, i, i+1)
	m.startBotRoom(entry.ClientInterface, "", "", protocol.MsgQuickMatch)
}

// Stop prevents pending callbacks from refilling the queue during shutdown.
func (m *Matcher) Stop() {
	m.mu.Lock()
	m.stopped = true
	for _, entry := range m.queue {
		entry.stopTimer()
	}
	m.queue = nil
	m.mu.Unlock()
	m.workers.Wait()
}

// tryMatch runs under m.mu. Give each worker its own seats before clearing
// the corresponding references in the queue's backing array.
func (m *Matcher) tryMatch() {
	for len(m.queue) >= 3 {
		entries := slices.Clone(m.queue[:3])
		players := make([]types.ClientInterface, 3)
		for i, entry := range entries {
			entry.stopTimer()
			players[i] = entry.ClientInterface
		}
		m.queue = slices.Delete(m.queue, 0, 3)
		m.workers.Go(func() { m.createMatchRoom(players, "", "", protocol.MsgQuickMatch, entries) })
	}
	for _, entry := range m.queue {
		if m.botCfg.Enabled && m.botEngine != nil && entry.timer == nil && !entry.next.IsZero() {
			m.schedule(entry)
		}
	}
}

func (m *Matcher) createMatchRoom(players []types.ClientInterface, tier, casualPlayer string, request protocol.MessageType, entries []*queueEntry) {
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
	for i, player := range players {
		if player.IsBot() {
			player.Close()
			continue
		}
		recoverSeat := func() {
			if entries != nil {
				m.enqueue(entries[i])
				return
			}
			player.SendMessage(codec.NewRequestError(request, protocol.ErrCodeUnknown, "人机房间创建失败"))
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
	m.startBotRoom(client, tier, casualPlayer, protocol.MsgPracticeMatch)
	m.mu.Unlock()
}

func (m *Matcher) startBotRoom(client types.ClientInterface, tier, casualPlayer string, request protocol.MessageType) {
	id := client.GetID()
	m.practicePending[id] = true
	m.workers.Go(func() {
		defer func() {
			m.mu.Lock()
			delete(m.practicePending, id)
			m.mu.Unlock()
		}()
		engine := bot.WithTier(m.botEngine, tier)
		if engine == nil {
			engine = bot.NewHeuristicEngine()
		}
		players := []types.ClientInterface{client, bot.NewBotClient(engine), bot.NewBotClient(engine)}
		m.createMatchRoom(players, tier, casualPlayer, request, nil)
	})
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
