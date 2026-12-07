package handlers

import (
	"net/http"
)

func (e *Env) GetUserWeaknesses(w http.ResponseWriter, r *http.Request) {
	uid, _ := UserFromContext(r.Context())
	rows, err := e.Pool.Query(r.Context(), `
		SELECT piece_mixture, total_errors, missed_mates, blunders, inaccuracies,
		       puzzles_attempted, puzzles_solved, weakness_score
		FROM user_piece_weaknesses
		WHERE user_id = $1
		ORDER BY weakness_score DESC`, uid)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to load weaknesses")
		return
	}
	defer rows.Close()

	var list []map[string]any
	for rows.Next() {
		var mix string
		var tot, mates, blun, inac, att, sol int
		var score float64
		if err := rows.Scan(&mix, &tot, &mates, &blun, &inac, &att, &sol, &score); err == nil {
			list = append(list, map[string]any{
				"piece_mixture":     mix,
				"total_errors":      tot,
				"missed_mates":      mates,
				"blunders":          blun,
				"inaccuracies":      inac,
				"puzzles_attempted": att,
				"puzzles_solved":    sol,
				"weakness_score":    score,
			})
		}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"weaknesses": list})
}

// GetRecommendedPuzzles automatically serves Lichess puzzles matching the user's
// weakest piece combinations (highest weakness_score).
func (e *Env) GetRecommendedPuzzles(w http.ResponseWriter, r *http.Request) {
	uid, _ := UserFromContext(r.Context())

	rows, err := e.Pool.Query(r.Context(), `
		WITH target_mixtures AS (
			SELECT piece_mixture, weakness_score
			FROM user_piece_weaknesses
			WHERE user_id = $1 AND weakness_score > 0
			ORDER BY weakness_score DESC
			LIMIT 5
		)
		SELECT p.id, p.lichess_puzzle_id, p.fen, p.moves_uci, p.rating, p.themes, p.piece_mixture,
		       COALESCE(tm.weakness_score, 0) AS priority_score
		FROM puzzles p
		LEFT JOIN target_mixtures tm ON tm.piece_mixture = p.piece_mixture
		WHERE p.id NOT IN (
			SELECT puzzle_id FROM user_puzzle_attempts WHERE user_id = $1 AND solved = TRUE
		)
		ORDER BY (tm.piece_mixture IS NOT NULL) DESC, priority_score DESC, RANDOM()
		LIMIT 10`, uid)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to load recommended puzzles")
		return
	}
	defer rows.Close()

	var puzzles []map[string]any
	for rows.Next() {
		var id, lid, fen, moves, mix string
		var rating int
		var themes []string
		var prio float64
		if err := rows.Scan(&id, &lid, &fen, &moves, &rating, &themes, &mix, &prio); err == nil {
			puzzles = append(puzzles, map[string]any{
				"id":                id,
				"lichess_puzzle_id": lid,
				"fen":               fen,
				"moves_uci":         moves,
				"rating":            rating,
				"themes":            themes,
				"piece_mixture":     mix,
				"targeted_weakness": prio > 0,
			})
		}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"puzzles": puzzles})
}

func (e *Env) RecordPuzzleAttempt(w http.ResponseWriter, r *http.Request) {
	uid, _ := UserFromContext(r.Context())
	puzzleID := r.PathValue("id")

	var req struct {
		Solved      bool `json:"solved"`
		TimeSpentMs int  `json:"time_spent_ms"`
	}
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	var mixture string
	if err := e.Pool.QueryRow(r.Context(), `SELECT piece_mixture FROM puzzles WHERE id = $1`, puzzleID).Scan(&mixture); err != nil {
		WriteError(w, http.StatusNotFound, "puzzle not found")
		return
	}

	_, err := e.Pool.Exec(r.Context(), `
		INSERT INTO user_puzzle_attempts (user_id, puzzle_id, piece_mixture, solved, time_spent_ms)
		VALUES ($1, $2, $3, $4, $5)`, uid, puzzleID, mixture, req.Solved, req.TimeSpentMs)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to save attempt")
		return
	}

	solvedInc := 0
	scoreDelta := 1.0
	if req.Solved {
		solvedInc = 1
		scoreDelta = -1.5 // Solving puzzles lowers weakness score automatically
	}
	_, _ = e.Pool.Exec(r.Context(), `
		INSERT INTO user_piece_weaknesses (user_id, piece_mixture, puzzles_attempted, puzzles_solved, weakness_score, updated_at)
		VALUES ($1, $2, 1, $3, GREATEST(0, $4), NOW())
		ON CONFLICT (user_id, piece_mixture) DO UPDATE SET
			puzzles_attempted = user_piece_weaknesses.puzzles_attempted + 1,
			puzzles_solved    = user_piece_weaknesses.puzzles_solved + $3,
			weakness_score    = GREATEST(0, user_piece_weaknesses.weakness_score + $4),
			updated_at        = NOW()`, uid, mixture, solvedInc, scoreDelta)

	WriteJSON(w, http.StatusOK, map[string]any{"recorded": true, "piece_mixture": mixture})
}
