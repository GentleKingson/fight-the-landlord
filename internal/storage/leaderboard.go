package storage

import (
	"fmt"
	"time"
)

const (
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

// NormalizeLeaderboardType 归一化排行榜周期类型，未知或空值回退为 total。
func NormalizeLeaderboardType(leaderboardType string) string {
	switch leaderboardType {
	case "daily", "weekly":
		return leaderboardType
	default:
		return "total"
	}
}

func boardKey(leaderboardType string) string {
	key := leaderboardKey
	switch leaderboardType {
	case "daily":
		key, _ = periodKeys(time.Now())
	case "weekly":
		_, key = periodKeys(time.Now())
	}

	return key
}
