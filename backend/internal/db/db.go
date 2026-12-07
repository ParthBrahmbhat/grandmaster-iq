package db

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5/pgxpool"
)

func ConnectAndMigrate(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("pgxpool.New: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db ping: %w", err)
	}

	migrationPaths := []string{
		"../database/migrations/001_init.sql",
		"database/migrations/001_init.sql",
	}
	var sqlBytes []byte
	for _, p := range migrationPaths {
		abs, _ := filepath.Abs(p)
		if b, readErr := os.ReadFile(abs); readErr == nil {
			sqlBytes = b
			break
		}
	}
	if len(sqlBytes) > 0 {
		if _, err := pool.Exec(ctx, string(sqlBytes)); err != nil {
			pool.Close()
			return nil, fmt.Errorf("migration failed: %w", err)
		}
	}

	if err := seedStarterPuzzles(ctx, pool); err != nil {
		return nil, fmt.Errorf("seed puzzles: %w", err)
	}
	return pool, nil
}

// seedStarterPuzzles inserts an initial bank of real Lichess-format puzzles tagged by
// piece_mixture so adaptive training works immediately before bulk CSV import.
func seedStarterPuzzles(ctx context.Context, pool *pgxpool.Pool) error {
	var count int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM puzzles").Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	starters := []struct {
		id      string
		fen     string
		moves   string
		rating  int
		themes  []string
		mixture string
	}{
		{"starter_qb_1", "r1bqkb1r/pppp1ppp/2n2n2/4p2Q/2B1P3/8/PPPP1PPP/RNB1K1NR w KQkq - 4 4", "d8f6 h5f7", 850, []string{"mate", "mateIn1", "short"}, "Queen+Bishop"},
		{"starter_qb_2", "5rk1/pp4pp/2p5/4q3/2B5/1Q6/PP4PP/6K1 b - - 0 1", "e5e3 b3e3", 1250, []string{"pin", "advantage"}, "Queen+Bishop"},
		{"starter_rr_1", "6k1/5ppp/8/8/8/8/5PPP/R3R1K1 w - - 0 1", "a1a8 g8h7 e1e8", 1100, []string{"backRankMate", "endgame"}, "Rook+Rook"},
		{"starter_rr_2", "3r2k1/5ppp/8/8/8/1R6/5PPP/R5K1 w - - 0 1", "b3b8 d8b8 a1a8", 1320, []string{"backRankMate", "sacrifice", "rookEndgame"}, "Rook+Rook"},
		{"starter_pk_1", "8/8/4k3/8/4PK2/8/8/8 w - - 0 1", "f4g5 e6e5 g5g6 e5e4", 1050, []string{"endgame", "pawnEndgame", "opposition"}, "Pawn+King"},
		{"starter_pk_2", "8/5p2/5k2/8/5PK1/8/8/8 w - - 0 1", "g4h5 f6f5 h5h6 f5f4", 1180, []string{"endgame", "pawnEndgame"}, "Pawn+King"},
		{"starter_qn_1", "r1b1k2r/ppppqppp/2n2n2/4p1N1/2B1P3/8/PPPP1PPP/RNBQK2R w KQkq - 4 5", "c4f7 e8d8 f7b3", 1350, []string{"fork", "opening"}, "Queen+Knight"},
		{"starter_rn_1", "6k1/5ppp/4p3/8/3N4/8/5PPP/4R1K1 w - - 0 1", "d4e6 f7e6 e1e6", 1280, []string{"tactic", "endgame"}, "Rook+Knight"},
		{"starter_bn_1", "r2q1rk1/ppp2ppp/2n1bn2/3pp3/4P3/2NP1N2/PPP1BPPP/R1BQ1RK1 w - - 0 8", "e4d5 f6d5 c3d5", 1400, []string{"middlegame", "exchange"}, "Bishop+Knight"},
		{"starter_pqb_1", "r2qkb1r/ppp2ppp/2n1pn2/3p2B1/3P2b1/2N1PN2/PPP2PPP/R2QKB1R w KQkq - 2 6", "h2h3 g4f3 d1f3", 1300, []string{"pin", "middlegame"}, "Queen+Bishop+Pawn"},
	}

	for _, p := range starters {
		_, err := pool.Exec(ctx,
			`INSERT INTO puzzles (lichess_puzzle_id, fen, moves_uci, rating, themes, piece_mixture)
			 VALUES ($1, $2, $3, $4, $5, $6)
			 ON CONFLICT (lichess_puzzle_id) DO NOTHING`,
			p.id, p.fen, p.moves, p.rating, p.themes, p.mixture,
		)
		if err != nil {
			return err
		}
	}
	return nil
}
