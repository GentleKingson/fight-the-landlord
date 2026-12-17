//go:build !production

package testutil

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/palemoky/fight-the-landlord/internal/storage"
)

// MockLeaderboard 排行榜 mock
type MockLeaderboard struct {
	mock.Mock
}

func (m *MockLeaderboard) GetPlayerStats(ctx context.Context, playerID string) (*storage.PlayerStats, error) {
	args := m.Called(ctx, playerID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*storage.PlayerStats), args.Error(1)
}

func (m *MockLeaderboard) GetPlayerRank(ctx context.Context, playerID string) (int64, error) {
	args := m.Called(ctx, playerID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockLeaderboard) GetLeaderboard(ctx context.Context, leaderboardType string, offset, limit int) ([]*storage.LeaderboardEntry, error) {
	args := m.Called(ctx, leaderboardType, offset, limit)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*storage.LeaderboardEntry), args.Error(1)
}

// SQLiteFixture inspects and faults the same file used by the running server.
type SQLiteFixture struct {
	Path string
	db   *sql.DB
}

func NewSQLite(t *testing.T) *SQLiteFixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "game.sqlite")
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(1500)")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return &SQLiteFixture{Path: path, db: db}
}

func (f *SQLiteFixture) Exec(t *testing.T, query string, args ...any) {
	t.Helper()
	_, err := f.db.ExecContext(t.Context(), query, args...)
	require.NoError(t, err)
}

func (f *SQLiteFixture) Guests(t *testing.T) string {
	t.Helper()
	var guests string
	require.NoError(t, f.db.QueryRowContext(t.Context(), "SELECT coalesce(group_concat(data),'') FROM guests").Scan(&guests))
	return guests
}

func (f *SQLiteFixture) FailWrites(t *testing.T, fail bool) {
	t.Helper()
	if fail {
		f.Exec(t, "CREATE TRIGGER IF NOT EXISTS reject_game BEFORE INSERT ON games BEGIN SELECT RAISE(ABORT,'writes disabled'); END")
	} else {
		f.Exec(t, "DROP TRIGGER IF EXISTS reject_game")
	}
}
