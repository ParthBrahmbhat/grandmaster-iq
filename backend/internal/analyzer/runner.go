package analyzer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"chess-analyzer-api/internal/config"
	"chess-analyzer-api/internal/pgn"

	"github.com/jackc/pgx/v5/pgxpool"
)

type EngineLine struct {
	MultiPV int      `json:"multipv"`
	Depth   int      `json:"depth"`
	CP      int      `json:"cp"`
	IsMate  bool     `json:"is_mate"`
	MateIn  int      `json:"mate_in"`
	PVUCI   []string `json:"pv_uci"`
	PVSAN   []string `json:"pv_san"`
}

type MoveResult struct {
	Ply                  int          `json:"ply"`
	SideToMove           string       `json:"side_to_move"`
	SAN                  string       `json:"san"`
	UCI                  string       `json:"uci"`
	FENBefore            string       `json:"fen_before"`
	FENAfter             string       `json:"fen_after"`
	EvalCPBefore         int          `json:"eval_cp_before"`
	EvalCPAfter          int          `json:"eval_cp_after"`
	MateBefore           *int         `json:"mate_before"`
	MateAfter            *int         `json:"mate_after"`
	WinPctBefore         float64      `json:"win_pct_before"`
	WinPctAfter          float64      `json:"win_pct_after"`
	WinLoss              float64      `json:"win_loss"`
	Classification       string       `json:"classification"`
	BestMoveUCI          string       `json:"best_move_uci"`
	BestMoveSAN          string       `json:"best_move_san"`
	MissedMate           bool         `json:"missed_mate"`
	WeaknessPieceMixture string       `json:"weakness_piece_mixture"`
	TopLines             []EngineLine `json:"top_lines"`
}

type AnalysisOutput struct {
	WhiteAccuracy  float64 `json:"white_accuracy"`
	BlackAccuracy  float64 `json:"black_accuracy"`
	WhiteRatingEst int     `json:"white_rating_est"`
	BlackRatingEst int     `json:"black_rating_est"`
	Summary        struct {
		White map[string]int `json:"white"`
		Black map[string]int `json:"black"`
	} `json:"summary"`
	Moves []MoveResult `json:"moves"`
}

type CustomWeights struct {
	Enabled         bool `json:"enabled"`
	PawnBonus       int  `json:"pawn_bonus"`
	KnightBonus     int  `json:"knight_bonus"`
	BishopBonus     int  `json:"bishop_bonus"`
	RookBonus       int  `json:"rook_bonus"`
	QueenBonus      int  `json:"queen_bonus"`
	BishopPairBonus int  `json:"bishop_pair_bonus"`
}

func RunGameAnalysis(ctx context.Context, pool *pgxpool.Pool, cfg config.Config, gameID, userID string, depth int, weights CustomWeights) error {
	var rawPGN, userColor string
	err := pool.QueryRow(ctx, `SELECT pgn, user_color FROM games WHERE id = $1 AND user_id = $2`, gameID, userID).Scan(&rawPGN, &userColor)
	if err != nil {
		return err
	}

	_, _ = pool.Exec(ctx, `UPDATE games SET analysis_status = 'processing', analysis_depth = $2, custom_heuristics = $3, updated_at = NOW() WHERE id = $1`, gameID, depth, weights.Enabled)

	parsed, err := pgn.ParseGame(rawPGN)
	if err != nil {
		_, _ = pool.Exec(ctx, `UPDATE games SET analysis_status = 'failed', error_message = $2, updated_at = NOW() WHERE id = $1`, gameID, err.Error())
		return err
	}

	sfAbs, _ := filepath.Abs(cfg.StockfishPath)
	azAbs, _ := filepath.Abs(cfg.AnalyzerPath)

	args := []string{
		"--stockfish", sfAbs,
		"--fen", parsed.StartFEN,
		"--depth", strconv.Itoa(depth),
		"--multipv", "3",
		"--threads", "1",
	}
	if weights.Enabled {
		args = append(args,
			"--custom-eval", "true",
			"--pawn-bonus", strconv.Itoa(weights.PawnBonus),
			"--knight-bonus", strconv.Itoa(weights.KnightBonus),
			"--bishop-bonus", strconv.Itoa(weights.BishopBonus),
			"--rook-bonus", strconv.Itoa(weights.RookBonus),
			"--queen-bonus", strconv.Itoa(weights.QueenBonus),
			"--bp-bonus", strconv.Itoa(weights.BishopPairBonus),
		)
	}

	cmd := exec.CommandContext(ctx, azAbs, args...)
	cmd.Stdin = strings.NewReader(strings.Join(parsed.UCIMoves, " ") + "\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := fmt.Sprintf("engine failed: %v %s", err, stderr.String())
		_, _ = pool.Exec(ctx, `UPDATE games SET analysis_status = 'failed', error_message = $2, updated_at = NOW() WHERE id = $1`, gameID, msg)
		return fmt.Errorf("%s", msg)
	}

	var out AnalysisOutput
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		_, _ = pool.Exec(ctx, `UPDATE games SET analysis_status = 'failed', error_message = $2, updated_at = NOW() WHERE id = $1`, gameID, err.Error())
		return err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM game_moves WHERE game_id = $1`, gameID); err != nil {
		return err
	}

	mixtureHits := map[string]struct {
		errors, mates, blunders, inaccuracies int
	}{}

	for _, mv := range out.Moves {
		topJSON, _ := json.Marshal(mv.TopLines)
		_, err := tx.Exec(ctx, `
			INSERT INTO game_moves (
				game_id, ply, side_to_move, san, uci, fen_before, fen_after,
				eval_cp_before, eval_cp_after, mate_before, mate_after,
				win_pct_before, win_pct_after, win_loss, classification,
				best_move_uci, best_move_san, top_lines, missed_mate, weakness_piece_mixture
			) VALUES (
				$1, $2, $3, $4, $5, $6, $7,
				$8, $9, $10, $11,
				$12, $13, $14, $15,
				$16, $17, $18, $19, $20
			)`,
			gameID, mv.Ply, mv.SideToMove, mv.SAN, mv.UCI, mv.FENBefore, mv.FENAfter,
			mv.EvalCPBefore, mv.EvalCPAfter, mv.MateBefore, mv.MateAfter,
			mv.WinPctBefore, mv.WinPctAfter, mv.WinLoss, mv.Classification,
			mv.BestMoveUCI, mv.BestMoveSAN, topJSON, mv.MissedMate, mv.WeaknessPieceMixture,
		)
		if err != nil {
			return err
		}

		// Accumulate piece-mixture weaknesses specifically for the user's own moves
		if mv.SideToMove == userColor && mv.WeaknessPieceMixture != "" {
			h := mixtureHits[mv.WeaknessPieceMixture]
			h.errors++
			if mv.MissedMate {
				h.mates++
			}
			if mv.Classification == "Blunder" {
				h.blunders++
			} else if mv.Classification == "Inaccurate" {
				h.inaccuracies++
			}
			mixtureHits[mv.WeaknessPieceMixture] = h
		}
	}

	summaryJSON, _ := json.Marshal(out.Summary)
	_, err = tx.Exec(ctx, `
		UPDATE games
		SET analysis_status = 'completed',
		    white_accuracy = $2,
		    black_accuracy = $3,
		    white_rating_est = $4,
		    black_rating_est = $5,
		    summary_counts = $6,
		    error_message = '',
		    updated_at = NOW()
		WHERE id = $1`,
		gameID, out.WhiteAccuracy, out.BlackAccuracy, out.WhiteRatingEst, out.BlackRatingEst, summaryJSON,
	)
	if err != nil {
		return err
	}

	for mixture, h := range mixtureHits {
		// Weakness score weights missed mates highest, then blunders, then inaccuracies.
		deltaScore := float64(h.mates*4 + h.blunders*3 + h.inaccuracies*1)
		_, err := tx.Exec(ctx, `
			INSERT INTO user_piece_weaknesses (
				user_id, piece_mixture, total_errors, missed_mates, blunders, inaccuracies, weakness_score, updated_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
			ON CONFLICT (user_id, piece_mixture) DO UPDATE SET
				total_errors   = user_piece_weaknesses.total_errors + EXCLUDED.total_errors,
				missed_mates   = user_piece_weaknesses.missed_mates + EXCLUDED.missed_mates,
				blunders       = user_piece_weaknesses.blunders + EXCLUDED.blunders,
				inaccuracies   = user_piece_weaknesses.inaccuracies + EXCLUDED.inaccuracies,
				weakness_score = GREATEST(0, user_piece_weaknesses.weakness_score + EXCLUDED.weakness_score),
				updated_at     = NOW()`,
			userID, mixture, h.errors, h.mates, h.blunders, h.inaccuracies, deltaScore,
		)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}
