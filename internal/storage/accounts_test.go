package storage

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAccountMigrationAtomicAndPermanent(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer db.Close()
	_, err = db.ExecContext(ctx, sqliteSchema)
	require.NoError(t, err)
	addLegacy := func(ttl time.Duration) (string, string) {
		ident, token, err := newIdentity("旧 名🎲", ttl)
		require.NoError(t, err)
		data, err := json.Marshal(ident)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, "INSERT INTO guests VALUES(?,?,?)", ident.ID, data, ident.ExpiresAt.UnixMilli())
		require.NoError(t, err)
		return ident.ID, token
	}
	id, token := addLegacy(time.Hour)
	expired, expiredToken := addLegacy(-time.Hour)
	_, err = db.ExecContext(ctx, "INSERT INTO guests VALUES('damaged','{',0)")
	require.NoError(t, err)
	_, err = OpenSQLite(ctx, path)
	require.ErrorContains(t, err, "damaged")
	legacy := &SQLiteStore{db: db}
	require.Zero(t, column[int](t, legacy, "PRAGMA user_version"))
	require.Zero(t, column[int](t, legacy, "SELECT count(*) FROM sqlite_schema WHERE name='accounts'"))
	execSQL(t, legacy, "DELETE FROM guests WHERE id='damaged'")
	s, err := OpenSQLite(ctx, path)
	require.NoError(t, err)
	identity, err := s.VerifyIdentity(ctx, id, token)
	require.NoError(t, err)
	require.Equal(t, id, identity.DeviceID)
	require.Equal(t, identity.ExpiresAt, identity.LegacyExpiry)
	expiry, err := s.Touch(ctx, id, "旧设备", 48*time.Hour)
	require.NoError(t, err)
	renewed, err := s.VerifyIdentity(ctx, id, token)
	require.NoError(t, err)
	require.True(t, renewed.ExpiresAt.Equal(expiry))
	require.Equal(t, identity.ExpiresAt, renewed.LegacyExpiry)
	require.Equal(t, "旧 名🎲", identity.Name)
	account, err := s.Account(ctx, id)
	require.NoError(t, err)
	require.NotEmpty(t, account.UID)
	_, err = s.VerifyIdentity(ctx, expired, expiredToken)
	require.ErrorIs(t, err, ErrInvalidIdentity)
	require.NoError(t, s.DeleteIdentity(ctx, id))
	require.NoError(t, s.Close())
	reopened, err := OpenSQLite(ctx, path)
	require.NoError(t, err)
	defer reopened.Close()
	after, err := reopened.Account(ctx, id)
	require.NoError(t, err)
	require.Equal(t, account, after)
	_, err = reopened.VerifyIdentity(ctx, id, token)
	require.ErrorIs(t, err, ErrInvalidIdentity)
	require.Zero(t, column[int](t, reopened, "SELECT count(*) FROM guests"))
}

func TestConcurrentDeviceSwitchAndRecovery(t *testing.T) {
	ctx := t.Context()
	s := newTestStore(t)
	a, token, err := s.CreateIdentity(ctx, "同名", time.Hour)
	require.NoError(t, err)
	b, oldToken, err := s.CreateIdentity(ctx, "同名", time.Hour)
	require.NoError(t, err)
	login := func(old, hash, next string) (*GuestIdentity, string, error) {
		return s.Switch(ctx, a.ID, a.DeviceID, old, hash, next, "浏览器", time.Hour, false)
	}
	for range 3 {
		_, _, err := login("", "", "")
		require.NoError(t, err)
	}
	raceLogin := func(hash string, want error) {
		start := make(chan struct{})
		results := make(chan error, 2)
		for _, digest := range []string{"first", "second"} {
			go func() {
				<-start
				_, _, err := login("", hash, digest)
				results <- err
			}()
		}
		close(start)
		first, second := <-results, <-results
		if first != nil {
			first, second = second, first
		}
		require.NoError(t, first)
		require.ErrorIs(t, second, want)
	}
	raceLogin("", ErrDeviceLimit)
	devices, err := s.Devices(ctx, a.ID)
	require.NoError(t, err)
	require.Len(t, devices, 5)
	_, _, err = login(b.DeviceID, "", "")
	require.ErrorIs(t, err, ErrDeviceLimit)
	_, err = s.VerifyIdentity(ctx, b.DeviceID, oldToken)
	require.NoError(t, err)
	require.NoError(t, s.SetRecovery(ctx, a.ID, "original"))
	execSQL(t, s, "CREATE TRIGGER deny_login BEFORE INSERT ON guests BEGIN SELECT RAISE(ABORT,'failed write'); END")
	_, _, err = login(b.DeviceID, "original", "new")
	require.ErrorContains(t, err, "failed write")
	_, err = s.VerifyIdentity(ctx, b.DeviceID, oldToken)
	require.NoError(t, err)
	_, err = s.VerifyIdentity(ctx, a.DeviceID, token)
	require.NoError(t, err)
	player, err := s.RecoveryPlayer(ctx, "original")
	require.NoError(t, err)
	require.Equal(t, a.ID, player)
	execSQL(t, s, "DROP TRIGGER deny_login")
	raceLogin("original", ErrInvalidIdentity)
	_, err = s.RecoveryPlayer(ctx, "original")
	require.ErrorIs(t, err, ErrInvalidIdentity)
	_, err = s.VerifyIdentity(ctx, a.DeviceID, token)
	require.ErrorIs(t, err, ErrInvalidIdentity)
	_, _, err = login(b.DeviceID, "", "")
	require.ErrorIs(t, err, ErrInvalidIdentity, "revoked device cannot approve a claim")
	devices, err = s.Devices(ctx, a.ID)
	require.NoError(t, err)
	require.Len(t, devices, 1)
}

func TestAccountSwitchAndCurrentNames(t *testing.T) {
	ctx := t.Context()
	s := newTestStore(t)
	a, _, err := s.CreateIdentity(ctx, "A", time.Hour)
	require.NoError(t, err)
	b, old, err := s.CreateIdentity(ctx, "B", time.Hour)
	require.NoError(t, err)
	linked, token, err := s.Switch(ctx, a.ID, a.DeviceID, b.DeviceID, "", "", "浏览器", time.Hour, true)
	require.NoError(t, err)
	_, err = s.VerifyIdentity(ctx, b.DeviceID, old)
	require.ErrorIs(t, err, ErrInvalidIdentity)
	_, err = s.Account(ctx, b.ID)
	require.NoError(t, err)
	expiry, err := s.Touch(ctx, linked.DeviceID, "临时", 24*time.Hour)
	require.NoError(t, err)
	require.Equal(t, linked.ExpiresAt.UnixMilli(), expiry.UnixMilli())
	extended, err := s.Touch(ctx, a.DeviceID, "常用", 48*time.Hour)
	require.NoError(t, err)
	require.True(t, extended.After(a.ExpiresAt))
	require.NoError(t, s.Rename(ctx, a.ID, "新 名字🎲"))
	identity, err := s.VerifyIdentity(ctx, linked.DeviceID, token)
	require.NoError(t, err)
	require.Equal(t, a.ID, identity.ID)
	require.Zero(t, identity.LegacyExpiry)
	require.Equal(t, "新 名字🎲", identity.Name)
	require.NoError(t, s.RecordGameResultOnce(ctx, testResult("late", a.ID, true, 10)))
	stats, err := s.GetPlayerStats(ctx, a.ID)
	require.NoError(t, err)
	require.Equal(t, identity.Name, stats.PlayerName)
	board, err := s.GetLeaderboard(ctx, "all", 0, 5)
	require.NoError(t, err)
	require.Len(t, board, 1)
	require.Equal(t, identity.Name, board[0].PlayerName)
	require.NoError(t, s.Revoke(ctx, a.ID, a.DeviceID, true))
	_, err = s.VerifyIdentity(ctx, linked.DeviceID, token)
	require.ErrorIs(t, err, ErrInvalidIdentity)
}

func TestReminderOnPracticeAndRankedSettlement(t *testing.T) {
	ctx := t.Context()
	s := newTestStore(t)
	execSQL(t, s, `INSERT INTO accounts(player_id,name,created_at) VALUES('a','a',0),('b','b',0),('c','c',0)`)
	require.NoError(t, s.SetRecovery(ctx, "b", "hash"))
	require.NoError(t, s.SaveGame(ctx, terminalRecord(t, "practice", time.Now(), false, true, false)))
	pending := func(id string) bool {
		acc, err := s.Account(ctx, id)
		require.NoError(t, err)
		return acc.Pending
	}
	require.True(t, pending("a"))
	require.False(t, pending("b"))
	require.False(t, pending("c"))
	require.NoError(t, s.Remind(ctx, "a"))
	require.NoError(t, s.SaveGame(ctx, terminalRecord(t, "ranked", time.Now(), false, false, true)))
	require.False(t, pending("a"))
	require.False(t, pending("b"))
	require.True(t, pending("c"))
}

func TestBusyMigrationDoesNotReplaceLegacyCredentials(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "busy.sqlite")
	db, err := sql.Open("sqlite", "file:"+path+"?_txlock=immediate")
	require.NoError(t, err)
	defer db.Close()
	_, err = db.ExecContext(ctx, sqliteSchema)
	require.NoError(t, err)
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	require.ErrorContains(t, initializeSchema(ctx, db), "SQLITE_BUSY")
	require.NoError(t, tx.Rollback())
	require.Zero(t, column[int](t, &SQLiteStore{db: db}, "PRAGMA user_version"))
	require.NoError(t, initializeSchema(ctx, db))
}
