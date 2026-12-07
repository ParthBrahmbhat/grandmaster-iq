package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"chess-analyzer-api/internal/analyzer"
	"chess-analyzer-api/internal/importer"
	"chess-analyzer-api/internal/pgn"
)

func (e *Env) ImportPGN(w http.ResponseWriter, r *http.Request) {
	uid, _ := UserFromContext(r.Context())
	var req struct {
		PGN       string `json:"pgn"`
		UserColor string `json:"user_color"`
	}
	if err := DecodeJSON(r, &req); err != nil || strings.TrimSpace(req.PGN) == "" {
		WriteError(w, http.StatusBadRequest, "pgn is required")
		return
	}

	rawGames := pgn.SplitPGNs(req.PGN)
	var inserted []map[string]any
	for _, raw := range rawGames {
		parsed, err := pgn.ParseGame(raw)
		if err != nil {
			continue
		}
		color := req.UserColor
		if color != "black" {
			color = "white"
		}
		var id string
		err = e.Pool.QueryRow(r.Context(), `
			INSERT INTO games (user_id, source, white_player, black_player, user_color, result, time_control, pgn)
			VALUES ($1, 'pgn', $2, $3, $4, $5, $6, $7)
			RETURNING id`,
			uid, parsed.White, parsed.Black, color, parsed.Result, parsed.TimeControl, raw).Scan(&id)
		if err == nil {
			inserted = append(inserted, map[string]any{
				"id":           id,
				"white_player": parsed.White,
				"black_player": parsed.Black,
				"result":       parsed.Result,
			})
		}
	}

	if len(inserted) == 0 {
		WriteError(w, http.StatusBadRequest, "no valid PGN games could be parsed")
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"imported": len(inserted), "games": inserted})
}

func (e *Env) ImportChessCom(w http.ResponseWriter, r *http.Request) {
	e.importExternal(w, r, "chesscom")
}

func (e *Env) ImportLichess(w http.ResponseWriter, r *http.Request) {
	e.importExternal(w, r, "lichess")
}

func (e *Env) importExternal(w http.ResponseWriter, r *http.Request, source string) {
	uid, _ := UserFromContext(r.Context())
	var req struct {
		Username string `json:"username"`
		Limit    int    `json:"limit"`
	}
	if err := DecodeJSON(r, &req); err != nil || strings.TrimSpace(req.Username) == "" {
		WriteError(w, http.StatusBadRequest, "username is required")
		return
	}
	if req.Limit <= 0 || req.Limit > 20 {
		req.Limit = 10
	}

	var fetched []importer.ImportedGame
	var err error
	if source == "chesscom" {
		fetched, err = importer.FetchChessComGames(r.Context(), req.Username, req.Limit)
		_, _ = e.Pool.Exec(r.Context(), `UPDATE users SET chesscom_username = $2 WHERE id = $1`, uid, req.Username)
	} else {
		fetched, err = importer.FetchLichessGames(r.Context(), req.Username, req.Limit)
		_, _ = e.Pool.Exec(r.Context(), `UPDATE users SET lichess_username = $2 WHERE id = $1`, uid, req.Username)
	}
	if err != nil {
		WriteError(w, http.StatusBadGateway, err.Error())
		return
	}

	unameLower := strings.ToLower(strings.TrimSpace(req.Username))
	var inserted []map[string]any
	for _, g := range fetched {
		parsed, err := pgn.ParseGame(g.PGN)
		if err != nil {
			continue
		}
		userColor := "white"
		if strings.ToLower(parsed.Black) == unameLower {
			userColor = "black"
		}

		var exists bool
		_ = e.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM games WHERE user_id = $1 AND external_id = $2 AND external_id <> '')`, uid, g.ExternalID).Scan(&exists)
		if exists {
			continue
		}

		var id string
		err = e.Pool.QueryRow(r.Context(), `
			INSERT INTO games (user_id, source, external_id, white_player, black_player, user_color, result, time_control, pgn, played_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			RETURNING id`,
			uid, source, g.ExternalID, parsed.White, parsed.Black, userColor, parsed.Result, g.TimeControl, g.PGN, g.PlayedAt).Scan(&id)
		if err == nil {
			inserted = append(inserted, map[string]any{
				"id":           id,
				"white_player": parsed.White,
				"black_player": parsed.Black,
				"result":       parsed.Result,
			})
		}
	}

	WriteJSON(w, http.StatusOK, map[string]any{"imported": len(inserted), "games": inserted})
}

func (e *Env) ListGames(w http.ResponseWriter, r *http.Request) {
	uid, _ := UserFromContext(r.Context())
	rows, err := e.Pool.Query(r.Context(), `
		SELECT id, source, white_player, black_player, user_color, result, time_control,
		       analysis_status, analysis_depth, white_accuracy, black_accuracy,
		       white_rating_est, black_rating_est, summary_counts, created_at
		FROM games
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT 50`, uid)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to load games")
		return
	}
	defer rows.Close()

	var games []map[string]any
	for rows.Next() {
		var id, source, white, black, ucolor, res, tc, status string
		var depth, wRat, bRat int
		var wAcc, bAcc float64
		var summary json.RawMessage
		var createdAt time.Time
		if err := rows.Scan(&id, &source, &white, &black, &ucolor, &res, &tc, &status, &depth, &wAcc, &bAcc, &wRat, &bRat, &summary, &createdAt); err == nil {
			games = append(games, map[string]any{
				"id":               id,
				"source":           source,
				"white_player":     white,
				"black_player":     black,
				"user_color":       ucolor,
				"result":           res,
				"time_control":     tc,
				"analysis_status":  status,
				"analysis_depth":   depth,
				"white_accuracy":   wAcc,
				"black_accuracy":   bAcc,
				"white_rating_est": wRat,
				"black_rating_est": bRat,
				"summary_counts":   summary,
				"created_at":       createdAt,
			})
		}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"games": games})
}

func (e *Env) GetGame(w http.ResponseWriter, r *http.Request) {
	uid, _ := UserFromContext(r.Context())
	gameID := r.PathValue("id")

	var source, white, black, ucolor, res, tc, rawPGN, status, errMsg string
	var depth, wRat, bRat int
	var customHeur bool
	var wAcc, bAcc float64
	var summary json.RawMessage
	err := e.Pool.QueryRow(r.Context(), `
		SELECT source, white_player, black_player, user_color, result, time_control, pgn,
		       analysis_status, analysis_depth, custom_heuristics, white_accuracy, black_accuracy,
		       white_rating_est, black_rating_est, summary_counts, error_message
		FROM games WHERE id = $1 AND user_id = $2`, gameID, uid).Scan(
		&source, &white, &black, &ucolor, &res, &tc, &rawPGN,
		&status, &depth, &customHeur, &wAcc, &bAcc, &wRat, &bRat, &summary, &errMsg,
	)
	if err != nil {
		WriteError(w, http.StatusNotFound, "game not found")
		return
	}

	rows, err := e.Pool.Query(r.Context(), `
		SELECT ply, side_to_move, san, uci, fen_before, fen_after,
		       eval_cp_before, eval_cp_after, mate_before, mate_after,
		       win_pct_before, win_pct_after, win_loss, classification,
		       best_move_uci, best_move_san, top_lines, missed_mate, weakness_piece_mixture
		FROM game_moves WHERE game_id = $1 ORDER BY ply ASC`, gameID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to load moves")
		return
	}
	defer rows.Close()

	var moves []map[string]any
	for rows.Next() {
		var ply, cpB, cpA int
		var mateB, mateA *int
		var stm, san, uci, fenB, fenA, cls, bestUCI, bestSAN, mixture string
		var winB, winA, winLoss float64
		var topLines json.RawMessage
		var missedMate bool
		if err := rows.Scan(&ply, &stm, &san, &uci, &fenB, &fenA, &cpB, &cpA, &mateB, &mateA,
			&winB, &winA, &winLoss, &cls, &bestUCI, &bestSAN, &topLines, &missedMate, &mixture); err == nil {
			moves = append(moves, map[string]any{
				"ply":                    ply,
				"side_to_move":           stm,
				"san":                    san,
				"uci":                    uci,
				"fen_before":             fenB,
				"fen_after":              fenA,
				"eval_cp_before":         cpB,
				"eval_cp_after":          cpA,
				"mate_before":            mateB,
				"mate_after":             mateA,
				"win_pct_before":         winB,
				"win_pct_after":          winA,
				"win_loss":               winLoss,
				"classification":         cls,
				"best_move_uci":          bestUCI,
				"best_move_san":          bestSAN,
				"top_lines":              topLines,
				"missed_mate":            missedMate,
				"weakness_piece_mixture": mixture,
			})
		}
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"id":                gameID,
		"source":            source,
		"white_player":      white,
		"black_player":      black,
		"user_color":        ucolor,
		"result":            res,
		"time_control":      tc,
		"pgn":               rawPGN,
		"analysis_status":   status,
		"analysis_depth":    depth,
		"custom_heuristics": customHeur,
		"white_accuracy":    wAcc,
		"black_accuracy":    bAcc,
		"white_rating_est":  wRat,
		"black_rating_est":  bRat,
		"summary_counts":    summary,
		"error_message":     errMsg,
		"moves":             moves,
	})
}

func (e *Env) AnalyzeGame(w http.ResponseWriter, r *http.Request) {
	uid, _ := UserFromContext(r.Context())
	gameID := r.PathValue("id")

	var req struct {
		Depth   int                    `json:"depth"`
		Weights analyzer.CustomWeights `json:"weights"`
	}
	_ = DecodeJSON(r, &req)

	isPro := IsUserPro(r.Context(), e.Pool, uid)
	if !isPro {
		// Enforce daily free review limit and cap depth for free tier
		var todayCount int
		_ = e.Pool.QueryRow(r.Context(), `
			SELECT COUNT(*) FROM games
			WHERE user_id = $1 AND analysis_status = 'completed' AND updated_at > NOW() - INTERVAL '24 hours'`, uid).Scan(&todayCount)
		if todayCount >= e.Cfg.FreeDailyReviews {
			WriteError(w, http.StatusPaymentRequired, "Free daily review limit reached. Upgrade to Pro for unlimited deep analysis.")
			return
		}
		if req.Depth <= 0 || req.Depth > 14 {
			req.Depth = 14
		}
	} else if req.Depth <= 0 || req.Depth > 22 {
		req.Depth = e.Cfg.DefaultDepth
	}

	// Run deep analysis asynchronously so the HTTP call returns immediately
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		_ = analyzer.RunGameAnalysis(ctx, e.Pool, e.Cfg, gameID, uid, req.Depth, req.Weights)
	}()

	WriteJSON(w, http.StatusAccepted, map[string]any{
		"status": "processing",
		"depth":  req.Depth,
		"pro":    isPro,
	})
}
