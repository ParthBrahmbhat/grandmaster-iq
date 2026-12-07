-- Chess Analyzer SaaS: PostgreSQL Initial Schema
-- Supports multi-user auth, Razorpay subscriptions, deep Stockfish game analysis,
-- piece-mixture weakness tracking, Lichess puzzles, and Owner/Business analytics.

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- 1. Users (Players & Business Owner)
CREATE TABLE IF NOT EXISTS users (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email             TEXT NOT NULL UNIQUE,
    password_hash     TEXT NOT NULL,
    name              TEXT NOT NULL,
    role              TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'owner')),
    chesscom_username TEXT DEFAULT '',
    lichess_username  TEXT DEFAULT '',
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Subscriptions & Razorpay Payments
CREATE TABLE IF NOT EXISTS subscriptions (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id              UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    plan                 TEXT NOT NULL DEFAULT 'free' CHECK (plan IN ('free', 'pro')),
    status               TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('pending', 'active', 'cancelled', 'expired')),
    razorpay_order_id    TEXT DEFAULT '',
    razorpay_payment_id  TEXT DEFAULT '',
    razorpay_signature   TEXT DEFAULT '',
    amount_paise         INTEGER NOT NULL DEFAULT 0,
    currency             TEXT NOT NULL DEFAULT 'INR',
    valid_until          TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_subscriptions_user_status ON subscriptions(user_id, status);

-- 3. Imported Chess Games
CREATE TABLE IF NOT EXISTS games (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    source             TEXT NOT NULL CHECK (source IN ('chesscom', 'lichess', 'pgn')),
    external_id        TEXT DEFAULT '',
    white_player       TEXT NOT NULL DEFAULT 'White',
    black_player       TEXT NOT NULL DEFAULT 'Black',
    user_color         TEXT NOT NULL DEFAULT 'white' CHECK (user_color IN ('white', 'black')),
    result             TEXT NOT NULL DEFAULT '*',
    time_control       TEXT DEFAULT '',
    pgn                TEXT NOT NULL,
    played_at          TIMESTAMPTZ,
    analysis_status    TEXT NOT NULL DEFAULT 'pending' CHECK (analysis_status IN ('pending', 'processing', 'completed', 'failed')),
    analysis_depth     INTEGER NOT NULL DEFAULT 18,
    custom_heuristics  BOOLEAN NOT NULL DEFAULT FALSE,
    white_accuracy     DOUBLE PRECISION DEFAULT 0,
    black_accuracy     DOUBLE PRECISION DEFAULT 0,
    white_rating_est   INTEGER DEFAULT 0,
    black_rating_est   INTEGER DEFAULT 0,
    summary_counts     JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_message      TEXT DEFAULT '',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_games_user_created ON games(user_id, created_at DESC);

-- 4. Per-Move Deep Engine Analysis
CREATE TABLE IF NOT EXISTS game_moves (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    game_id                UUID NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    ply                    INTEGER NOT NULL,
    side_to_move           TEXT NOT NULL CHECK (side_to_move IN ('white', 'black')),
    san                    TEXT NOT NULL,
    uci                    TEXT NOT NULL,
    fen_before             TEXT NOT NULL,
    fen_after              TEXT NOT NULL,
    eval_cp_before         INTEGER NOT NULL DEFAULT 0,
    eval_cp_after          INTEGER NOT NULL DEFAULT 0,
    mate_before            INTEGER,
    mate_after             INTEGER,
    win_pct_before         DOUBLE PRECISION NOT NULL DEFAULT 50,
    win_pct_after          DOUBLE PRECISION NOT NULL DEFAULT 50,
    win_loss               DOUBLE PRECISION NOT NULL DEFAULT 0,
    classification         TEXT NOT NULL CHECK (classification IN ('Brilliant', 'Best', 'Good', 'Avg', 'Inaccurate', 'Blunder')),
    best_move_uci          TEXT NOT NULL DEFAULT '',
    best_move_san          TEXT NOT NULL DEFAULT '',
    top_lines              JSONB NOT NULL DEFAULT '[]'::jsonb,
    missed_mate            BOOLEAN NOT NULL DEFAULT FALSE,
    weakness_piece_mixture TEXT DEFAULT '',
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (game_id, ply)
);

CREATE INDEX IF NOT EXISTS idx_game_moves_game_ply ON game_moves(game_id, ply);

-- 5. User Piece-Mixture Weakness Profile (Aggregated from Games + Puzzles)
-- Example piece_mixture values: 'Pawn+King', 'Queen+Bishop', 'Rook+Rook', 'Rook+Knight', etc.
CREATE TABLE IF NOT EXISTS user_piece_weaknesses (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    piece_mixture     TEXT NOT NULL,
    total_errors      INTEGER NOT NULL DEFAULT 0,
    missed_mates      INTEGER NOT NULL DEFAULT 0,
    blunders          INTEGER NOT NULL DEFAULT 0,
    inaccuracies      INTEGER NOT NULL DEFAULT 0,
    puzzles_attempted INTEGER NOT NULL DEFAULT 0,
    puzzles_solved    INTEGER NOT NULL DEFAULT 0,
    weakness_score    DOUBLE PRECISION NOT NULL DEFAULT 0,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, piece_mixture)
);

CREATE INDEX IF NOT EXISTS idx_weaknesses_user_score ON user_piece_weaknesses(user_id, weakness_score DESC);
CREATE INDEX IF NOT EXISTS idx_weaknesses_mixture ON user_piece_weaknesses(piece_mixture);

-- 6. Lichess Open Puzzle Bank (Tagged by Solution Piece Mixture)
CREATE TABLE IF NOT EXISTS puzzles (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    lichess_puzzle_id TEXT NOT NULL UNIQUE,
    fen               TEXT NOT NULL,
    moves_uci         TEXT NOT NULL,
    rating            INTEGER NOT NULL DEFAULT 1500,
    themes            TEXT[] NOT NULL DEFAULT '{}',
    piece_mixture     TEXT NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_puzzles_mixture_rating ON puzzles(piece_mixture, rating);

-- 7. User Puzzle Attempts
CREATE TABLE IF NOT EXISTS user_puzzle_attempts (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    puzzle_id     UUID NOT NULL REFERENCES puzzles(id) ON DELETE CASCADE,
    piece_mixture TEXT NOT NULL,
    solved        BOOLEAN NOT NULL,
    time_spent_ms INTEGER NOT NULL DEFAULT 0,
    attempted_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_attempts_user_time ON user_puzzle_attempts(user_id, attempted_at DESC);
