# GrandmasterIQ — Chess Game Analyzer, Adaptive Puzzle Trainer & Owner SaaS

A full-stack Chess.com Game Review alternative with a customized server-side **Stockfish (GPLv3 C++)** engine, **Go** REST API, **PostgreSQL** persistence, **Razorpay** subscriptions, **Lichess** open puzzle integration, and a **Next.js / React + TypeScript + Tailwind + Chessground** frontend.

---

## Architecture Overview

```text
Next.js Frontend (React + TypeScript + Tailwind + Chessground + chess.js)
   │
   ├── User-Side App
   │     ├── Import games (Chess.com API, Lichess API, PGN)
   │     ├── Game Review (Accuracy %, Game Rating, Brilliant/Best/Good/Avg/Inaccurate/Blunder, Top 3 lines)
   │     ├── Custom Stockfish C++ Heuristic Weights drawer
   │     └── Weakness & Adaptive Lichess Puzzle Trainer (Piece-Mixture matching)
   │
   ├── Owner / Business-Side Dashboard
   │     ├── Total Users & Pro Subscribed Users (Razorpay)
   │     ├── Player Weakness Cohorts (e.g. Rook+Rook, Pawn+King, Queen+Bishop)
   │     └── Per-Client Weakness & Automatic Puzzle Feed Table
   │
   └── Go API (backend/) ──> PostgreSQL (database/migrations/001_init.sql)
          │
          └── C++ Analyzer Worker (engine/bin/analyzer.exe)
                 └── Customized Stockfish C++ (engine/stockfish/src -> engine/bin/stockfish.exe)
```

---

## Where to Inspect & Modify Stockfish C++ Code

We cloned Stockfish's C++ source directly into `engine/stockfish/src/` and added custom heuristic evaluation hooks so you can experiment with piece values and positional bonuses:

1. **`engine/stockfish/src/evaluate.h`**: Defines `Eval::CustomEvalConfig` (`enabled`, `pawnBonus`, `knightBonus`, `bishopBonus`, `rookBonus`, `queenBonus`, `bishopPairBonus`).
2. **`engine/stockfish/src/evaluate.cpp`**: Implements `custom_heuristic_delta(pos)` and adds it inside `scale_evaluation(nnue, pos)` on top of Stockfish's NNUE score.
3. **`engine/stockfish/src/engine.cpp`**: Registers UCI options `CustomEvalEnabled`, `CustomPawnBonus`, `CustomKnightBonus`, `CustomBishopBonus`, `CustomRookBonus`, `CustomQueenBonus`, and `CustomBishopPairBonus`.
4. **`engine/analyzer/main.cpp` & `engine/analyzer/chess_board.hpp`**: Our C++20 analyzer worker that spawns `stockfish.exe` over UCI, computes Win% / Expected Points, classifies moves (`Brilliant`, `Best`, `Good`, `Avg`, `Inaccurate`, `Blunder`), estimates Accuracy & Game Rating, and extracts the **participating piece mixture** (`Queen+Bishop`, `Rook+Rook`, `Pawn+King`, etc.) whenever a player misses a mate, blunders, or plays an inaccuracy.

### Rebuilding C++ Binaries (Windows MinGW-W64 `g++`)
```powershell
# Rebuild customized Stockfish
powershell -ExecutionPolicy Bypass -File engine/build_stockfish.ps1

# Rebuild C++ analyzer worker
g++ -std=c++20 -O3 -Wall -Wextra -static engine/analyzer/main.cpp -o engine/bin/analyzer.exe
```

---

## Setup & Running Locally

### 1. Prerequisites
- **C++ (`g++`)**: Already installed & compiled (`engine/bin/stockfish.exe` and `engine/bin/analyzer.exe` are ready).
- **Node.js (v20+)**: Already installed & `frontend/` dependencies are installed and built.
- **PostgreSQL**: Installed at `C:\Program Files\PostgreSQL`. Create a database named `chess_analyzer`:
  ```sql
  CREATE DATABASE chess_analyzer;
  ```
- **Go (1.22+)**: Install Go if not already on PATH (`winget install GoLang.Go` or from https://go.dev/dl/).

### 2. Configure & Run Go Backend
```powershell
cd backend
copy .env.example .env
# Edit .env with your PostgreSQL password and Razorpay test keys
go mod tidy
go run ./cmd/server
```
On startup, the Go server automatically applies `database/migrations/001_init.sql` and seeds starter puzzles across key piece mixtures.

### 3. (Optional) Bulk-Import Lichess Open Puzzle Database
Download `lichess_db_puzzle.csv.zst` from https://database.lichess.org/#puzzles, decompress it, and run:
```powershell
cd backend
go run ./cmd/import-puzzles --csv path\to\lichess_db_puzzle.csv --limit 50000
```
Each puzzle is automatically tagged with its solution's participating `piece_mixture` (`Queen+Bishop`, `Rook+Rook`, `Pawn+King`, etc.).

### 4. Run Next.js Frontend
```powershell
cd frontend
npm.cmd run dev
```
Open `http://localhost:3000`:
- Register the **first** account with role **Owner / Business Account** to access the Owner Dashboard tab (subsequent registrations default to Player accounts).
- Import games via **Chess.com username**, **Lichess username**, or **PGN**.
- Click **Deep Analyze** (optionally enable **C++ Heuristics** to test your custom Stockfish weights).
- Switch to **Weakness & Puzzles** to train on puzzles automatically matched to your weak piece mixtures.
