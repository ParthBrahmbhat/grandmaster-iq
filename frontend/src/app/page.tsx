"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Chess } from "chess.js";
import type { Key } from "chessground/types";
import {
  Activity,
  Award,
  BarChart3,
  ChevronFirst,
  ChevronLast,
  ChevronLeft,
  ChevronRight,
  Crown,
  Flame,
  LogOut,
  Play,
  Puzzle,
  RefreshCw,
  RotateCw,
  Sliders,
  Sparkles,
  Upload,
  Users,
} from "lucide-react";
import ChessBoardView from "@/components/ChessBoardView";
import EvalBar from "@/components/EvalBar";
import {
  apiFetch,
  type ChessGame,
  type MoveClassification,
  type OwnerOverview,
  type PieceWeakness,
  type PuzzleItem,
  type User,
} from "@/lib/api";

declare global {
  interface Window {
    Razorpay?: new (options: Record<string, unknown>) => { open: () => void };
  }
}

const CLASS_BADGES: Record<MoveClassification, { label: string; color: string }> = {
  Brilliant: { label: "!!", color: "bg-cyan-500/20 text-cyan-300 border-cyan-500/40" },
  Best: { label: "★", color: "bg-emerald-500/20 text-emerald-300 border-emerald-500/40" },
  Good: { label: "✓", color: "bg-lime-500/20 text-lime-300 border-lime-500/40" },
  Avg: { label: "~", color: "bg-zinc-600/30 text-zinc-300 border-zinc-500/40" },
  Inaccurate: { label: "?!", color: "bg-amber-500/20 text-amber-300 border-amber-500/40" },
  Blunder: { label: "??", color: "bg-rose-500/20 text-rose-300 border-rose-500/40" },
};

const START_FEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";

function toDests(chess: Chess): Map<Key, Key[]> {
  const dests = new Map<Key, Key[]>();
  for (const m of chess.moves({ verbose: true })) {
    const from = m.from as Key;
    const list = dests.get(from) || [];
    list.push(m.to as Key);
    dests.set(from, list);
  }
  return dests;
}

export default function HomePage() {
  const [token, setToken] = useState<string | null>(null);
  const [user, setUser] = useState<User | null>(null);
  const [authMode, setAuthMode] = useState<"login" | "register">("login");
  const [authForm, setAuthForm] = useState({ name: "", email: "", password: "", role: "user" });
  const [authError, setAuthError] = useState("");

  const [tab, setTab] = useState<"review" | "puzzles" | "owner">("review");
  const [notice, setNotice] = useState<string>("");

  // Games & Review
  const [games, setGames] = useState<ChessGame[]>([]);
  const [activeGame, setActiveGame] = useState<ChessGame | null>(null);
  const [plyIndex, setPlyIndex] = useState<number>(0); // 0 = startpos, 1..N = after ply
  const [orientation, setOrientation] = useState<"white" | "black">("white");
  const [importMode, setImportMode] = useState<"chesscom" | "lichess" | "pgn">("chesscom");
  const [importInput, setImportInput] = useState("");
  const [busy, setBusy] = useState(false);

  // Custom Stockfish C++ Heuristic Controls
  const [depth, setDepth] = useState(16);
  const [showCustomWeights, setShowCustomWeights] = useState(false);
  const [weights, setWeights] = useState({
    enabled: false,
    pawn_bonus: 0,
    knight_bonus: 0,
    bishop_bonus: 25,
    rook_bonus: 0,
    queen_bonus: 0,
    bishop_pair_bonus: 45,
  });

  // Weakness & Puzzles
  const [weaknesses, setWeaknesses] = useState<PieceWeakness[]>([]);
  const [puzzles, setPuzzles] = useState<PuzzleItem[]>([]);
  const [puzzleIdx, setPuzzleIdx] = useState(0);
  const [puzzleFen, setPuzzleFen] = useState(START_FEN);
  const [puzzleStep, setPuzzleStep] = useState(1);
  const [puzzleStatus, setPuzzleStatus] = useState<"playing" | "solved" | "failed">("playing");
  const [puzzleStartedAt, setPuzzleStartedAt] = useState<number>(Date.now());

  // Owner Dashboard
  const [ownerData, setOwnerData] = useState<OwnerOverview | null>(null);

  useEffect(() => {
    const saved = localStorage.getItem("gm_iq_token");
    if (saved) setToken(saved);
  }, []);

  const loadUserAndGames = useCallback(async (tok: string) => {
    try {
      const me = await apiFetch<User>("/api/auth/me", {}, tok);
      setUser(me);
      const gRes = await apiFetch<{ games: ChessGame[] }>("/api/games", {}, tok);
      setGames(gRes.games || []);
    } catch {
      localStorage.removeItem("gm_iq_token");
      setToken(null);
      setUser(null);
    }
  }, []);

  useEffect(() => {
    if (token) loadUserAndGames(token);
  }, [token, loadUserAndGames]);

  // Poll active game while analysis is processing
  useEffect(() => {
    if (!token || !activeGame || activeGame.analysis_status !== "processing") return;
    const timer = setInterval(async () => {
      try {
        const updated = await apiFetch<ChessGame>(`/api/games/${activeGame.id}`, {}, token);
        setActiveGame(updated);
        if (updated.analysis_status !== "processing") {
          const gRes = await apiFetch<{ games: ChessGame[] }>("/api/games", {}, token);
          setGames(gRes.games || []);
        }
      } catch {
        // ignore transient poll errors
      }
    }, 2500);
    return () => clearInterval(timer);
  }, [token, activeGame]);

  const loadWeaknessesAndPuzzles = useCallback(async () => {
    if (!token) return;
    try {
      const [wRes, pRes] = await Promise.all([
        apiFetch<{ weaknesses: PieceWeakness[] }>("/api/user/weaknesses", {}, token),
        apiFetch<{ puzzles: PuzzleItem[] }>("/api/puzzles/recommended", {}, token),
      ]);
      setWeaknesses(wRes.weaknesses || []);
      const list = pRes.puzzles || [];
      setPuzzles(list);
      setPuzzleIdx(0);
      if (list.length > 0) setupPuzzleBoard(list[0]);
    } catch (err) {
      setNotice((err as Error).message);
    }
  }, [token]);

  const loadOwnerOverview = useCallback(async () => {
    if (!token) return;
    try {
      const data = await apiFetch<OwnerOverview>("/api/owner/overview", {}, token);
      setOwnerData(data);
    } catch (err) {
      setNotice((err as Error).message);
    }
  }, [token]);

  useEffect(() => {
    if (!token) return;
    if (tab === "puzzles") loadWeaknessesAndPuzzles();
    if (tab === "owner" && user?.role === "owner") loadOwnerOverview();
  }, [tab, token, user?.role, loadWeaknessesAndPuzzles, loadOwnerOverview]);

  function setupPuzzleBoard(p: PuzzleItem) {
    const chess = new Chess(p.fen);
    const moves = p.moves_uci.split(/\s+/).filter(Boolean);
    // Lichess puzzle format: moves[0] is opponent's setup move
    if (moves.length > 0) {
      const m0 = moves[0];
      chess.move({ from: m0.slice(0, 2), to: m0.slice(2, 4), promotion: m0[4] || undefined });
    }
    setPuzzleFen(chess.fen());
    setPuzzleStep(1);
    setPuzzleStatus("playing");
    setPuzzleStartedAt(Date.now());
  }

  async function handleAuthSubmit(e: React.FormEvent) {
    e.preventDefault();
    setAuthError("");
    try {
      const endpoint = authMode === "login" ? "/api/auth/login" : "/api/auth/register";
      const res = await apiFetch<{ token: string; user: User }>(endpoint, {
        method: "POST",
        body: JSON.stringify(authForm),
      });
      localStorage.setItem("gm_iq_token", res.token);
      setToken(res.token);
      setUser(res.user);
    } catch (err) {
      setAuthError((err as Error).message);
    }
  }

  async function handleImport(e: React.FormEvent) {
    e.preventDefault();
    if (!token || !importInput.trim()) return;
    setBusy(true);
    setNotice("");
    try {
      const endpoint =
        importMode === "pgn"
          ? "/api/games/import/pgn"
          : importMode === "chesscom"
            ? "/api/games/import/chesscom"
            : "/api/games/import/lichess";
      const body =
        importMode === "pgn" ? { pgn: importInput, user_color: "white" } : { username: importInput.trim(), limit: 10 };
      const res = await apiFetch<{ imported: number }>(
        endpoint,
        { method: "POST", body: JSON.stringify(body) },
        token
      );
      setNotice(`Imported ${res.imported} game(s).`);
      setImportInput("");
      const gRes = await apiFetch<{ games: ChessGame[] }>("/api/games", {}, token);
      setGames(gRes.games || []);
    } catch (err) {
      setNotice((err as Error).message);
    } finally {
      setBusy(false);
    }
  }

  async function openGame(id: string) {
    if (!token) return;
    try {
      const g = await apiFetch<ChessGame>(`/api/games/${id}`, {}, token);
      setActiveGame(g);
      setOrientation(g.user_color || "white");
      setPlyIndex(0);
    } catch (err) {
      setNotice((err as Error).message);
    }
  }

  async function startAnalysis() {
    if (!token || !activeGame) return;
    setNotice("");
    try {
      await apiFetch(
        `/api/games/${activeGame.id}/analyze`,
        { method: "POST", body: JSON.stringify({ depth, weights }) },
        token
      );
      setActiveGame({ ...activeGame, analysis_status: "processing" });
    } catch (err) {
      setNotice((err as Error).message);
    }
  }

  async function handleRazorpayUpgrade() {
    if (!token || !user) return;
    try {
      const order = await apiFetch<{
        order_id: string;
        amount: number;
        currency: string;
        key_id: string;
        demo_mode?: boolean;
      }>("/api/billing/razorpay/order", { method: "POST" }, token);

      if (order.demo_mode) {
        const confirmed = window.confirm(
          `Razorpay Demo Mode: Simulate ₹${(order.amount / 100).toFixed(0)} Pro subscription payment for order ${order.order_id}?`
        );
        if (!confirmed) return;
        await apiFetch(
          "/api/billing/razorpay/verify",
          {
            method: "POST",
            body: JSON.stringify({
              razorpay_order_id: order.order_id,
              razorpay_payment_id: "pay_demo_" + Date.now(),
              razorpay_signature: "demo_signature",
            }),
          },
          token
        );
        setNotice("Pro subscription activated (Demo Mode)!");
        await loadUserAndGames(token);
        if (user.role === "owner") await loadOwnerOverview();
        return;
      }

      if (!window.Razorpay) {
        setNotice("Razorpay Checkout script not loaded yet.");
        return;
      }
      const rzp = new window.Razorpay({
        key: order.key_id,
        amount: order.amount,
        currency: order.currency,
        name: "GrandmasterIQ Pro",
        description: "Unlimited Deep Stockfish Analysis & Adaptive Weakness Puzzles",
        order_id: order.order_id,
        prefill: { name: user.name, email: user.email },
        handler: async (resp: {
          razorpay_order_id: string;
          razorpay_payment_id: string;
          razorpay_signature: string;
        }) => {
          await apiFetch(
            "/api/billing/razorpay/verify",
            { method: "POST", body: JSON.stringify(resp) },
            token
          );
          setNotice("Pro subscription activated!");
          loadUserAndGames(token);
        },
      });
      rzp.open();
    } catch (err) {
      setNotice((err as Error).message);
    }
  }

  async function handlePuzzleMove(orig: Key, dest: Key) {
    const currentPuzzle = puzzles[puzzleIdx];
    if (!currentPuzzle || puzzleStatus !== "playing") return;
    const moves = currentPuzzle.moves_uci.split(/\s+/).filter(Boolean);
    const expected = moves[puzzleStep];
    if (!expected) return;

    const chess = new Chess(puzzleFen);
    const promo = expected.length === 5 ? expected[4] : "q";
    const moveObj = chess.move({ from: orig, to: dest, promotion: promo });
    if (!moveObj) return;

    const playedUci = `${orig}${dest}${moveObj.promotion || ""}`;
    if (playedUci !== expected && `${orig}${dest}` !== expected.slice(0, 4)) {
      setPuzzleStatus("failed");
      if (token) {
        await apiFetch(
          `/api/puzzles/${currentPuzzle.id}/attempt`,
          {
            method: "POST",
            body: JSON.stringify({ solved: false, time_spent_ms: Date.now() - puzzleStartedAt }),
          },
          token
        );
      }
      return;
    }

    const nextStep = puzzleStep + 1;
    if (nextStep >= moves.length) {
      setPuzzleFen(chess.fen());
      setPuzzleStatus("solved");
      if (token) {
        await apiFetch(
          `/api/puzzles/${currentPuzzle.id}/attempt`,
          {
            method: "POST",
            body: JSON.stringify({ solved: true, time_spent_ms: Date.now() - puzzleStartedAt }),
          },
          token
        );
        const wRes = await apiFetch<{ weaknesses: PieceWeakness[] }>("/api/user/weaknesses", {}, token);
        setWeaknesses(wRes.weaknesses || []);
      }
      return;
    }

    // Play opponent's reply automatically
    const reply = moves[nextStep];
    chess.move({ from: reply.slice(0, 2), to: reply.slice(2, 4), promotion: reply[4] || undefined });
    setPuzzleFen(chess.fen());
    setPuzzleStep(nextStep + 1);
  }

  const currentMove = useMemo(() => {
    if (!activeGame?.moves || plyIndex === 0) return null;
    return activeGame.moves[plyIndex - 1] || null;
  }, [activeGame, plyIndex]);

  const inspectedMoveForLines = useMemo(() => {
    if (!activeGame?.moves || activeGame.moves.length === 0) return null;
    if (plyIndex === 0) return activeGame.moves[0];
    return activeGame.moves[plyIndex - 1] || null;
  }, [activeGame, plyIndex]);

  const boardFen = useMemo(() => {
    if (!activeGame?.moves || activeGame.moves.length === 0 || plyIndex === 0) {
      return activeGame?.moves?.[0]?.fen_before || START_FEN;
    }
    return activeGame.moves[plyIndex - 1]?.fen_after || START_FEN;
  }, [activeGame, plyIndex]);

  const boardArrows = useMemo(() => {
    const arrows: { uci: string; brush: "green" | "blue" | "yellow" | "red" }[] = [];
    const lines =
      plyIndex === 0 ? activeGame?.moves?.[0]?.top_lines : activeGame?.moves?.[plyIndex]?.top_lines || currentMove?.top_lines;
    if (!lines) return arrows;
    lines.slice(0, 3).forEach((ln, idx) => {
      if (ln.pv_uci?.[0]) {
        arrows.push({ uci: ln.pv_uci[0], brush: idx === 0 ? "green" : idx === 1 ? "blue" : "yellow" });
      }
    });
    return arrows;
  }, [activeGame, plyIndex, currentMove]);

  const puzzleChess = useMemo(() => new Chess(puzzleFen), [puzzleFen]);
  const currentPuzzle = puzzles[puzzleIdx] || null;

  if (!token || !user) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[#02044b] px-4">
        <div className="w-full max-w-md rounded-2xl border border-zinc-800 bg-[#161920] p-8 shadow-2xl">
          <div className="mb-6 flex items-center gap-3">
            <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-red-500/20 text-emerald-400">
              <Crown className="h-6 w-6" />
            </div>
            <div>
              <h1 className="text-xl font-bold text-white">GrandMasterIQ</h1>
              <p className="text-xs text-zinc-400">Custom Stockfish C++ Analyzer & Weakness Trainer</p>
            </div>
          </div>

          <div className="mb-6 grid grid-cols-2 gap-2 rounded-lg bg-zinc-900 p-1">
            {(["login", "register"] as const).map((m) => (
              <button
                key={m}
                onClick={() => setAuthMode(m)}
                className={`rounded-md py-2 text-sm font-medium capitalize transition ${
                  authMode === m ? "bg-emerald-600 text-white" : "text-zinc-400 hover:text-white"
                }`}
              >
                {m}
              </button>
            ))}
          </div>

          <form onSubmit={handleAuthSubmit} className="space-y-4">
            {authMode === "register" && (
              <>
                <input
                  type="text"
                  placeholder="Full Name"
                  required
                  value={authForm.name}
                  onChange={(e) => setAuthForm({ ...authForm, name: e.target.value })}
                  className="w-full rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-2.5 text-sm text-white outline-none focus:border-emerald-500"
                />
                <select
                  value={authForm.role}
                  onChange={(e) => setAuthForm({ ...authForm, role: e.target.value })}
                  className="w-full rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-2.5 text-sm text-white outline-none focus:border-emerald-500"
                >
                  <option value="user">Player Account</option>
                  <option value="owner">Owner / Business Account (First Owner Bootstrap)</option>
                </select>
              </>
            )}
            <input
              type="email"
              placeholder="Email"
              required
              value={authForm.email}
              onChange={(e) => setAuthForm({ ...authForm, email: e.target.value })}
              className="w-full rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-2.5 text-sm text-white outline-none focus:border-emerald-500"
            />
            <input
              type="password"
              placeholder="Password"
              required
              value={authForm.password}
              onChange={(e) => setAuthForm({ ...authForm, password: e.target.value })}
              className="w-full rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-2.5 text-sm text-white outline-none focus:border-emerald-500"
            />
            {authError && <p className="text-xs text-rose-400">{authError}</p>}
            <button
              type="submit"
              className="w-full rounded-lg bg-emerald-600 py-2.5 text-sm font-semibold text-white hover:bg-emerald-500"
            >
              {authMode === "login" ? "Sign In" : "Create Account"}
            </button>
          </form>
        </div>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-[#0d036270] text-zinc-100">
      {/* Top Navbar */}
      <header className="border-b border-zinc-800 bg-[#aef009]/90 backdrop-blur">
        <div className="mx-auto flex max-w-7xl items-center justify-between px-4 py-3">
          <div className="flex items-center gap-6">
            <div className="flex items-center gap-2.5">
              <Crown className="h-10 w-10 text-red-600" />
              <span className="text-lg font-bold text-black tracking-tight">Knight Analyzer</span>
            </div>
            <nav className="flex gap-1">
              <button
                onClick={() => setTab("review")}
                className={`flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-sm font-medium ${
                  tab === "review" ? "bg-black text-red-400" : "text-red-600 hover:text-black"
                }`}
              >
                <Activity className="h-4 w-4" /> Game Review
              </button>
              <button
                onClick={() => setTab("puzzles")}
                className={`flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-sm font-medium ${
                  tab === "puzzles" ? "bg-emerald-600/20 text-emerald-300" : "text-red-600 hover:text-white"
                }`}
              >
                <Puzzle className="h-4 w-4" /> Weakness & Puzzles
              </button>
              {user.role === "owner" && (
                <button
                  onClick={() => setTab("owner")}
                  className={`flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-sm font-medium ${
                    tab === "owner" ? "bg-amber-500/20 text-amber-300" : "text-red-600 hover:text-white"
                  }`}
                >
                  <BarChart3 className="h-4 w-4" /> Owner Dashboard
                </button>
              )}
            </nav>
          </div>

          <div className="flex items-center gap-3">
            <span
              className={`rounded-full px-2.5 py-0.5 text-xs font-semibold uppercase ${
                user.plan === "pro" ? "bg-black text-amber-300" : "bg-zinc-800 text-zinc-400"
              }`}
            >
              {user.plan}
            </span>
            {user.plan !== "pro" && (
              <button
                onClick={handleRazorpayUpgrade}
                className="flex items-center gap-1.5 rounded-lg bg-black px-3 py-1.5 text-xs font-bold text-red-400 hover:bg-amber-400"
              >
                <Sparkles className="h-3.5 w-3.5" /> Upgrade Pro (₹499)
              </button>
            )}
            <span className="text-xs text-black">{user.name}</span>
            <button
              onClick={() => {
                localStorage.removeItem("gm_iq_token");
                setToken(null);
                setUser(null);
              }}
              className="rounded-lg p-1.5 text-zinc-400 hover:bg-zinc-800 hover:text-white"
              title="Log out"
            >
              <LogOut className="h-4 w-4 text-black hover:text-white" />
            </button>
          </div>
        </div>
      </header>

      {notice && (
        <div className="mx-auto mt-3 max-w-7xl px-4">
          <div className="flex items-center justify-between rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-4 py-2 text-sm text-emerald-200">
            <span>{notice}</span>
            <button onClick={() => setNotice("")} className="text-xs underline">
              Dismiss
            </button>
          </div>
        </div>
      )}

      <main className="mx-auto max-w-7xl px-4 py-6">
        {/* TAB 1: GAME REVIEW */}
        {tab === "review" && (
          <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
            {/* Left Sidebar: Import & Game List */}
            <div className="space-y-4 lg:col-span-3">
              <div className="rounded-xl border border-zinc-800 bg-[#99d609] p-4">
                <h2 className="mb-3 flex items-center gap-2 text-sm font-semibold text-black">
                  <Upload className="h-4 w-4 text-emerald-400" /> Import Games
                </h2>
                <div className="mb-3 grid grid-cols-3 gap-1 rounded-lg bg-zinc-900 p-1 text-xs">
                  {(["chesscom", "lichess", "pgn"] as const).map((m) => (
                    <button
                      key={m}
                      onClick={() => setImportMode(m)}
                      className={`rounded py-1.5 font-medium ${
                        importMode === m ? "bg-zinc-700 text-white" : "text-zinc-400"
                      }`}
                    >
                      {m === "chesscom" ? "Chess.com" : m === "lichess" ? "Lichess" : "PGN"}
                    </button>
                  ))}
                </div>
                <form onSubmit={handleImport} className="space-y-2">
                  {importMode === "pgn" ? (
                    <textarea
                      rows={4}
                      placeholder="Paste PGN here..."
                      value={importInput}
                      onChange={(e) => setImportInput(e.target.value)}
                      className="w-full rounded-lg border border-zinc-700 bg-zinc-900 p-2 text-xs text-white outline-none focus:border-emerald-500"
                    />
                  ) : (
                    <input
                      type="text"
                      placeholder={importMode === "chesscom" ? "Chess.com username" : "Lichess username"}
                      value={importInput}
                      onChange={(e) => setImportInput(e.target.value)}
                      className="w-full rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-2 text-xs text-white outline-none focus:border-emerald-500"
                    />
                  )}
                  <button
                    disabled={busy}
                    type="submit"
                    className="w-full rounded-lg bg-emerald-600 py-2 text-xs font-semibold text-white hover:bg-emerald-500 disabled:opacity-50"
                  >
                    {busy ? "Importing..." : "Fetch & Save"}
                  </button>
                </form>
              </div>

              <div className="rounded-xl border border-zinc-800 bg-[#82da08] p-4">
                <h2 className="mb-3 text-sm font-semibold text-black">Your Games ({games.length})</h2>
                <div className="max-h-[420px] space-y-2 overflow-y-auto pr-1">
                  {games.map((g) => (
                    <button
                      key={g.id}
                      onClick={() => openGame(g.id)}
                      className={`w-full rounded-lg border p-2.5 text-left transition ${
                        activeGame?.id === g.id
                          ? "border-emerald-500 bg-emerald-500/10"
                          : "border-zinc-800 bg-zinc-900/60 hover:border-zinc-700"
                      }`}
                    >
                      <div className="flex items-center justify-between text-xs font-medium text-white">
                        <span className="truncate">
                          {g.white_player} vs {g.black_player}
                        </span>
                        <span className="ml-2 text-zinc-400">{g.result}</span>
                      </div>
                      <div className="mt-1 flex items-center justify-between text-[11px] text-zinc-400">
                        <span className="uppercase">{g.source}</span>
                        <span
                          className={
                            g.analysis_status === "completed"
                              ? "text-emerald-400"
                              : g.analysis_status === "processing"
                                ? "text-amber-400"
                                : "text-zinc-500"
                          }
                        >
                          {g.analysis_status === "completed"
                            ? `${Math.round(g.user_color === "white" ? g.white_accuracy : g.black_accuracy)}% Acc`
                            : g.analysis_status}
                        </span>
                      </div>
                    </button>
                  ))}
                  {games.length === 0 && (
                    <p className="text-xs text-zinc-500">Import a game from Chess.com, Lichess, or PGN to start.</p>
                  )}
                </div>
              </div>
            </div>

            {/* Center: Board + Eval Bar + Controls */}
            <div className="flex flex-col items-center lg:col-span-5">
              <div className="flex h-[480px] w-full max-w-[560px] items-stretch justify-center gap-3">
                <EvalBar
                  evalCp={currentMove ? currentMove.eval_cp_after : 20}
                  mate={currentMove ? currentMove.mate_after : null}
                  orientation={orientation}
                />
                <ChessBoardView
                  fen={boardFen}
                  orientation={orientation}
                  lastMoveUci={currentMove?.uci}
                  arrows={boardArrows}
                />
              </div>

              <div className="mt-4 flex items-center gap-2">
                <button
                  onClick={() => setPlyIndex(0)}
                  className="rounded-lg border border-zinc-700 bg-zinc-900 p-2 hover:bg-zinc-800"
                >
                  <ChevronFirst className="h-4 w-4" />
                </button>
                <button
                  onClick={() => setPlyIndex((p) => Math.max(0, p - 1))}
                  className="rounded-lg border border-zinc-700 bg-zinc-900 p-2 hover:bg-zinc-800"
                >
                  <ChevronLeft className="h-4 w-4" />
                </button>
                <button
                  onClick={() => setPlyIndex((p) => Math.min(activeGame?.moves?.length || 0, p + 1))}
                  className="rounded-lg border border-zinc-700 bg-zinc-900 p-2 hover:bg-zinc-800"
                >
                  <ChevronRight className="h-4 w-4" />
                </button>
                <button
                  onClick={() => setPlyIndex(activeGame?.moves?.length || 0)}
                  className="rounded-lg border border-zinc-700 bg-zinc-900 p-2 hover:bg-zinc-800"
                >
                  <ChevronLast className="h-4 w-4" />
                </button>
                <button
                  onClick={() => setOrientation((o) => (o === "white" ? "black" : "white"))}
                  className="ml-2 flex items-center gap-1 rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-2 text-xs hover:bg-zinc-800"
                >
                  <RotateCw className="h-3.5 w-3.5" /> Flip
                </button>
              </div>
            </div>

            {/* Right: Analysis Controls, Ratings/Accuracy, Move List & Best Lines */}
            <div className="space-y-4 lg:col-span-4">
              {activeGame ? (
                <>
                  <div className="rounded-xl border border-zinc-800 bg-[#161920] p-4">
                    <div className="flex items-center justify-between">
                      <div>
                        <h3 className="text-sm font-bold text-white">
                          {activeGame.white_player} vs {activeGame.black_player}
                        </h3>
                        <p className="text-xs text-zinc-400">
                          Status: <span className="text-emerald-400">{activeGame.analysis_status}</span>
                        </p>
                      </div>
                      <button
                        onClick={startAnalysis}
                        disabled={activeGame.analysis_status === "processing"}
                        className="flex items-center gap-1.5 rounded-lg bg-emerald-600 px-3 py-2 text-xs font-semibold text-white hover:bg-emerald-500 disabled:opacity-50"
                      >
                        {activeGame.analysis_status === "processing" ? (
                          <RefreshCw className="h-3.5 w-3.5 animate-spin" />
                        ) : (
                          <Play className="h-3.5 w-3.5" />
                        )}
                        {activeGame.analysis_status === "processing" ? "Analyzing..." : "Deep Analyze"}
                      </button>
                    </div>

                    <div className="mt-3 flex items-center justify-between text-xs text-zinc-400">
                      <label className="flex items-center gap-2">
                        Depth: <strong className="text-white">{depth}</strong>
                        <input
                          type="range"
                          min={10}
                          max={20}
                          value={depth}
                          onChange={(e) => setDepth(Number(e.target.value))}
                        />
                      </label>
                      <button
                        onClick={() => setShowCustomWeights((s) => !s)}
                        className="flex items-center gap-1 text-emerald-400 hover:underline"
                      >
                        <Sliders className="h-3.5 w-3.5" /> C++ Heuristics
                      </button>
                    </div>

                    {showCustomWeights && (
                      <div className="mt-3 space-y-2 rounded-lg border border-zinc-800 bg-zinc-900 p-3 text-xs">
                        <label className="flex items-center gap-2 font-medium text-white">
                          <input
                            type="checkbox"
                            checked={weights.enabled}
                            onChange={(e) => setWeights({ ...weights, enabled: e.target.checked })}
                          />
                          Enable Custom Stockfish C++ Evaluation Weights
                        </label>
                        <div className="grid grid-cols-2 gap-2 text-[11px]">
                          {(
                            [
                              ["pawn_bonus", "Pawn Bonus"],
                              ["knight_bonus", "Knight Bonus"],
                              ["bishop_bonus", "Bishop Bonus"],
                              ["rook_bonus", "Rook Bonus"],
                              ["queen_bonus", "Queen Bonus"],
                              ["bishop_pair_bonus", "Bishop Pair"],
                            ] as const
                          ).map(([key, label]) => (
                            <label key={key} className="flex items-center justify-between gap-1 text-zinc-300">
                              <span>{label}</span>
                              <input
                                type="number"
                                value={weights[key]}
                                onChange={(e) => setWeights({ ...weights, [key]: Number(e.target.value) })}
                                className="w-16 rounded border border-zinc-700 bg-zinc-950 px-1.5 py-0.5 text-right text-white"
                              />
                            </label>
                          ))}
                        </div>
                      </div>
                    )}
                  </div>

                  {activeGame.analysis_status === "completed" && (
                    <>
                      {/* Accuracy + Game Rating + Classifications */}
                      <div className="rounded-xl border border-zinc-800 bg-[#161920] p-4">
                        <div className="mb-3 grid grid-cols-2 gap-3 text-center">
                          <div className="rounded-lg bg-zinc-100/10 p-2.5">
                            <p className="text-[11px] text-zinc-400">White ({activeGame.white_player})</p>
                            <p className="text-xl font-bold text-white">{activeGame.white_accuracy.toFixed(1)}%</p>
                            <p className="text-xs text-emerald-400">Est. Rating: {activeGame.white_rating_est}</p>
                          </div>
                          <div className="rounded-lg bg-zinc-900 p-2.5">
                            <p className="text-[11px] text-zinc-400">Black ({activeGame.black_player})</p>
                            <p className="text-xl font-bold text-white">{activeGame.black_accuracy.toFixed(1)}%</p>
                            <p className="text-xs text-emerald-400">Est. Rating: {activeGame.black_rating_est}</p>
                          </div>
                        </div>

                        <div className="grid grid-cols-3 gap-1.5 text-[11px]">
                          {(["Brilliant", "Best", "Good", "Avg", "Inaccurate", "Blunder"] as MoveClassification[]).map(
                            (cls) => {
                              const sideCounts =
                                activeGame.user_color === "black"
                                  ? activeGame.summary_counts?.black
                                  : activeGame.summary_counts?.white;
                              return (
                                <div
                                  key={cls}
                                  className={`flex items-center justify-between rounded border px-2 py-1 ${CLASS_BADGES[cls].color}`}
                                >
                                  <span>{cls}</span>
                                  <strong>{sideCounts?.[cls] ?? 0}</strong>
                                </div>
                              );
                            }
                          )}
                        </div>
                      </div>

                      {/* Step-by-step Best & Alternative Moves */}
                      {inspectedMoveForLines && (
                        <div className="rounded-xl border border-zinc-800 bg-[#161920] p-4">
                          <div className="mb-2 flex items-center justify-between">
                            <span className="text-xs font-semibold text-white">
                              {currentMove ? `After ${currentMove.san}` : "Starting Position"} — Top Accurate Lines
                            </span>
                            {currentMove?.weakness_piece_mixture && (
                              <span className="rounded bg-rose-500/20 px-2 py-0.5 text-[10px] font-semibold text-rose-300">
                                Weakness: {currentMove.weakness_piece_mixture}
                                {currentMove.missed_mate ? " (Missed Mate)" : ""}
                              </span>
                            )}
                          </div>
                          <div className="space-y-1.5">
                            {(inspectedMoveForLines.top_lines || []).map((ln) => (
                              <div
                                key={ln.multipv}
                                className="flex items-center justify-between rounded bg-zinc-900 px-2.5 py-1.5 text-xs"
                              >
                                <span className="truncate font-mono text-zinc-200">
                                  <strong className="mr-1.5 text-emerald-400">#{ln.multipv}</strong>
                                  {(ln.pv_san || []).slice(0, 5).join(" ")}
                                </span>
                                <span className="ml-2 shrink-0 font-bold text-zinc-300">
                                  {ln.is_mate ? `M${ln.mate_in}` : `${(ln.cp / 100).toFixed(2)}`}
                                </span>
                              </div>
                            ))}
                          </div>
                        </div>
                      )}

                      {/* Move List */}
                      <div className="rounded-xl border border-zinc-800 bg-[#161920] p-4">
                        <h4 className="mb-2 text-xs font-semibold text-zinc-400">Move Breakdown</h4>
                        <div className="grid max-h-[220px] grid-cols-2 gap-1.5 overflow-y-auto pr-1 text-xs">
                          {(activeGame.moves || []).map((m) => (
                            <button
                              key={m.ply}
                              onClick={() => setPlyIndex(m.ply)}
                              className={`flex items-center justify-between rounded border px-2 py-1 text-left ${
                                plyIndex === m.ply
                                  ? "border-emerald-500 bg-emerald-500/15"
                                  : "border-zinc-800 bg-zinc-900/70 hover:border-zinc-700"
                              }`}
                            >
                              <span>
                                <span className="mr-1 text-zinc-500">
                                  {Math.ceil(m.ply / 2)}
                                  {m.side_to_move === "white" ? "." : "..."}
                                </span>
                                <strong className="text-white">{m.san}</strong>
                              </span>
                              <span className={`rounded border px-1.5 text-[10px] ${CLASS_BADGES[m.classification].color}`}>
                                {CLASS_BADGES[m.classification].label}
                              </span>
                            </button>
                          ))}
                        </div>
                      </div>
                    </>
                  )}
                </>
              ) : (
                <div className="rounded-xl border border-zinc-800 bg-[#161920] p-6 text-center text-sm text-zinc-400">
                  Select an imported game on the left to inspect its Stockfish evaluation, accuracy, and piece-mixture
                  weaknesses.
                </div>
              )}
            </div>
          </div>
        )}

        {/* TAB 2: WEAKNESS & ADAPTIVE PUZZLE TRAINER */}
        {tab === "puzzles" && (
          <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
            <div className="space-y-4 lg:col-span-5">
              <div className="rounded-xl border border-zinc-800 bg-[#161920] p-5">
                <h2 className="mb-1 flex items-center gap-2 text-base font-bold text-white">
                  <Flame className="h-5 w-5 text-rose-400" /> Your Piece-Mixture Weaknesses
                </h2>
                <p className="mb-4 text-xs text-zinc-400">
                  Automatically extracted from missed checkmates, blunders, and inaccuracies in your past games.
                </p>

                <div className="space-y-3">
                  {weaknesses.map((w) => (
                    <div key={w.piece_mixture} className="rounded-lg border border-zinc-800 bg-zinc-900 p-3">
                      <div className="flex items-center justify-between text-sm font-semibold text-white">
                        <span>{w.piece_mixture}</span>
                        <span className="text-rose-400">Score: {w.weakness_score.toFixed(1)}</span>
                      </div>
                      <div className="mt-1.5 flex flex-wrap gap-3 text-xs text-zinc-400">
                        <span>Missed Mates: {w.missed_mates}</span>
                        <span>Blunders: {w.blunders}</span>
                        <span>Inaccuracies: {w.inaccuracies}</span>
                        <span className="text-emerald-400">
                          Puzzles Solved: {w.puzzles_solved}/{w.puzzles_attempted}
                        </span>
                      </div>
                    </div>
                  ))}
                  {weaknesses.length === 0 && (
                    <p className="text-xs text-zinc-500">
                      Analyze at least one game to populate your piece-mixture weakness profile. Starter Lichess puzzles
                      are available on the right!
                    </p>
                  )}
                </div>
              </div>
            </div>

            <div className="flex flex-col items-center lg:col-span-7">
              {currentPuzzle ? (
                <div className="w-full max-w-[540px] rounded-xl border border-zinc-800 bg-[#161920] p-5">
                  <div className="mb-3 flex items-center justify-between">
                    <div>
                      <span className="rounded-full bg-emerald-500/20 px-2.5 py-0.5 text-xs font-semibold text-emerald-300">
                        {currentPuzzle.piece_mixture}
                      </span>
                      {currentPuzzle.targeted_weakness && (
                        <span className="ml-2 rounded-full bg-rose-500/20 px-2.5 py-0.5 text-xs font-semibold text-rose-300">
                          Targets Your Weakness
                        </span>
                      )}
                    </div>
                    <span className="text-xs text-zinc-400">
                      Rating: {currentPuzzle.rating} • #{currentPuzzle.lichess_puzzle_id}
                    </span>
                  </div>

                  <ChessBoardView
                    fen={puzzleFen}
                    orientation={puzzleChess.turn() === "w" ? "white" : "black"}
                    interactive={puzzleStatus === "playing"}
                    turnColor={puzzleChess.turn() === "w" ? "white" : "black"}
                    dests={toDests(puzzleChess)}
                    onUserMove={handlePuzzleMove}
                  />

                  <div className="mt-4 flex items-center justify-between">
                    <div className="text-sm font-medium">
                      {puzzleStatus === "playing" && (
                        <span className="text-zinc-300">
                          Find the best move for{" "}
                          <strong>{puzzleChess.turn() === "w" ? "White" : "Black"}</strong>
                        </span>
                      )}
                      {puzzleStatus === "solved" && (
                        <span className="flex items-center gap-1.5 text-emerald-400">
                          <Award className="h-4 w-4" /> Solved! Weakness score reduced.
                        </span>
                      )}
                      {puzzleStatus === "failed" && (
                        <span className="text-rose-400">Not quite — retry or skip to next puzzle.</span>
                      )}
                    </div>
                    <div className="flex gap-2">
                      <button
                        onClick={() => setupPuzzleBoard(currentPuzzle)}
                        className="rounded-lg border border-zinc-700 px-3 py-1.5 text-xs hover:bg-zinc-800"
                      >
                        Retry
                      </button>
                      <button
                        onClick={() => {
                          const next = (puzzleIdx + 1) % puzzles.length;
                          setPuzzleIdx(next);
                          setupPuzzleBoard(puzzles[next]);
                        }}
                        className="rounded-lg bg-emerald-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-emerald-500"
                      >
                        Next Puzzle
                      </button>
                    </div>
                  </div>
                </div>
              ) : (
                <div className="rounded-xl border border-zinc-800 bg-[#161920] p-8 text-sm text-zinc-400">
                  Loading recommended puzzles...
                </div>
              )}
            </div>
          </div>
        )}

        {/* TAB 3: OWNER / BUSINESS DASHBOARD */}
        {tab === "owner" && ownerData && (
          <div className="space-y-6">
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
              <div className="rounded-xl border border-zinc-800 bg-[#161920] p-4">
                <p className="flex items-center gap-1.5 text-xs text-zinc-400">
                  <Users className="h-4 w-4 text-emerald-400" /> Total Users
                </p>
                <p className="mt-2 text-2xl font-bold text-white">{ownerData.total_users}</p>
              </div>
              <div className="rounded-xl border border-zinc-800 bg-[#161920] p-4">
                <p className="flex items-center gap-1.5 text-xs text-zinc-400">
                  <Crown className="h-4 w-4 text-amber-400" /> Subscribed Users (Pro)
                </p>
                <p className="mt-2 text-2xl font-bold text-amber-300">{ownerData.subscribed_users}</p>
              </div>
              <div className="rounded-xl border border-zinc-800 bg-[#161920] p-4">
                <p className="text-xs text-zinc-400">Completed Game Reviews</p>
                <p className="mt-2 text-2xl font-bold text-white">{ownerData.analyzed_games}</p>
              </div>
              <div className="rounded-xl border border-zinc-800 bg-[#161920] p-4">
                <p className="text-xs text-zinc-400">Lichess Puzzle Bank</p>
                <p className="mt-2 text-2xl font-bold text-white">{ownerData.puzzle_bank_size}</p>
              </div>
            </div>

            {/* Weakness Cohort Distribution */}
            <div className="rounded-xl border border-zinc-800 bg-[#161920] p-5">
              <h3 className="mb-4 text-sm font-bold text-white">
                Player Weakness Cohorts (Automatic Puzzle Needs)
              </h3>
              <div className="space-y-3">
                {(ownerData.weakness_cohorts || []).map((c) => {
                  const pct = ownerData.total_users > 0 ? Math.round((c.player_count / ownerData.total_users) * 100) : 0;
                  return (
                    <div key={c.piece_mixture}>
                      <div className="mb-1 flex justify-between text-xs">
                        <span className="font-semibold text-white">{c.piece_mixture} Puzzles</span>
                        <span className="text-zinc-400">
                          {c.player_count} players ({pct}%) • Avg Weakness {c.avg_score}
                        </span>
                      </div>
                      <div className="h-2.5 w-full overflow-hidden rounded-full bg-zinc-800">
                        <div className="h-full bg-emerald-500" style={{ width: `${Math.max(4, pct)}%` }} />
                      </div>
                    </div>
                  );
                })}
                {(!ownerData.weakness_cohorts || ownerData.weakness_cohorts.length === 0) && (
                  <p className="text-xs text-zinc-500">No player weakness cohorts recorded yet.</p>
                )}
              </div>
            </div>

            {/* Per-Client Weakness & Auto-Puzzle Feed Table */}
            <div className="rounded-xl border border-zinc-800 bg-[#161920] p-5">
              <h3 className="mb-4 text-sm font-bold text-white">All Clients & Automatic Puzzle Assignments</h3>
              <div className="overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead className="border-b border-zinc-800 text-zinc-400">
                    <tr>
                      <th className="py-2 pr-4">Player</th>
                      <th className="py-2 pr-4">Plan</th>
                      <th className="py-2 pr-4">Games</th>
                      <th className="py-2 pr-4">Total Errors</th>
                      <th className="py-2 pr-4">Primary Weakness</th>
                      <th className="py-2">Auto-Assigned Puzzle Feed</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-zinc-800/70">
                    {(ownerData.clients || []).map((cl) => (
                      <tr key={cl.id}>
                        <td className="py-2.5 pr-4">
                          <div className="font-medium text-white">{cl.name}</div>
                          <div className="text-[11px] text-zinc-500">{cl.email}</div>
                        </td>
                        <td className="py-2.5 pr-4 uppercase">{cl.plan}</td>
                        <td className="py-2.5 pr-4">{cl.games_count}</td>
                        <td className="py-2.5 pr-4">{cl.total_errors}</td>
                        <td className="py-2.5 pr-4 font-semibold text-rose-300">{cl.primary_weakness}</td>
                        <td className="py-2.5 font-semibold text-emerald-400">{cl.auto_puzzle_feed}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        )}
      </main>
    </div>
  );
}
