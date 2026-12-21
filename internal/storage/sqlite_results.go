package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

func (s *SQLiteStore) RecordGameResultOnce(ctx context.Context, r GameResult) error {
	if err := r.validate(r.GameID); err != nil {
		return err
	}
	return s.writeResults(ctx, "", []GameResult{r})
}

// A single transaction applies all seats, all three boards and their receipts.
func (s *SQLiteStore) writeResults(ctx context.Context, game string, results []GameResult) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if game != "" {
		res, err := tx.ExecContext(ctx, "UPDATE games SET pending=-1 WHERE id=? AND pending>0", game)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
	}
	for _, r := range results {
		res, err := tx.ExecContext(ctx, `INSERT INTO awards VALUES(?,?,?) ON CONFLICT DO NOTHING`, r.GameID, r.PlayerID, game != "")
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			if game != "" {
				if _, err := tx.ExecContext(ctx, "UPDATE awards SET credited=1 WHERE game=? AND player=?", game, r.PlayerID); err != nil {
					return err
				}
			}
			continue
		}
		day, week := periodKeys(r.EndedAt)
		now := time.Now()
		for _, b := range []struct {
			key    string
			expiry any
		}{
			{leaderboardKey, nil}, {day, now.Add(48 * time.Hour).Unix()}, {week, now.Add(8 * 24 * time.Hour).Unix()},
		} {
			_, err = tx.ExecContext(ctx, `INSERT INTO standings
   (board,player,name,score,games,wins,landlord_games,landlord_wins,streak,best,created,played,expires)
   VALUES (?,?,?,?,1,?,?,?,CASE WHEN ? THEN 1 ELSE -1 END,?,?,?,?)
   ON CONFLICT(board,player) DO UPDATE SET
   name=excluded.name, score=score+excluded.score, games=games+1, wins=wins+excluded.wins,
   landlord_games=landlord_games+excluded.landlord_games, landlord_wins=landlord_wins+excluded.landlord_wins,
   streak=CASE WHEN excluded.wins THEN max(1,streak+1) ELSE min(-1,streak-1) END,
   best=CASE WHEN excluded.wins THEN max(best,streak+1,1) ELSE best END,
   played=excluded.played, expires=excluded.expires`, b.key, r.PlayerID, r.PlayerName, r.Score, r.IsWinner, r.IsLandlord, r.IsLandlord && r.IsWinner, r.IsWinner, r.IsWinner, r.EndedAt.Unix(), r.EndedAt.Unix(), b.expiry)
			if err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *SQLiteStore) GetPlayerStats(ctx context.Context, id string) (*PlayerStats, error) {
	p := &PlayerStats{PlayerID: id}
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(a.name,s.name),score,games,wins,landlord_games,landlord_wins,streak,best,created,played
 FROM standings s LEFT JOIN accounts a ON a.player_id=s.player WHERE board=? AND player=?`, leaderboardKey, id).Scan(&p.PlayerName, &p.Score, &p.TotalGames, &p.Wins, &p.LandlordGames, &p.LandlordWins, &p.CurrentStreak, &p.MaxWinStreak, &p.CreatedAt, &p.LastPlayedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.Losses = p.TotalGames - p.Wins
	p.FarmerGames = p.TotalGames - p.LandlordGames
	p.FarmerWins = p.Wins - p.LandlordWins
	return p, nil
}

func (s *SQLiteStore) GetLeaderboard(ctx context.Context, kind string, offset, limit int) ([]*LeaderboardEntry, error) {
	offset = max(0, offset)
	out := []*LeaderboardEntry{}
	if limit <= 0 {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT player,coalesce(a.name,s.name),score,wins,games FROM standings s LEFT JOIN accounts a ON a.player_id=s.player
 WHERE board=? ORDER BY score DESC,player DESC LIMIT ? OFFSET ?`, boardKey(kind), limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		e := &LeaderboardEntry{Rank: offset + len(out) + 1}
		var games int
		if err := rows.Scan(&e.PlayerID, &e.PlayerName, &e.Score, &e.Wins, &games); err != nil {
			return nil, err
		}
		e.WinRate = float64(e.Wins) / float64(games) * 100
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetPlayerRank(ctx context.Context, id string) (int64, error) {
	var rank int64
	err := s.db.QueryRowContext(ctx, `SELECT 1+(SELECT count(*) FROM standings b
 WHERE b.board=a.board AND (b.score,b.player)>(a.score,a.player))
 FROM standings a WHERE a.board=? AND a.player=?`, leaderboardKey, id).Scan(&rank)
	if errors.Is(err, sql.ErrNoRows) {
		return -1, nil
	}
	return rank, err
}
