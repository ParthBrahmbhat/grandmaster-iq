package handlers

import (
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

func (e *Env) Register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Name     string `json:"name"`
		Role     string `json:"role"`
	}
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.Email == "" || len(req.Password) < 6 || strings.TrimSpace(req.Name) == "" {
		WriteError(w, http.StatusBadRequest, "name, valid email, and password (min 6 chars) required")
		return
	}

	// Only allow 'owner' role if there are zero existing owners (initial bootstrap)
	role := "user"
	if req.Role == "owner" {
		var ownerCount int
		_ = e.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM users WHERE role = 'owner'`).Scan(&ownerCount)
		if ownerCount == 0 {
			role = "owner"
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	var userID string
	err = e.Pool.QueryRow(r.Context(), `
		INSERT INTO users (email, password_hash, name, role)
		VALUES ($1, $2, $3, $4)
		RETURNING id`, req.Email, string(hash), strings.TrimSpace(req.Name), role).Scan(&userID)
	if err != nil {
		WriteError(w, http.StatusConflict, "email already registered")
		return
	}

	_, _ = e.Pool.Exec(r.Context(), `INSERT INTO subscriptions (user_id, plan, status) VALUES ($1, 'free', 'active')`, userID)

	tok, err := e.signJWT(userID, role)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "token generation failed")
		return
	}

	WriteJSON(w, http.StatusCreated, map[string]any{
		"token": tok,
		"user": map[string]any{
			"id":    userID,
			"email": req.Email,
			"name":  req.Name,
			"role":  role,
			"plan":  "free",
		},
	})
}

func (e *Env) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	var userID, hash, name, role, chesscom, lichess string
	err := e.Pool.QueryRow(r.Context(), `
		SELECT id, password_hash, name, role, chesscom_username, lichess_username
		FROM users WHERE email = $1`, req.Email).Scan(&userID, &hash, &name, &role, &chesscom, &lichess)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		WriteError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	tok, err := e.signJWT(userID, role)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "token generation failed")
		return
	}

	plan := "free"
	if IsUserPro(r.Context(), e.Pool, userID) {
		plan = "pro"
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"token": tok,
		"user": map[string]any{
			"id":                userID,
			"email":             req.Email,
			"name":              name,
			"role":              role,
			"plan":              plan,
			"chesscom_username": chesscom,
			"lichess_username":  lichess,
		},
	})
}

func (e *Env) Me(w http.ResponseWriter, r *http.Request) {
	uid, _ := UserFromContext(r.Context())
	var email, name, role, chesscom, lichess string
	err := e.Pool.QueryRow(r.Context(), `
		SELECT email, name, role, chesscom_username, lichess_username
		FROM users WHERE id = $1`, uid).Scan(&email, &name, &role, &chesscom, &lichess)
	if err != nil {
		WriteError(w, http.StatusNotFound, "user not found")
		return
	}

	plan := "free"
	if IsUserPro(r.Context(), e.Pool, uid) {
		plan = "pro"
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"id":                uid,
		"email":             email,
		"name":              name,
		"role":              role,
		"plan":              plan,
		"chesscom_username": chesscom,
		"lichess_username":  lichess,
	})
}

func (e *Env) signJWT(userID, role string) (string, error) {
	claims := jwt.MapClaims{
		"sub":  userID,
		"role": role,
		"exp":  time.Now().Add(7 * 24 * time.Hour).Unix(),
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return t.SignedString([]byte(e.Cfg.JWTSecret))
}
