package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	// Old keys include bot games, clamped role bonuses and lifetime scores on
	// period boards. None can be converted into net all-human settlement scores.
	playerStatsKey    = "player:stats:v2:"
	leaderboardKey    = "leaderboard:v2:score"
	dailyLeaderboard  = "leaderboard:v2:daily:"
	weeklyLeaderboard = "leaderboard:v2:weekly:"
)

// Modern Hong Kong standard time is UTC+8; no container tzdata dependency.
var hongKong = time.FixedZone("Hong Kong", 8*60*60)

func periodKeys(at time.Time) (day, week string) {
	at = at.In(hongKong)
	year, w := at.ISOWeek()
	return dailyLeaderboard + at.Format(time.DateOnly), fmt.Sprintf("%s%d-W%02d", weeklyLeaderboard, year, w)
}

// PlayerStats 玩家统计数据
type PlayerStats struct {
	PlayerID   string `json:"player_id"`
	PlayerName string `json:"player_name"`

	// 总计
	TotalGames int `json:"total_games"` // 总场次
	Wins       int `json:"wins"`        // 胜场
	Losses     int `json:"losses"`      // 败场

	// 地主/农民分开统计
	LandlordGames int `json:"landlord_games"` // 地主场次
	LandlordWins  int `json:"landlord_wins"`  // 地主胜场
	FarmerGames   int `json:"farmer_games"`   // 农民场次
	FarmerWins    int `json:"farmer_wins"`    // 农民胜场

	// 积分
	Score int `json:"score"` // 当前积分

	// 连胜/连败
	CurrentStreak int `json:"current_streak"` // 正数为连胜，负数为连败
	MaxWinStreak  int `json:"max_win_streak"` // 最大连胜

	// 时间
	LastPlayedAt int64 `json:"last_played_at"` // 最后游戏时间
	CreatedAt    int64 `json:"created_at"`     // 首次游戏时间
}

// LeaderboardEntry 排行榜条目
type LeaderboardEntry struct {
	Rank       int     `json:"rank"`
	PlayerID   string  `json:"player_id"`
	PlayerName string  `json:"player_name"`
	Score      int     `json:"score"`
	Wins       int     `json:"wins"`
	WinRate    float64 `json:"win_rate"`
}

// LeaderboardManager 排行榜管理器
type LeaderboardManager struct {
	redis *redis.Client
}

// NewLeaderboardManager 创建排行榜管理器
func NewLeaderboardManager(client *redis.Client) *LeaderboardManager {
	return &LeaderboardManager{redis: client}
}

// IsReady 检查 Redis 客户端是否可用
func (lm *LeaderboardManager) IsReady() bool {
	return lm != nil && lm.redis != nil
}

// GetPlayerStats 获取玩家统计
func (lm *LeaderboardManager) GetPlayerStats(ctx context.Context, playerID string) (*PlayerStats, error) {
	key := playerStatsKey + playerID
	data, err := lm.redis.Get(ctx, key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return nil, err
	}

	var stats PlayerStats
	if err := json.Unmarshal(data, &stats); err != nil {
		return nil, err
	}
	return &stats, nil
}

// NormalizeLeaderboardType 归一化排行榜周期类型，未知或空值回退为 total。
func NormalizeLeaderboardType(leaderboardType string) string {
	switch leaderboardType {
	case "daily", "weekly":
		return leaderboardType
	default:
		return "total"
	}
}

// GetLeaderboard 获取排行榜（支持 total/daily/weekly 周期与分页偏移）
func (lm *LeaderboardManager) GetLeaderboard(ctx context.Context, leaderboardType string, offset, limit int) ([]*LeaderboardEntry, error) {
	leaderboardType = NormalizeLeaderboardType(leaderboardType)
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		return []*LeaderboardEntry{}, nil
	}

	// 确定使用哪个排行榜
	key := leaderboardKey
	switch leaderboardType {
	case "daily":
		key, _ = periodKeys(time.Now())
	case "weekly":
		_, key = periodKeys(time.Now())
	}

	// 获取排行榜（从高到低）
	results, err := lm.redis.ZRevRangeWithScores(ctx, key, int64(offset), int64(offset+limit-1)).Result()
	if err != nil {
		return nil, err
	}

	entries := make([]*LeaderboardEntry, 0, len(results))
	if len(results) == 0 {
		return entries, nil
	}
	// Pipeline GET/HGET so missing keys and wrong Redis types keep their original
	// semantics, while the page costs one detail round trip instead of one per seat.
	commands := make([]*redis.StringCmd, len(results))
	_, err = lm.redis.Pipelined(ctx, func(pipe redis.Pipeliner) error {
		for i, result := range results {
			playerID := result.Member.(string)
			if key == leaderboardKey {
				commands[i] = pipe.Get(ctx, playerStatsKey+playerID)
			} else {
				commands[i] = pipe.HGet(ctx, key+":counts", playerID)
			}
		}
		return nil
	})
	if err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}
	for i, result := range results {
		playerID := result.Member.(string)
		data, err := commands[i].Bytes()
		if key == leaderboardKey && errors.Is(err, redis.Nil) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var counts struct {
			Name        string
			Wins, Games int
		}
		if key == leaderboardKey {
			var stats PlayerStats
			if err := json.Unmarshal(data, &stats); err != nil {
				return nil, err
			}
			counts.Name, counts.Wins, counts.Games = stats.PlayerName, stats.Wins, stats.TotalGames
		} else if err := json.Unmarshal(data, &counts); err != nil {
			return nil, err
		}
		winRate := 0.0
		if counts.Games > 0 {
			winRate = float64(counts.Wins) / float64(counts.Games) * 100
		}

		entries = append(entries, &LeaderboardEntry{
			Rank:       offset + i + 1,
			PlayerID:   playerID,
			PlayerName: counts.Name,
			Score:      int(result.Score),
			Wins:       counts.Wins,
			WinRate:    winRate,
		})
	}

	return entries, nil
}

// GetPlayerRank 获取玩家排名
func (lm *LeaderboardManager) GetPlayerRank(ctx context.Context, playerID string) (int64, error) {
	rank, err := lm.redis.ZRevRank(ctx, leaderboardKey, playerID).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return -1, nil // 未上榜
		}
		return -1, err
	}
	return rank + 1, nil // Redis 排名从 0 开始
}
