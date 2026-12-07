package handlers

import (
	"net/http"
	"time"
)

// OwnerOverview powers the Business / Owner-Side App:
// - Total Users & Users with active Pro Subscription
// - Population-wide Weakness Cohort stats (e.g., X players needing Rook+Rook, Y needing Pawn+King)
// - Per-client weakness & automatic puzzle feed breakdown
func (e *Env) OwnerOverview(w http.ResponseWriter, r *http.Request) {
	var totalUsers, subscribedUsers, totalGames, totalPuzzles int
	_ = e.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM users`).Scan(&totalUsers)
	_ = e.Pool.QueryRow(r.Context(), `
		SELECT COUNT(DISTINCT user_id) FROM subscriptions
		WHERE plan = 'pro' AND status = 'active' AND (valid_until IS NULL OR valid_until > NOW())`).Scan(&subscribedUsers)
	_ = e.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM games WHERE analysis_status = 'completed'`).Scan(&totalGames)
	_ = e.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM puzzles`).Scan(&totalPuzzles)

	// Cohort aggregation: each user's #1 top piece_mixture weakness
	cohortRows, err := e.Pool.Query(r.Context(), `
		WITH top_weakness AS (
			SELECT DISTINCT ON (user_id) user_id, piece_mixture, weakness_score
			FROM user_piece_weaknesses
			WHERE weakness_score > 0
			ORDER BY user_id, weakness_score DESC
		)
		SELECT piece_mixture, COUNT(*) AS player_count, ROUND(AVG(weakness_score)::numeric, 2) AS avg_score
		FROM top_weakness
		GROUP BY piece_mixture
		ORDER BY player_count DESC`)
	var cohorts []map[string]any
	if err == nil {
		defer cohortRows.Close()
		for cohortRows.Next() {
			var mix string
			var cnt int
			var avg float64
			if err := cohortRows.Scan(&mix, &cnt, &avg); err == nil {
				cohorts = append(cohorts, map[string]any{
					"piece_mixture": mix,
					"player_count":  cnt,
					"avg_score":     avg,
				})
			}
		}
	}

	// Client weakness & automatic puzzle breakdown
	clientRows, err := e.Pool.Query(r.Context(), `
		SELECT u.id, u.name, u.email,
		       COALESCE((SELECT s.plan FROM subscriptions s WHERE s.user_id = u.id AND s.status = 'active' ORDER BY s.created_at DESC LIMIT 1), 'free') AS plan,
		       COALESCE((SELECT w.piece_mixture FROM user_piece_weaknesses w WHERE w.user_id = u.id AND w.weakness_score > 0 ORDER BY w.weakness_score DESC LIMIT 1), 'None yet') AS primary_weakness,
		       COALESCE((SELECT SUM(w.total_errors) FROM user_piece_weaknesses w WHERE w.user_id = u.id), 0) AS total_errors,
		       COALESCE((SELECT COUNT(*) FROM games g WHERE g.user_id = u.id), 0) AS games_count,
		       u.created_at
		FROM users u
		ORDER BY u.created_at DESC
		LIMIT 100`)
	var clients []map[string]any
	if err == nil {
		defer clientRows.Close()
		for clientRows.Next() {
			var id, name, email, plan, primaryWeakness string
			var totalErrors, gamesCount int
			var createdAt time.Time
			if err := clientRows.Scan(&id, &name, &email, &plan, &primaryWeakness, &totalErrors, &gamesCount, &createdAt); err == nil {
				clients = append(clients, map[string]any{
					"id":               id,
					"name":             name,
					"email":            email,
					"plan":             plan,
					"primary_weakness": primaryWeakness,
					"auto_puzzle_feed": primaryWeakness,
					"total_errors":     totalErrors,
					"games_count":      gamesCount,
					"created_at":       createdAt,
				})
			}
		}
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"total_users":      totalUsers,
		"subscribed_users": subscribedUsers,
		"analyzed_games":   totalGames,
		"puzzle_bank_size": totalPuzzles,
		"weakness_cohorts": cohorts,
		"clients":          clients,
	})
}
