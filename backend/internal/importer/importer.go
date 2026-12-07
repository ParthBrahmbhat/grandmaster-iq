package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type ImportedGame struct {
	ExternalID  string
	PGN         string
	TimeControl string
	PlayedAt    *time.Time
}

var httpClient = &http.Client{Timeout: 20 * time.Second}

// FetchChessComGames fetches recent games from Chess.com's public archives API.
func FetchChessComGames(ctx context.Context, username string, limit int) ([]ImportedGame, error) {
	u := strings.ToLower(strings.TrimSpace(username))
	archURL := fmt.Sprintf("https://api.chess.com/pub/player/%s/games/archives", u)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, archURL, nil)
	req.Header.Set("User-Agent", "ChessAnalyzerSaaS/1.0 (contact@chessanalyzer.local)")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("chess.com archives returned status %d", resp.StatusCode)
	}

	var arch struct {
		Archives []string `json:"archives"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&arch); err != nil {
		return nil, err
	}
	if len(arch.Archives) == 0 {
		return nil, fmt.Errorf("no archives found for chess.com user %q", username)
	}

	var out []ImportedGame
	for i := len(arch.Archives) - 1; i >= 0 && len(out) < limit; i-- {
		gReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, arch.Archives[i], nil)
		gReq.Header.Set("User-Agent", "ChessAnalyzerSaaS/1.0 (contact@chessanalyzer.local)")
		gResp, err := httpClient.Do(gReq)
		if err != nil {
			return nil, err
		}
		var payload struct {
			Games []struct {
				URL         string `json:"url"`
				PGN         string `json:"pgn"`
				TimeControl string `json:"time_control"`
				EndTime     int64  `json:"end_time"`
				Rules       string `json:"rules"`
			} `json:"games"`
		}
		err = json.NewDecoder(gResp.Body).Decode(&payload)
		gResp.Body.Close()
		if err != nil {
			return nil, err
		}

		for j := len(payload.Games) - 1; j >= 0 && len(out) < limit; j-- {
			g := payload.Games[j]
			if g.Rules != "chess" || strings.TrimSpace(g.PGN) == "" {
				continue
			}
			var ts *time.Time
			if g.EndTime > 0 {
				t := time.Unix(g.EndTime, 0).UTC()
				ts = &t
			}
			out = append(out, ImportedGame{
				ExternalID:  g.URL,
				PGN:         g.PGN,
				TimeControl: g.TimeControl,
				PlayedAt:    ts,
			})
		}
	}
	return out, nil
}

// FetchLichessGames fetches recent standard games from Lichess's public NDJSON/PGN API.
func FetchLichessGames(ctx context.Context, username string, limit int) ([]ImportedGame, error) {
	u := strings.TrimSpace(username)
	url := fmt.Sprintf("https://lichess.org/api/games/user/%s?max=%d&pgnInJson=true&perfType=blitz,rapid,classical,bullet", u, limit)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Accept", "application/x-ndjson")
	req.Header.Set("User-Agent", "ChessAnalyzerSaaS/1.0")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("lichess API returned status %d", resp.StatusCode)
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var out []ImportedGame
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var item struct {
			ID        string `json:"id"`
			Variant   string `json:"variant"`
			Speed     string `json:"speed"`
			CreatedAt int64  `json:"createdAt"`
			PGN       string `json:"pgn"`
		}
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			continue
		}
		if item.Variant != "standard" || strings.TrimSpace(item.PGN) == "" {
			continue
		}
		var ts *time.Time
		if item.CreatedAt > 0 {
			t := time.UnixMilli(item.CreatedAt).UTC()
			ts = &t
		}
		out = append(out, ImportedGame{
			ExternalID:  "https://lichess.org/" + item.ID,
			PGN:         item.PGN,
			TimeControl: item.Speed,
			PlayedAt:    ts,
		})
	}
	return out, nil
}
