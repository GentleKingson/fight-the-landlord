package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/palemoky/fight-the-landlord/internal/config"
)

// Each receipt also stores the next match's profile. One indexed lookup
// recovers it without maintaining a second, potentially divergent table.
type CasualProfile struct {
	Games, Points, Level int
}

type CasualResult struct {
	PlayerID, Tier string
	Won, Landlord  bool
	Rules          config.CasualConfig
}

func (p CasualProfile) Next(won bool, rules config.CasualConfig) CasualProfile {
	rules = rules.Defaults()
	step := rules.NormalStep
	if p.Games < rules.CalibrationGames {
		step = rules.CalibrationStep
	}
	if !won {
		step = -step
	}
	p.Games++
	p.Points = max(0, min(50, p.Points+step))
	switch {
	case p.Points-p.Level*10 >= rules.Threshold:
		p.Level++
	case p.Level*10-p.Points >= rules.Threshold:
		p.Level--
	}
	return p
}

type profileReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readProfile(ctx context.Context, db profileReader, player string) (CasualProfile, error) {
	var p CasualProfile
	err := db.QueryRowContext(ctx, `SELECT games,points,level FROM casual_results
 WHERE player=? ORDER BY games DESC LIMIT 1`, player).Scan(&p.Games, &p.Points, &p.Level)
	if errors.Is(err, sql.ErrNoRows) {
		return CasualProfile{Points: 10, Level: 1}, nil
	}
	return p, err
}

func (s *SQLiteStore) CasualTier(ctx context.Context, player string) (string, error) {
	p, err := readProfile(ctx, s.db, player)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("L%d", p.Level), nil
}

func saveCasual(ctx context.Context, tx *sql.Tx, r *GameRecord) error {
	c := r.Casual
	if !r.Ended || len(r.Results) != 0 || c.PlayerID == "" || !config.ValidTier(c.Tier) || c.Tier == "L6" || !c.Rules.Valid() {
		return errors.New("invalid casual settlement")
	}
	before, err := readProfile(ctx, tx, c.PlayerID)
	if err != nil {
		return err
	}
	after := before.Next(c.Won, c.Rules)
	_, err = tx.ExecContext(ctx, `INSERT INTO casual_results
 (game,player,games,tier,won,landlord,previous,points,level,ended)
 VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT(game) DO NOTHING`,
		r.ID, c.PlayerID, after.Games, c.Tier, c.Won, c.Landlord, before.Points, after.Points, after.Level, r.SavedAt.UnixMilli())
	return err
}

type CasualStats struct {
	Total         int `json:"total"`
	Recent        int `json:"recent"`
	Wins          int `json:"wins"`
	LandlordGames int `json:"landlord_games"`
	LandlordWins  int `json:"landlord_wins"`
}

func (s *SQLiteStore) CasualStats(ctx context.Context, player string) (CasualStats, error) {
	var stats CasualStats
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(games),0),count(*),coalesce(sum(won),0),
 coalesce(sum(landlord),0),coalesce(sum(won*landlord),0)
 FROM (SELECT games,won,landlord FROM casual_results WHERE player=? ORDER BY games DESC LIMIT 20)`, player).
		Scan(&stats.Total, &stats.Recent, &stats.Wins, &stats.LandlordGames, &stats.LandlordWins)
	return stats, err
}

// AbortCasual fences a late exit against a committed game or a newer turn.
func (s *SQLiteStore) AbortCasual(ctx context.Context, id string, revision int64) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM games WHERE id=? AND revision=? AND pending=0", id, revision)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrStaleGame
	}
	return nil
}
