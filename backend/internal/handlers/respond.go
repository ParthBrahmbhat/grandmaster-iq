package handlers

import (
	"context"
	"encoding/json"
	"net/http"

	"chess-analyzer-api/internal/config"
	"chess-analyzer-api/internal/razorpay"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Env struct {
	Pool     *pgxpool.Pool
	Cfg      config.Config
	Razorpay *razorpay.Client
}

type ctxKey string

const (
	ctxUserID Key = "userID"
	ctxRole   Key = "role"
)

type Key string

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func WriteError(w http.ResponseWriter, status int, msg string) {
	WriteJSON(w, status, map[string]string{"error": msg})
}

func DecodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(dst)
}

func UserFromContext(ctx context.Context) (string, string) {
	uid, _ := ctx.Value(ctxUserID).(string)
	role, _ := ctx.Value(ctxRole).(string)
	return uid, role
}

func WithUserContext(ctx context.Context, userID, role string) context.Context {
	ctx = context.WithValue(ctx, ctxUserID, userID)
	ctx = context.WithValue(ctx, ctxRole, role)
	return ctx
}

func IsUserPro(ctx context.Context, pool *pgxpool.Pool, userID string) bool {
	var exists bool
	_ = pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM subscriptions
			WHERE user_id = $1 AND plan = 'pro' AND status = 'active'
			  AND (valid_until IS NULL OR valid_until > NOW())
		)`, userID).Scan(&exists)
	return exists
}
