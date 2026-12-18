package session

import (
	"context"
	"crypto/rand"
	"sync"
	"time"

	"github.com/palemoky/fight-the-landlord/internal/config"
	"github.com/palemoky/fight-the-landlord/internal/game/card"
	"github.com/palemoky/fight-the-landlord/internal/game/room"
	"github.com/palemoky/fight-the-landlord/internal/game/rule"
	"github.com/palemoky/fight-the-landlord/internal/protocol"
	"github.com/palemoky/fight-the-landlord/internal/storage"
)

// GameState 游戏状态
type GameState int

const (
	GameStateInit GameState = iota
	GameStateBidding
	GameStatePlaying
	GameStateEnded
	GameStateDealing
)

// GamePlayer 游戏中的玩家
type GamePlayer struct {
	ID         string
	Name       string
	Seat       int
	Hand       []card.Card
	IsLandlord bool
	IsOffline  bool // 是否离线
}

type gameStore interface {
	SaveGame(context.Context, *storage.GameRecord) error
	LoadGame(context.Context, string) (*storage.GameRecord, error)
	TrainingPlayerKey(context.Context) ([]byte, error)
	DrainSettlements(context.Context) error
}

// GameSession 游戏会话
type GameSession struct {
	presence        []presenceChange
	store           gameStore
	gameID          string
	revision        int64
	pending         *storage.GameRecord
	committed       *storage.GameRecord
	inTransition    bool
	effects         []func()
	retryTimer      *time.Timer
	stopped         bool
	timerMode       string
	offlineDeadline time.Time
	offlineUsed     time.Duration
	allOfflineAt    time.Time
	endedAt         time.Time
	playToken       string
	bidHistory      []protocol.BidResultPayload
	room            *room.Room
	gameConfig      config.GameConfig
	PracticeTier    string
	CasualPlayer    string
	autoTurns       int
	publicPlays     []protocol.PublicPlay     // Only accepted, public play/pass actions; no training/private data.
	lastResult      *protocol.GameOverPayload // Immutable settlement for replay, recording and ranking.
	state           GameState
	players         []*GamePlayer // 按座位顺序

	deck        card.Deck
	bottomCards []card.Card

	// 叫抢地主相关
	currentBidder     int     // 当前叫/抢地主的玩家索引
	landlordCaller    int     // 第一个叫地主的玩家索引，-1 表示尚无人叫
	landlordCandidate int     // 当前暂定地主索引，-1 表示尚无
	bidPasses         int     // 本轮叫地主阶段的“不叫”次数
	declinedCall      [3]bool // 按座位记录“不叫”；本轮不可再抢
	grabDecided       [3]bool // 按座位记录是否已使用唯一一次抢/不抢机会
	bidMultiplier     int     // 叫抢阶段产生的底倍
	redealCount       int     // 已发生的流局次数，仅用于日志与采集，不强制指定地主

	// 倍数相关（出牌阶段累计）
	bombCount     int // 已打出的炸弹+王炸数量，每个翻一倍
	landlordPlays int // 地主实际出牌次数（用于反春天判断）
	farmerPlays   int // 农民实际出牌次数（用于春天判断）

	// 出牌相关
	currentPlayer     int             // 当前出牌玩家索引
	lastPlayedHand    rule.ParsedHand // 上家出牌
	lastPlayerIdx     int             // 上家索引
	consecutivePasses int             // 连续 PASS 次数

	// 发牌计时由会话锁保护；不受玩家掉线或音频播放影响。
	dealID          string
	dealStartAt     time.Time
	dealEndAt       time.Time
	dealTimer       *time.Timer
	bidToken        string
	submittingToken string
	actionReceipts  map[string]string

	// 超时控制
	turnTimer        *time.Timer
	offlineWaitTimer *time.Timer   // 离线等待计时器
	remainingTime    time.Duration // 暂停时剩余的时间
	timerStartTime   time.Time     // 计时器开始时间
	timerMu          sync.Mutex

	recording       *gameRecording
	decisionStarted time.Time
	turnID          uint64
	botTurnCancel   context.CancelFunc // protected by mu; never wait for bot work under this lock
	mu              sync.RWMutex
}

// NewGameSession 创建游戏会话
func NewGameSession(r *room.Room, store *storage.SQLiteStore, gameCfg config.GameConfig) *GameSession {
	ordered := r.GetOrderedClients()
	players := make([]*GamePlayer, len(ordered))
	for i, pc := range ordered {
		players[i] = &GamePlayer{
			ID:   pc.ID,
			Name: pc.Client.GetName(),
			Seat: i,
		}
	}

	r.SetRetentionPolicy(gameCfg.OfflineRoomRetentionDuration(), gameCfg.ResultRetentionDuration())
	gs := &GameSession{
		gameID:            rand.Text(),
		room:              r,
		gameConfig:        gameCfg,
		state:             GameStateInit,
		players:           players,
		landlordCaller:    -1,
		landlordCandidate: -1,
		bidMultiplier:     1,
	}
	if store != nil {
		gs.store = store
	}
	return gs
}
