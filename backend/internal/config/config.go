package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}

type Config struct {
	Port                  string
	DatabaseURL           string
	JWTSecret             string
	StockfishPath         string
	AnalyzerPath          string
	DefaultDepth          int
	FreeDailyReviews      int
	RazorpayKeyID         string
	RazorpayKeySecret     string
	RazorpayWebhookSecret string
	RazorpayDemoMode      bool
	ProPlanAmountPaise    int
	FrontendURL           string
}

func Load() Config {
	loadDotEnv(".env")
	return Config{
		Port:                  getEnv("PORT", "8080"),
		DatabaseURL:           getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/chess_analyzer?sslmode=disable"),
		JWTSecret:             getEnv("JWT_SECRET", "dev-secret-change-in-production"),
		StockfishPath:         getEnv("STOCKFISH_PATH", "../engine/bin/stockfish.exe"),
		AnalyzerPath:          getEnv("ANALYZER_PATH", "../engine/bin/analyzer.exe"),
		DefaultDepth:          getEnvInt("ANALYSIS_DEPTH", 16),
		FreeDailyReviews:      getEnvInt("FREE_DAILY_REVIEWS", 2),
		RazorpayKeyID:         getEnv("RAZORPAY_KEY_ID", ""),
		RazorpayKeySecret:     getEnv("RAZORPAY_KEY_SECRET", ""),
		RazorpayWebhookSecret: getEnv("RAZORPAY_WEBHOOK_SECRET", ""),
		RazorpayDemoMode:      strings.EqualFold(getEnv("RAZORPAY_DEMO_MODE", "false"), "true"),
		ProPlanAmountPaise:    getEnvInt("PRO_PLAN_AMOUNT_PAISE", 49900),
		FrontendURL:           getEnv("FRONTEND_URL", "http://localhost:3000"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
