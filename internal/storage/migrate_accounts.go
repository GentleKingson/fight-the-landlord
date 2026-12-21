package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Version 1 keeps guests.id as the device key so existing cookies still
// address their original row. Account ownership is derived from data.id.
func initializeSchema(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	switch version {
	case 1:
		// Do not recreate a missing credentials table on a migrated database.
		var ok int
		return tx.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT uid,player_id FROM accounts JOIN guests USING(player_id) LIMIT 0)`).Scan(&ok)
	case 0:
	default:
		return fmt.Errorf("unsupported database schema version %d", version)
	}
	if _, err = tx.ExecContext(ctx, sqliteSchema+`
 CREATE TABLE accounts(
 uid INTEGER PRIMARY KEY AUTOINCREMENT, player_id TEXT NOT NULL UNIQUE,
 name TEXT NOT NULL, avatar TEXT NOT NULL DEFAULT 'default', created_at INTEGER NOT NULL,
 recovery TEXT UNIQUE, reminder INTEGER NOT NULL DEFAULT 0 CHECK(reminder IN (0,1,2)));
 `); err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	if err := importAccounts(ctx, tx, now); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM guests WHERE expires<=?", now); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `
 ALTER TABLE guests ADD COLUMN player_id TEXT GENERATED ALWAYS AS (json_extract(CAST(data AS TEXT),'$.id')) VIRTUAL NOT NULL;
 ALTER TABLE guests ADD COLUMN label TEXT NOT NULL DEFAULT '';
 ALTER TABLE guests ADD COLUMN active INTEGER NOT NULL DEFAULT 0;
 ALTER TABLE guests ADD COLUMN created_at INTEGER NOT NULL DEFAULT 0;
 CREATE INDEX device_expiry ON guests(player_id,expires);
 PRAGMA user_version=1;
 `); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE guests SET created_at=?, data=json_set(json_remove(CAST(data AS TEXT),'$.name'),
 '$.legacy_expiry',json_extract(CAST(data AS TEXT),'$.expires_at'))`, now); err != nil {
		return err
	}
	return tx.Commit()
}

func importAccounts(ctx context.Context, tx *sql.Tx, now int64) error {
	rows, err := tx.QueryContext(ctx, "SELECT id,data,expires FROM guests ORDER BY rowid")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var data []byte
		var expiry int64
		if err := rows.Scan(&id, &data, &expiry); err != nil {
			return err
		}
		name, err := legacyName(id, data, expiry)
		if err != nil {
			return fmt.Errorf("migrating guest %q: %w", id, err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO accounts(player_id,name,created_at) VALUES(?,?,?)", id, name, now); err != nil {
			return fmt.Errorf("migrating guest %q: %w", id, err)
		}
	}
	return rows.Err()
}

func legacyName(id string, data []byte, expiry int64) (string, error) {
	var guest GuestIdentity
	if err := json.Unmarshal(data, &guest); err != nil {
		return "", err
	}
	hash, err := hex.DecodeString(guest.TokenHash)
	if err != nil || len(hash) != sha256.Size || !utf8.Valid(data) ||
		uuid.Validate(id) != nil || guest.ID != id || guest.Name == "" ||
		guest.ExpiresAt.IsZero() || guest.ExpiresAt.UnixMilli() != expiry {
		return "", errors.New("invalid guest identity")
	}
	return guest.Name, nil
}
