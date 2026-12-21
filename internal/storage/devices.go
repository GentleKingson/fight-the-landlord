package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

var ErrDeviceLimit = errors.New("device limit reached")

func (s *SQLiteStore) CreateIdentity(ctx context.Context, name string, ttl time.Duration) (*GuestIdentity, string, error) {
	ident, token, err := newIdentity(name, ttl)
	if err != nil {
		return nil, "", err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "INSERT INTO accounts(player_id,name,created_at) VALUES(?,?,?)", ident.ID, name, time.Now().UnixMilli()); err != nil {
		return nil, "", err
	}
	ident.LegacyExpiry = ident.ExpiresAt
	if err := insertDevice(ctx, tx, *ident, ""); err != nil {
		return nil, "", err
	}
	if err := tx.Commit(); err != nil {
		return nil, "", err
	}
	return ident, token, nil
}

func insertDevice(ctx context.Context, tx *sql.Tx, ident GuestIdentity, label string) error {
	ident.Name = "" // The account is the sole owner of the display name.
	data, err := json.Marshal(ident)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	_, err = tx.ExecContext(ctx, `INSERT INTO guests(id,data,expires,label,active,created_at) VALUES(?,?,?,?,?,?)`, ident.DeviceID, data, ident.ExpiresAt.UnixMilli(), label, now, now)
	return err
}

func (s *SQLiteStore) VerifyIdentity(ctx context.Context, id, token string) (*GuestIdentity, error) {
	if !validCredentials(id, token) {
		return nil, ErrInvalidIdentity
	}
	var data []byte
	var name string
	err := s.db.QueryRowContext(ctx, `SELECT data,name FROM guests JOIN accounts USING(player_id) WHERE id=? AND expires>?`, id, time.Now().UnixMilli()).Scan(&data, &name)
	if err != nil {
		return nil, identityError(err)
	}
	ident, err := verifyIdentity(data, id, token)
	if err != nil {
		return nil, err
	}
	ident.Name = name
	return ident, nil
}

func (s *SQLiteStore) DeleteIdentity(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM guests WHERE id=?", id)
	return err
}

// Touch throttles activity writes. Temporary sessions keep their hard deadline.
func (s *SQLiteStore) Touch(ctx context.Context, device, label string, ttl time.Duration) (time.Time, error) {
	now := time.Now()
	var expiry, active int64
	var oldLabel string
	var temporary bool
	err := s.db.QueryRowContext(ctx, `SELECT expires,active,label,coalesce(json_extract(CAST(data AS TEXT),'$.temporary'),0)
 FROM guests WHERE id=? AND expires>?`, device, now.UnixMilli()).Scan(&expiry, &active, &oldLabel, &temporary)
	if err != nil {
		return time.Time{}, identityError(err)
	}
	if label == "" {
		label = oldLabel
	}
	expiresAt := time.UnixMilli(expiry)
	renew := !temporary && expiresAt.Sub(now) <= ttl-min(24*time.Hour, ttl/2)
	if !renew && label == oldLabel && now.Sub(time.UnixMilli(active)) < time.Minute {
		return expiresAt, nil
	}
	if renew {
		expiresAt = now.Add(ttl)
	}
	err = requireChange(s.db.ExecContext(ctx, `UPDATE guests SET label=?,active=max(active,?),expires=max(expires,?),
 data=CASE WHEN expires<? THEN json_set(CAST(data AS TEXT),'$.expires_at',?) ELSE data END
 WHERE id=? AND expires>?`, label, now.UnixMilli(), expiresAt.UnixMilli(), expiresAt.UnixMilli(), expiresAt.UTC().Format(time.RFC3339Nano), device, now.UnixMilli()))
	return expiresAt, err
}

// Switch exchanges either an approved device or an unspent recovery digest
// for a new credential. BEGIN IMMEDIATE serializes the final slot check and
// recovery consumption with revocation of the claimant's previous credential.
func (s *SQLiteStore) Switch(ctx context.Context, player, sourceDevice, oldDevice, oldRecoveryHash, newRecoveryHash, label string, ttl time.Duration, temporary bool) (*GuestIdentity, string, error) {
	ident, token, err := newIdentity("", ttl)
	if err != nil {
		return nil, "", err
	}
	ident.ID, ident.Temporary = player, temporary
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().UnixMilli()
	if err := tx.QueryRowContext(ctx, "SELECT name FROM accounts WHERE player_id=?", player).Scan(&ident.Name); err != nil {
		return nil, "", identityError(err)
	}
	if oldDevice != "" {
		if err := requireChange(tx.ExecContext(ctx, "DELETE FROM guests WHERE id=? AND expires>?", oldDevice, now)); err != nil {
			return nil, "", err
		}
	}
	if oldRecoveryHash != "" {
		if newRecoveryHash == "" || oldRecoveryHash == newRecoveryHash {
			return nil, "", ErrInvalidIdentity
		}
		if err := requireChange(tx.ExecContext(ctx, `UPDATE accounts SET recovery=?,reminder=2 WHERE player_id=? AND recovery=?`, newRecoveryHash, player, oldRecoveryHash)); err != nil {
			return nil, "", err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM guests WHERE player_id=?", player); err != nil {
			return nil, "", err
		}
	} else {
		if _, err := tx.ExecContext(ctx, "DELETE FROM guests WHERE player_id=? AND expires<=?", player, now); err != nil {
			return nil, "", err
		}
		var count int
		var approved bool
		if err := tx.QueryRowContext(ctx, "SELECT count(*),count(*) FILTER(WHERE id=?) FROM guests WHERE player_id=?", sourceDevice, player).Scan(&count, &approved); err != nil {
			return nil, "", err
		}
		if !approved {
			return nil, "", ErrInvalidIdentity
		}
		if count >= 5 {
			return nil, "", ErrDeviceLimit
		}
	}
	if err := insertDevice(ctx, tx, *ident, label); err != nil {
		return nil, "", err
	}
	if err := tx.Commit(); err != nil {
		return nil, "", err
	}
	return ident, token, nil
}
