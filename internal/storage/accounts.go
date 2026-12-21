package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Account struct {
	UID      string `json:"uid"`
	Name     string `json:"name"`
	Avatar   string `json:"avatar"`
	Recovery bool   `json:"recovery"`
	Pending  bool   `json:"pending"`
	Reminded bool   `json:"reminded"`
}

func identityError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidIdentity
	}
	return err
}

func requireChange(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrInvalidIdentity
	}
	return err
}

func (s *SQLiteStore) Account(ctx context.Context, player string) (Account, error) {
	var account Account
	err := s.db.QueryRowContext(ctx, `SELECT uid,name,avatar,recovery IS NOT NULL,reminder=1,reminder=2
 FROM accounts WHERE player_id=?`, player).Scan(&account.UID, &account.Name, &account.Avatar, &account.Recovery, &account.Pending, &account.Reminded)
	return account, identityError(err)
}

func (s *SQLiteStore) Rename(ctx context.Context, player, name string) error {
	return requireChange(s.db.ExecContext(ctx, "UPDATE accounts SET name=? WHERE player_id=?", name, player))
}

func (s *SQLiteStore) Remind(ctx context.Context, player string) error {
	return requireChange(s.db.ExecContext(ctx, "UPDATE accounts SET reminder=2 WHERE player_id=?", player))
}

func (s *SQLiteStore) SetRecovery(ctx context.Context, player, hash string) error {
	if hash == "" {
		return ErrInvalidIdentity
	}
	return requireChange(s.db.ExecContext(ctx, "UPDATE accounts SET recovery=?,reminder=2 WHERE player_id=?", hash, player))
}

func (s *SQLiteStore) RecoveryPlayer(ctx context.Context, hash string) (string, error) {
	var player string
	err := s.db.QueryRowContext(ctx, "SELECT player_id FROM accounts WHERE recovery=?", hash).Scan(&player)
	return player, identityError(err)
}

type Device struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Active int64  `json:"active"`
}

func (s *SQLiteStore) Devices(ctx context.Context, player string) ([]Device, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id,label,active FROM guests WHERE player_id=? AND expires>? ORDER BY active DESC,id", player, time.Now().UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.Label, &d.Active); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) Revoke(ctx context.Context, player, device string, others bool) error {
	if !others {
		return requireChange(s.db.ExecContext(ctx, "DELETE FROM guests WHERE player_id=? AND id=?", player, device))
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM guests WHERE player_id=? AND id<>?
 AND EXISTS(SELECT 1 FROM guests WHERE player_id=? AND id=? AND expires>?)`, player, device, player, device, time.Now().UnixMilli())
	return err
}
