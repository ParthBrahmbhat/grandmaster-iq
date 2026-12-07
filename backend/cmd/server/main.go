package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"chess-analyzer-api/internal/config"
	"chess-analyzer-api/internal/db"
	"chess-analyzer-api/internal/handlers"
	"chess-analyzer-api/internal/middleware"
	"chess-analyzer-api/internal/razorpay"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.ConnectAndMigrate(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database startup failed: %v", err)
	}
	defer pool.Close()

	env := &handlers.Env{
		Pool:     pool,
		Cfg:      cfg,
		Razorpay: razorpay.NewClient(cfg.RazorpayKeyID, cfg.RazorpayKeySecret, cfg.RazorpayWebhookSecret),
	}

	mux := http.NewServeMux()
	auth := func(fn http.HandlerFunc) http.HandlerFunc {
		return middleware.RequireAuth(cfg.JWTSecret, fn)
	}
	ownerOnly := func(fn http.HandlerFunc) http.HandlerFunc {
		return auth(middleware.RequireOwner(fn))
	}

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		handlers.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Auth
	mux.HandleFunc("POST /api/auth/register", env.Register)
	mux.HandleFunc("POST /api/auth/login", env.Login)
	mux.HandleFunc("GET /api/auth/me", auth(env.Me))

	// Games & Analysis
	mux.HandleFunc("GET /api/games", auth(env.ListGames))
	mux.HandleFunc("GET /api/games/{id}", auth(env.GetGame))
	mux.HandleFunc("POST /api/games/import/pgn", auth(env.ImportPGN))
	mux.HandleFunc("POST /api/games/import/chesscom", auth(env.ImportChessCom))
	mux.HandleFunc("POST /api/games/import/lichess", auth(env.ImportLichess))
	mux.HandleFunc("POST /api/games/{id}/analyze", auth(env.AnalyzeGame))

	// Adaptive Piece-Mixture Weaknesses & Lichess Puzzles
	mux.HandleFunc("GET /api/user/weaknesses", auth(env.GetUserWeaknesses))
	mux.HandleFunc("GET /api/puzzles/recommended", auth(env.GetRecommendedPuzzles))
	mux.HandleFunc("POST /api/puzzles/{id}/attempt", auth(env.RecordPuzzleAttempt))

	// Razorpay Subscriptions
	mux.HandleFunc("POST /api/billing/razorpay/order", auth(env.CreateRazorpayOrder))
	mux.HandleFunc("POST /api/billing/razorpay/verify", auth(env.VerifyRazorpayPayment))
	mux.HandleFunc("POST /api/billing/razorpay/webhook", env.RazorpayWebhook)

	// Owner / Business-Side Dashboard
	mux.HandleFunc("GET /api/owner/overview", ownerOnly(env.OwnerOverview))

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      middleware.CORS(cfg.FrontendURL, mux),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 60 * time.Second,
	}

	go func() {
		log.Printf("Chess Analyzer Go API listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}
