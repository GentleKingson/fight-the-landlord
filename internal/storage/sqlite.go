package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// WAL allows readers to proceed while a write transaction is pending.
type SQLiteStore struct{ db *sql.DB }

const sqliteSchema = `
CREATE TABLE IF NOT EXISTS guests(id TEXT PRIMARY KEY,data BLOB NOT NULL,expires INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS guest_expiry ON guests(expires);
CREATE TABLE IF NOT EXISTS secrets(name TEXT PRIMARY KEY,value BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS games(id TEXT PRIMARY KEY,revision INTEGER NOT NULL,data BLOB NOT NULL,pending INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS finish_order ON games(pending);
CREATE TABLE IF NOT EXISTS casual_results(
 game TEXT PRIMARY KEY, player TEXT NOT NULL, games INTEGER NOT NULL, tier TEXT NOT NULL,
 won INTEGER NOT NULL, landlord INTEGER NOT NULL, previous INTEGER NOT NULL, points INTEGER NOT NULL,
 level INTEGER NOT NULL CHECK(level BETWEEN 0 AND 5), ended INTEGER NOT NULL, UNIQUE(player,games));
CREATE TABLE IF NOT EXISTS awards(game TEXT,player TEXT,credited INTEGER NOT NULL,PRIMARY KEY(game,player));
CREATE TABLE IF NOT EXISTS standings(
 board TEXT, player TEXT, name TEXT NOT NULL, score INTEGER NOT NULL, games INTEGER NOT NULL,
 wins INTEGER NOT NULL, landlord_games INTEGER NOT NULL, landlord_wins INTEGER NOT NULL,
 streak INTEGER NOT NULL, best INTEGER NOT NULL, created INTEGER NOT NULL, played INTEGER NOT NULL,
 expires INTEGER, PRIMARY KEY(board,player));
CREATE INDEX IF NOT EXISTS ranking ON standings(board,score DESC,player DESC);
CREATE INDEX IF NOT EXISTS board_expiry ON standings(expires) WHERE expires IS NOT NULL;
`

func OpenSQLite(ctx context.Context, path string) (*SQLiteStore, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: "_txlock=immediate&_pragma=busy_timeout(1500)&_pragma=synchronous(FULL)"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	var mode string
	err = db.QueryRowContext(ctx, "PRAGMA journal_mode=WAL").Scan(&mode)
	if err == nil && mode != "wal" {
		err = fmt.Errorf("WAL unavailable: %s", mode)
	}
	if err == nil {
		_, err = db.ExecContext(ctx, sqliteSchema)
	}
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return &SQLiteStore{db: db}, nil
}

func (s *SQLiteStore) Close() error { return s.db.Close() }

func (s *SQLiteStore) CreateIdentity(ctx context.Context, name string, ttl time.Duration) (*GuestIdentity, string, error) {
	ident, token, err := newIdentity(name, ttl)
	if err != nil {
		return nil, "", err
	}
	data, err := json.Marshal(ident)
	if err != nil {
		return nil, "", err
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO guests VALUES(?,?,?)", ident.ID, data, ident.ExpiresAt.UnixMilli())
	if err != nil {
		return nil, "", err
	}
	return ident, token, nil
}

func (s *SQLiteStore) VerifyIdentity(ctx context.Context, id, token string) (*GuestIdentity, error) {
	if !validCredentials(id, token) {
		return nil, ErrInvalidIdentity
	}
	var data []byte
	err := s.db.QueryRowContext(ctx, "SELECT data FROM guests WHERE id=?", id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvalidIdentity
	}
	if err != nil {
		return nil, err
	}
	return verifyIdentity(data, id, token)
}

func (s *SQLiteStore) DeleteIdentity(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM guests WHERE id=?", id)
	return err
}

func (s *SQLiteStore) TrainingPlayerKey(ctx context.Context) ([]byte, error) {
	var key []byte
	const read = "SELECT value FROM secrets WHERE name='training:player-key:v1'"
	err := s.db.QueryRowContext(ctx, read).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		candidate := make([]byte, 32)
		if _, err = rand.Read(candidate); err != nil {
			return nil, err
		}
		if _, err = s.db.ExecContext(ctx, "INSERT INTO secrets VALUES('training:player-key:v1',?) ON CONFLICT DO NOTHING", candidate); err != nil {
			return nil, err
		}
		err = s.db.QueryRowContext(ctx, read).Scan(&key)
	}
	if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, errors.New("invalid training player key length")
	}
	return key, nil
}

// pending is 0 for active/unranked games, a finish sequence for queued results,
// and -1 after credit. A later reconnect snapshot must preserve that state.
func (s *SQLiteStore) SaveGame(ctx context.Context, r *GameRecord) error {
	data, ranked, err := encodeGame(r)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var revision int64
	var old []byte
	err = tx.QueryRowContext(ctx, "SELECT revision,data FROM games WHERE id=?", r.ID).Scan(&revision, &old)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if revision == r.Revision && bytes.Equal(old, data) {
		return nil
	}
	if revision != r.Revision-1 {
		return ErrStaleGame
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO games VALUES(?,?,?,0) ON CONFLICT(id) DO UPDATE SET
 revision=excluded.revision,data=excluded.data`, r.ID, r.Revision, data)
	if err != nil {
		return err
	}
	if r.Casual != nil {
		if err := saveCasual(ctx, tx, r); err != nil {
			return err
		}
	}
	if ranked {
		_, err = tx.ExecContext(ctx, `UPDATE games SET pending=(SELECT max(pending)+1 FROM games) WHERE id=? AND pending=0`, r.ID)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLiteStore) LoadGame(ctx context.Context, id string) (*GameRecord, error) {
	var data []byte
	err := s.db.QueryRowContext(ctx, "SELECT data FROM games WHERE id=?", id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeGame(id, data)
}

func (s *SQLiteStore) LoadGames(ctx context.Context) ([]*GameRecord, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id,data FROM games")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []*GameRecord
	for rows.Next() {
		var id string
		var data []byte
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		r, err := decodeGame(id, data)
		if err != nil {
			return nil, err
		}
		records = append(records, r)
	}
	return records, rows.Err()
}

func (s *SQLiteStore) DeleteExpiredGame(ctx context.Context, r *GameRecord) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM games WHERE id=? AND revision=? AND pending<=0", r.ID, r.Revision)
	return err
}

func (s *SQLiteStore) DrainSettlements(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, "SELECT id FROM games WHERE pending>0 ORDER BY pending")
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// Indexed expiry replaces expired rows. Keep permanent awards after game cleanup.
	if _, err := s.db.ExecContext(ctx, "DELETE FROM guests WHERE expires<=?", time.Now().UnixMilli()); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM standings WHERE expires<=?", time.Now().Unix()); err != nil {
		return err
	}
	return s.drainSettlements(ctx, ids)
}

func (s *SQLiteStore) PointsStatus(ctx context.Context, game, player string) (string, error) {
	var credited bool
	var pending int64
	var data []byte
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(a.credited,0),coalesce(g.pending,0),g.data
 FROM (SELECT ? AS id) x LEFT JOIN games g USING(id) LEFT JOIN awards a ON a.game=x.id AND a.player=?`, game, player).Scan(&credited, &pending, &data)
	if err != nil {
		return "", err
	}
	if credited {
		return "credited", nil
	}
	if pending > 0 {
		return pendingStatus(data, game, player)
	}
	return "", nil
}
