// Bulk Lichess Open Puzzle CSV importer
// Usage: go run ./cmd/import-puzzles --csv path/to/lichess_db_puzzle.csv --limit 50000
package main

import (
	"context"
	"encoding/csv"
	"flag"
	"io"
	"log"
	"os"
	"strconv"
	"strings"

	"chess-analyzer-api/internal/config"
	"chess-analyzer-api/internal/db"
	"chess-analyzer-api/internal/pgn"
)

func main() {
	csvPath := flag.String("csv", "", "Path to lichess_db_puzzle.csv")
	limit := flag.Int("limit", 25000, "Max puzzles to import")
	flag.Parse()

	if *csvPath == "" {
		log.Fatal("--csv path is required (download from https://database.lichess.org/#puzzles)")
	}

	cfg := config.Load()
	ctx := context.Background()
	pool, err := db.ConnectAndMigrate(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db connect failed: %v", err)
	}
	defer pool.Close()

	f, err := os.Open(*csvPath)
	if err != nil {
		log.Fatalf("open csv: %v", err)
	}
	defer f.Close()

	reader := csv.NewReader(f)
	imported := 0
	for imported < *limit {
		rec, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(rec) < 8 {
			continue
		}
		if rec[0] == "PuzzleId" {
			continue // skip header if present
		}
		puzzleID := rec[0]
		fen := rec[1]
		movesStr := rec[2]
		rating, err := strconv.Atoi(rec[3])
		if err != nil {
			rating = 1500
		}
		themes := strings.Fields(rec[7])
		movesUCI := strings.Fields(movesStr)
		mixture := pgn.ExtractPuzzlePieceMixture(fen, movesUCI)

		_, err = pool.Exec(ctx, `
			INSERT INTO puzzles (lichess_puzzle_id, fen, moves_uci, rating, themes, piece_mixture)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (lichess_puzzle_id) DO UPDATE SET
				piece_mixture = EXCLUDED.piece_mixture,
				themes = EXCLUDED.themes,
				rating = EXCLUDED.rating`,
			puzzleID, fen, movesStr, rating, themes, mixture)
		if err == nil {
			imported++
			if imported%1000 == 0 {
				log.Printf("Imported %d puzzles...", imported)
			}
		}
	}
	log.Printf("Done! Imported %d Lichess puzzles tagged by piece mixture.", imported)
}
