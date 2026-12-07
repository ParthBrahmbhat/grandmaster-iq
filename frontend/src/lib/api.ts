export const API_BASE = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

export type User = {
  id: string;
  email: string;
  name: string;
  role: "user" | "owner";
  plan: "free" | "pro";
  chesscom_username?: string;
  lichess_username?: string;
};

export type EngineLine = {
  multipv: number;
  depth: number;
  cp: number;
  is_mate: boolean;
  mate_in: number;
  pv_uci: string[];
  pv_san: string[];
};

export type MoveClassification = "Brilliant" | "Best" | "Good" | "Avg" | "Inaccurate" | "Blunder";

export type GameMove = {
  ply: number;
  side_to_move: "white" | "black";
  san: string;
  uci: string;
  fen_before: string;
  fen_after: string;
  eval_cp_before: number;
  eval_cp_after: number;
  mate_before: number | null;
  mate_after: number | null;
  win_pct_before: number;
  win_pct_after: number;
  win_loss: number;
  classification: MoveClassification;
  best_move_uci: string;
  best_move_san: string;
  top_lines: EngineLine[];
  missed_mate: boolean;
  weakness_piece_mixture: string;
};

export type GameSummaryCounts = {
  white?: Record<MoveClassification, number>;
  black?: Record<MoveClassification, number>;
};

export type ChessGame = {
  id: string;
  source: "chesscom" | "lichess" | "pgn";
  white_player: string;
  black_player: string;
  user_color: "white" | "black";
  result: string;
  time_control: string;
  pgn?: string;
  analysis_status: "pending" | "processing" | "completed" | "failed";
  analysis_depth: number;
  custom_heuristics?: boolean;
  white_accuracy: number;
  black_accuracy: number;
  white_rating_est: number;
  black_rating_est: number;
  summary_counts: GameSummaryCounts;
  error_message?: string;
  created_at?: string;
  moves?: GameMove[];
};

export type PieceWeakness = {
  piece_mixture: string;
  total_errors: number;
  missed_mates: number;
  blunders: number;
  inaccuracies: number;
  puzzles_attempted: number;
  puzzles_solved: number;
  weakness_score: number;
};

export type PuzzleItem = {
  id: string;
  lichess_puzzle_id: string;
  fen: string;
  moves_uci: string;
  rating: number;
  themes: string[];
  piece_mixture: string;
  targeted_weakness: boolean;
};

export type OwnerOverview = {
  total_users: number;
  subscribed_users: number;
  analyzed_games: number;
  puzzle_bank_size: number;
  weakness_cohorts: { piece_mixture: string; player_count: number; avg_score: number }[];
  clients: {
    id: string;
    name: string;
    email: string;
    plan: string;
    primary_weakness: string;
    auto_puzzle_feed: string;
    total_errors: number;
    games_count: number;
  }[];
};

export async function apiFetch<T>(path: string, options: RequestInit = {}, token?: string | null): Promise<T> {
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
    ...(options.headers as Record<string, string> | undefined),
  };
  if (token) headers["Authorization"] = `Bearer ${token}`;

  const res = await fetch(`${API_BASE}${path}`, { ...options, headers });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `Request failed (${res.status})`);
  }
  return data as T;
}
