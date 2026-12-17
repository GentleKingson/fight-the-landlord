package storage

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestStore(t *testing.T) *SQLiteStore {
	t.Helper()
	store, err := OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "game.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	return store
}

func execSQL(t *testing.T, s *SQLiteStore, query string, args ...any) {
	t.Helper()
	_, err := s.db.ExecContext(t.Context(), query, args...)
	require.NoError(t, err)
}

func column[T any](t *testing.T, s *SQLiteStore, query string, args ...any) T {
	t.Helper()
	var value T
	require.NoError(t, s.db.QueryRowContext(t.Context(), query, args...).Scan(&value))
	return value
}

func TestSQLiteStore_SaveLoadDeleteRoom(t *testing.T) {
	store := newTestStore(t)
	ctx := t.Context()
	record := testGameRecord("game", 1)
	record.RoomCode = "TEST123"
	require.NoError(t, store.SaveGame(ctx, record))
	loaded, err := store.LoadGame(ctx, record.ID)
	require.NoError(t, err)
	require.NotNil(t, loaded)
	assert.Equal(t, record.RoomCode, loaded.RoomCode)
	assert.Equal(t, record.State, loaded.State)
	require.NoError(t, store.DeleteExpiredGame(ctx, record))
	loaded, err = store.LoadGame(ctx, record.ID)
	require.NoError(t, err)
	assert.Nil(t, loaded)
}
