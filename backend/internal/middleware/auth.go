package middleware

import (
	"net/http"
	"strings"

	"chess-analyzer-api/internal/handlers"

	"github.com/golang-jwt/jwt/v5"
)

func CORS(frontendOrigins string, next http.Handler) http.Handler {
	allowed := strings.Split(frontendOrigins, ",")
	for i := range allowed {
		allowed[i] = strings.TrimSpace(allowed[i])
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		matched := ""
		for _, a := range allowed {
			if a == "*" || (origin != "" && origin == a) {
				matched = origin
				break
			}
		}
		if matched == "" && len(allowed) > 0 {
			matched = allowed[0]
		}
		if matched != "" {
			w.Header().Set("Access-Control-Allow-Origin", matched)
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func RequireAuth(jwtSecret string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if !strings.HasPrefix(authHeader, "Bearer ") {
			handlers.WriteError(w, http.StatusUnauthorized, "missing bearer token")
			return
		}
		rawToken := strings.TrimPrefix(authHeader, "Bearer ")
		tok, err := jwt.Parse(rawToken, func(t *jwt.Token) (any, error) {
			return []byte(jwtSecret), nil
		})
		if err != nil || !tok.Valid {
			handlers.WriteError(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}
		claims, ok := tok.Claims.(jwt.MapClaims)
		if !ok {
			handlers.WriteError(w, http.StatusUnauthorized, "invalid claims")
			return
		}
		sub, _ := claims["sub"].(string)
		role, _ := claims["role"].(string)
		if sub == "" {
			handlers.WriteError(w, http.StatusUnauthorized, "missing subject")
			return
		}
		ctx := handlers.WithUserContext(r.Context(), sub, role)
		next(w, r.WithContext(ctx))
	}
}

func RequireOwner(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, role := handlers.UserFromContext(r.Context())
		if role != "owner" {
			handlers.WriteError(w, http.StatusForbidden, "owner access required")
			return
		}
		next(w, r)
	}
}
