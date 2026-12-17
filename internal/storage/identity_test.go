package storage

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestIdentityVerificationExpiryAndFailure(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	identity, token, err := store.CreateIdentity(ctx, "持久昵称", time.Hour)
	require.NoError(t, err)
	require.NotContains(t, column[string](t, store, "SELECT data FROM guests WHERE id=?", identity.ID), token)
	found, err := store.VerifyIdentity(ctx, identity.ID, token)
	require.NoError(t, err)
	require.Equal(t, identity.Name, found.Name)
	_, err = store.VerifyIdentity(ctx, identity.ID, strings.Repeat("0", 64))
	require.ErrorIs(t, err, ErrInvalidIdentity)
	execSQL(t, store, "ALTER TABLE guests RENAME TO unavailable")
	_, err = store.VerifyIdentity(ctx, identity.ID, token)
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrInvalidIdentity)
	_, _, err = store.CreateIdentity(ctx, "unknown", time.Hour)
	require.Error(t, err)
	execSQL(t, store, "ALTER TABLE unavailable RENAME TO guests")
	execSQL(t, store, `UPDATE guests SET data=json_set(CAST(data AS TEXT),'$.expires_at','2000-01-01T00:00:00Z')`)
	_, err = store.VerifyIdentity(ctx, identity.ID, token)
	require.ErrorIs(t, err, ErrInvalidIdentity)
}

func TestResultCommitIsIdempotentAcrossSQLiteFailure(t *testing.T) {
	lb := newTestStore(t)
	ctx := context.Background()
	first := testResult("game1", "p1", true, 30)
	execSQL(t, lb, "ALTER TABLE standings RENAME TO unavailable")
	require.Error(t, lb.RecordGameResultOnce(ctx, first))
	execSQL(t, lb, "ALTER TABLE unavailable RENAME TO standings")
	for range 3 {
		require.NoError(t, lb.RecordGameResultOnce(ctx, first))
	}
	stats, err := lb.GetPlayerStats(ctx, "p1")
	require.NoError(t, err)
	require.Equal(t, 1, stats.TotalGames)
	require.Equal(t, 30, stats.Score)
	require.NoError(t, lb.RecordGameResultOnce(ctx, testResult("game2", "p1", false, 8)))
	stats, err = lb.GetPlayerStats(ctx, "p1")
	require.NoError(t, err)
	require.Equal(t, 2, stats.TotalGames)
}
