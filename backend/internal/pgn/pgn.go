package pgn

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

type ParsedGame struct {
	Headers     map[string]string
	StartFEN    string
	SANMoves    []string
	UCIMoves    []string
	White       string
	Black       string
	Result      string
	TimeControl string
}

const StandardStartFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"

var headerRe = regexp.MustCompile(`^\s*\[([A-Za-z0-9_]+)\s+"([^"]*)"\]\s*$`)

// SplitPGNs splits a PGN blob containing one or more games.
func SplitPGNs(raw string) []string {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var games []string
	var cur []string
	seenMoves := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[Event ") && seenMoves && len(cur) > 0 {
			games = append(games, strings.Join(cur, "\n"))
			cur = nil
			seenMoves = false
		}
		if trimmed != "" && !strings.HasPrefix(trimmed, "[") {
			seenMoves = true
		}
		cur = append(cur, line)
	}
	if len(cur) > 0 && strings.TrimSpace(strings.Join(cur, "\n")) != "" {
		games = append(games, strings.Join(cur, "\n"))
	}
	return games
}

// ParseGame parses a single PGN string and converts all SAN moves into UCI moves.
func ParseGame(raw string) (*ParsedGame, error) {
	g := &ParsedGame{
		Headers:  make(map[string]string),
		StartFEN: StandardStartFEN,
		White:    "White",
		Black:    "Black",
		Result:   "*",
	}

	var moveText strings.Builder
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if m := headerRe.FindStringSubmatch(line); len(m) == 3 {
			g.Headers[m[1]] = m[2]
		} else {
			moveText.WriteString(line)
			moveText.WriteByte(' ')
		}
	}

	if v, ok := g.Headers["White"]; ok && v != "" {
		g.White = v
	}
	if v, ok := g.Headers["Black"]; ok && v != "" {
		g.Black = v
	}
	if v, ok := g.Headers["Result"]; ok && v != "" {
		g.Result = v
	}
	if v, ok := g.Headers["TimeControl"]; ok {
		g.TimeControl = v
	}
	if v, ok := g.Headers["FEN"]; ok && v != "" {
		g.StartFEN = v
	}

	tokens := tokenizeMoveText(moveText.String())
	b, err := NewBoardFromFEN(g.StartFEN)
	if err != nil {
		return nil, err
	}

	for _, tok := range tokens {
		if tok == "1-0" || tok == "0-1" || tok == "1/2-1/2" || tok == "*" {
			if g.Result == "*" {
				g.Result = tok
			}
			break
		}
		mv, err := b.ParseSAN(tok)
		if err != nil {
			return nil, fmt.Errorf("failed parsing move %q: %w", tok, err)
		}
		g.SANMoves = append(g.SANMoves, tok)
		g.UCIMoves = append(g.UCIMoves, mv.UCI())
		b.MakeMove(mv)
	}

	if len(g.UCIMoves) == 0 {
		return nil, fmt.Errorf("no valid moves found in PGN")
	}
	return g, nil
}

func tokenizeMoveText(txt string) []string {
	var out []string
	i := 0
	n := len(txt)
	for i < n {
		c := txt[i]
		if c == '{' {
			// Skip brace comments
			for i < n && txt[i] != '}' {
				i++
			}
			i++
			continue
		}
		if c == '(' {
			// Skip nested variations
			depth := 1
			i++
			for i < n && depth > 0 {
				if txt[i] == '(' {
					depth++
				} else if txt[i] == ')' {
					depth--
				}
				i++
			}
			continue
		}
		if c == ';' {
			for i < n && txt[i] != '\n' {
				i++
			}
			continue
		}
		if unicode.IsSpace(rune(c)) {
			i++
			continue
		}
		// Read token
		start := i
		for i < n && !unicode.IsSpace(rune(txt[i])) && txt[i] != '{' && txt[i] != '(' && txt[i] != ')' {
			i++
		}
		tok := txt[start:i]
		// Strip leading move numbers like "1." or "12..."
		if idx := strings.LastIndex(tok, "."); idx >= 0 {
			tok = tok[idx+1:]
		}
		if tok == "" || strings.HasPrefix(tok, "$") {
			continue
		}
		out = append(out, tok)
	}
	return out
}

// --- Lightweight Legal Chess Board for SAN <-> UCI & Piece Mixture Tagging ---

type Color uint8

const (
	White Color = 0
	Black Color = 1
)

type PieceType uint8

const (
	NoPiece PieceType = 0
	Pawn    PieceType = 1
	Knight  PieceType = 2
	Bishop  PieceType = 3
	Rook    PieceType = 4
	Queen   PieceType = 5
	King    PieceType = 6
)

type Piece struct {
	Color Color
	Type  PieceType
}

type Move struct {
	From     int
	To       int
	Promo    PieceType
	IsEP     bool
	IsCastle bool
}

func (m Move) UCI() string {
	s := fmt.Sprintf("%c%c%c%c", 'a'+m.From%8, '1'+m.From/8, 'a'+m.To%8, '1'+m.To/8)
	switch m.Promo {
	case Knight:
		s += "n"
	case Bishop:
		s += "b"
	case Rook:
		s += "r"
	case Queen:
		s += "q"
	}
	return s
}

func PieceName(pt PieceType) string {
	switch pt {
	case Pawn:
		return "Pawn"
	case Knight:
		return "Knight"
	case Bishop:
		return "Bishop"
	case Rook:
		return "Rook"
	case Queen:
		return "Queen"
	case King:
		return "King"
	default:
		return ""
	}
}

type Board struct {
	Sq       [64]Piece
	STM      Color
	Castling int
	EPSq     int
}

func NewBoardFromFEN(fen string) (*Board, error) {
	parts := strings.Fields(fen)
	if len(parts) < 4 {
		return nil, fmt.Errorf("invalid FEN: %s", fen)
	}
	b := &Board{EPSq: -1}
	r, f := 7, 0
	for _, ch := range parts[0] {
		switch {
		case ch == '/':
			r--
			f = 0
		case ch >= '1' && ch <= '8':
			f += int(ch - '0')
		default:
			if r < 0 || r > 7 || f < 0 || f > 7 {
				return nil, fmt.Errorf("invalid FEN placement")
			}
			col := White
			if unicode.IsLower(ch) {
				col = Black
			}
			var pt PieceType
			switch unicode.ToLower(ch) {
			case 'p':
				pt = Pawn
			case 'n':
				pt = Knight
			case 'b':
				pt = Bishop
			case 'r':
				pt = Rook
			case 'q':
				pt = Queen
			case 'k':
				pt = King
			}
			b.Sq[r*8+f] = Piece{Color: col, Type: pt}
			f++
		}
	}
	if parts[1] == "b" {
		b.STM = Black
	}
	for _, ch := range parts[2] {
		switch ch {
		case 'K':
			b.Castling |= 1
		case 'Q':
			b.Castling |= 2
		case 'k':
			b.Castling |= 4
		case 'q':
			b.Castling |= 8
		}
	}
	if parts[3] != "-" && len(parts[3]) == 2 {
		b.EPSq = int(parts[3][1]-'1')*8 + int(parts[3][0]-'a')
	}
	return b, nil
}

func (b *Board) Clone() *Board {
	cp := *b
	return &cp
}

func (b *Board) isAttackedBy(s int, by Color) bool {
	r, f := s/8, s%8
	pr := r - 1
	if by == Black {
		pr = r + 1
	}
	if pr >= 0 && pr < 8 {
		if f > 0 && b.Sq[pr*8+f-1] == (Piece{by, Pawn}) {
			return true
		}
		if f < 7 && b.Sq[pr*8+f+1] == (Piece{by, Pawn}) {
			return true
		}
	}
	kD := [8][2]int{{-2, -1}, {-2, 1}, {-1, -2}, {-1, 2}, {1, -2}, {1, 2}, {2, -1}, {2, 1}}
	for _, d := range kD {
		nr, nf := r+d[0], f+d[1]
		if nr >= 0 && nr < 8 && nf >= 0 && nf < 8 && b.Sq[nr*8+nf] == (Piece{by, Knight}) {
			return true
		}
	}
	for dr := -1; dr <= 1; dr++ {
		for df := -1; df <= 1; df++ {
			if dr == 0 && df == 0 {
				continue
			}
			nr, nf := r+dr, f+df
			if nr >= 0 && nr < 8 && nf >= 0 && nf < 8 && b.Sq[nr*8+nf] == (Piece{by, King}) {
				return true
			}
		}
	}
	oD := [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	for _, d := range oD {
		nr, nf := r+d[0], f+d[1]
		for nr >= 0 && nr < 8 && nf >= 0 && nf < 8 {
			p := b.Sq[nr*8+nf]
			if p.Type != NoPiece {
				if p.Color == by && (p.Type == Rook || p.Type == Queen) {
					return true
				}
				break
			}
			nr += d[0]
			nf += d[1]
		}
	}
	dD := [4][2]int{{1, 1}, {1, -1}, {-1, 1}, {-1, -1}}
	for _, d := range dD {
		nr, nf := r+d[0], f+d[1]
		for nr >= 0 && nr < 8 && nf >= 0 && nf < 8 {
			p := b.Sq[nr*8+nf]
			if p.Type != NoPiece {
				if p.Color == by && (p.Type == Bishop || p.Type == Queen) {
					return true
				}
				break
			}
			nr += d[0]
			nf += d[1]
		}
	}
	return false
}

func (b *Board) InCheck(c Color) bool {
	for i := 0; i < 64; i++ {
		if b.Sq[i] == (Piece{c, King}) {
			opp := Black
			if c == Black {
				opp = White
			}
			return b.isAttackedBy(i, opp)
		}
	}
	return false
}

func (b *Board) MakeMove(m Move) {
	moving := b.Sq[m.From]
	b.Sq[m.To] = moving
	b.Sq[m.From] = Piece{}
	if m.Promo != NoPiece {
		b.Sq[m.To].Type = m.Promo
	}
	if m.IsEP {
		capSq := m.To - 8
		if b.STM == Black {
			capSq = m.To + 8
		}
		b.Sq[capSq] = Piece{}
	}
	if m.IsCastle {
		switch m.To {
		case 6:
			b.Sq[5], b.Sq[7] = b.Sq[7], Piece{}
		case 2:
			b.Sq[3], b.Sq[0] = b.Sq[0], Piece{}
		case 62:
			b.Sq[61], b.Sq[63] = b.Sq[63], Piece{}
		case 58:
			b.Sq[59], b.Sq[56] = b.Sq[56], Piece{}
		}
	}
	if moving.Type == King {
		if b.STM == White {
			b.Castling &^= 3
		} else {
			b.Castling &^= 12
		}
	}
	if m.From == 0 || m.To == 0 {
		b.Castling &^= 2
	}
	if m.From == 7 || m.To == 7 {
		b.Castling &^= 1
	}
	if m.From == 56 || m.To == 56 {
		b.Castling &^= 8
	}
	if m.From == 63 || m.To == 63 {
		b.Castling &^= 4
	}
	if moving.Type == Pawn && (m.To-m.From == 16 || m.From-m.To == 16) {
		b.EPSq = (m.From + m.To) / 2
	} else {
		b.EPSq = -1
	}
	if b.STM == White {
		b.STM = Black
	} else {
		b.STM = White
	}
}

func (b *Board) LegalMoves() []Move {
	var pseudo []Move
	us := b.STM
	them := Black
	if us == Black {
		them = White
	}
	for s := 0; s < 64; s++ {
		p := b.Sq[s]
		if p.Type == NoPiece || p.Color != us {
			continue
		}
		r, f := s/8, s%8
		switch p.Type {
		case Pawn:
			dir, startR, promoR := 1, 1, 7
			if us == Black {
				dir, startR, promoR = -1, 6, 0
			}
			nr := r + dir
			if nr >= 0 && nr < 8 {
				fwd := nr*8 + f
				if b.Sq[fwd].Type == NoPiece {
					if nr == promoR {
						for _, pr := range []PieceType{Queen, Rook, Bishop, Knight} {
							pseudo = append(pseudo, Move{From: s, To: fwd, Promo: pr})
						}
					} else {
						pseudo = append(pseudo, Move{From: s, To: fwd})
						if r == startR && b.Sq[(r+2*dir)*8+f].Type == NoPiece {
							pseudo = append(pseudo, Move{From: s, To: (r+2*dir)*8 + f})
						}
					}
				}
				for _, df := range []int{-1, 1} {
					nf := f + df
					if nf < 0 || nf > 7 {
						continue
					}
					cap := nr*8 + nf
					if b.Sq[cap].Type != NoPiece && b.Sq[cap].Color == them {
						if nr == promoR {
							for _, pr := range []PieceType{Queen, Rook, Bishop, Knight} {
								pseudo = append(pseudo, Move{From: s, To: cap, Promo: pr})
							}
						} else {
							pseudo = append(pseudo, Move{From: s, To: cap})
						}
					} else if cap == b.EPSq {
						pseudo = append(pseudo, Move{From: s, To: cap, IsEP: true})
					}
				}
			}
		case Knight:
			kD := [8][2]int{{-2, -1}, {-2, 1}, {-1, -2}, {-1, 2}, {1, -2}, {1, 2}, {2, -1}, {2, 1}}
			for _, d := range kD {
				nr, nf := r+d[0], f+d[1]
				if nr >= 0 && nr < 8 && nf >= 0 && nf < 8 {
					to := nr*8 + nf
					if b.Sq[to].Type == NoPiece || b.Sq[to].Color == them {
						pseudo = append(pseudo, Move{From: s, To: to})
					}
				}
			}
		case Bishop, Rook, Queen:
			dirs := [8][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}}
			si, ei := 0, 8
			if p.Type == Bishop {
				si = 4
			} else if p.Type == Rook {
				ei = 4
			}
			for i := si; i < ei; i++ {
				nr, nf := r+dirs[i][0], f+dirs[i][1]
				for nr >= 0 && nr < 8 && nf >= 0 && nf < 8 {
					to := nr*8 + nf
					if b.Sq[to].Type == NoPiece {
						pseudo = append(pseudo, Move{From: s, To: to})
					} else {
						if b.Sq[to].Color == them {
							pseudo = append(pseudo, Move{From: s, To: to})
						}
						break
					}
					nr += dirs[i][0]
					nf += dirs[i][1]
				}
			}
		case King:
			for dr := -1; dr <= 1; dr++ {
				for df := -1; df <= 1; df++ {
					if dr == 0 && df == 0 {
						continue
					}
					nr, nf := r+dr, f+df
					if nr >= 0 && nr < 8 && nf >= 0 && nf < 8 {
						to := nr*8 + nf
						if b.Sq[to].Type == NoPiece || b.Sq[to].Color == them {
							pseudo = append(pseudo, Move{From: s, To: to})
						}
					}
				}
			}
			if us == White && s == 4 && !b.isAttackedBy(4, Black) {
				if (b.Castling&1) != 0 && b.Sq[5].Type == NoPiece && b.Sq[6].Type == NoPiece &&
					b.Sq[7] == (Piece{White, Rook}) && !b.isAttackedBy(5, Black) && !b.isAttackedBy(6, Black) {
					pseudo = append(pseudo, Move{From: 4, To: 6, IsCastle: true})
				}
				if (b.Castling&2) != 0 && b.Sq[3].Type == NoPiece && b.Sq[2].Type == NoPiece && b.Sq[1].Type == NoPiece &&
					b.Sq[0] == (Piece{White, Rook}) && !b.isAttackedBy(3, Black) && !b.isAttackedBy(2, Black) {
					pseudo = append(pseudo, Move{From: 4, To: 2, IsCastle: true})
				}
			}
			if us == Black && s == 60 && !b.isAttackedBy(60, White) {
				if (b.Castling&4) != 0 && b.Sq[61].Type == NoPiece && b.Sq[62].Type == NoPiece &&
					b.Sq[63] == (Piece{Black, Rook}) && !b.isAttackedBy(61, White) && !b.isAttackedBy(62, White) {
					pseudo = append(pseudo, Move{From: 60, To: 62, IsCastle: true})
				}
				if (b.Castling&8) != 0 && b.Sq[59].Type == NoPiece && b.Sq[58].Type == NoPiece && b.Sq[57].Type == NoPiece &&
					b.Sq[56] == (Piece{Black, Rook}) && !b.isAttackedBy(59, White) && !b.isAttackedBy(58, White) {
					pseudo = append(pseudo, Move{From: 60, To: 58, IsCastle: true})
				}
			}
		}
	}

	var legal []Move
	for _, m := range pseudo {
		cp := b.Clone()
		cp.MakeMove(m)
		if !cp.InCheck(us) {
			legal = append(legal, m)
		}
	}
	return legal
}

func (b *Board) ParseSAN(san string) (Move, error) {
	clean := strings.TrimRight(san, "+#!?")
	clean = strings.ReplaceAll(clean, "0", "O")
	legal := b.LegalMoves()

	if clean == "O-O" {
		for _, m := range legal {
			if m.IsCastle && m.To%8 == 6 {
				return m, nil
			}
		}
		return Move{}, fmt.Errorf("illegal castling O-O")
	}
	if clean == "O-O-O" {
		for _, m := range legal {
			if m.IsCastle && m.To%8 == 2 {
				return m, nil
			}
		}
		return Move{}, fmt.Errorf("illegal castling O-O-O")
	}

	var promo PieceType
	if eqIdx := strings.IndexByte(clean, '='); eqIdx >= 0 && eqIdx+1 < len(clean) {
		switch clean[eqIdx+1] {
		case 'N':
			promo = Knight
		case 'B':
			promo = Bishop
		case 'R':
			promo = Rook
		case 'Q':
			promo = Queen
		}
		clean = clean[:eqIdx]
	}

	clean = strings.ReplaceAll(clean, "x", "")
	if len(clean) < 2 {
		return Move{}, fmt.Errorf("short SAN %q", san)
	}
	toFile := int(clean[len(clean)-2] - 'a')
	toRank := int(clean[len(clean)-1] - '1')
	if toFile < 0 || toFile > 7 || toRank < 0 || toRank > 7 {
		return Move{}, fmt.Errorf("invalid target square in %q", san)
	}
	toSq := toRank*8 + toFile
	prefix := clean[:len(clean)-2]

	pt := Pawn
	if len(prefix) > 0 && prefix[0] >= 'A' && prefix[0] <= 'Z' {
		switch prefix[0] {
		case 'N':
			pt = Knight
		case 'B':
			pt = Bishop
		case 'R':
			pt = Rook
		case 'Q':
			pt = Queen
		case 'K':
			pt = King
		}
		prefix = prefix[1:]
	}

	fromFile, fromRank := -1, -1
	for i := 0; i < len(prefix); i++ {
		c := prefix[i]
		if c >= 'a' && c <= 'h' {
			fromFile = int(c - 'a')
		} else if c >= '1' && c <= '8' {
			fromRank = int(c - '1')
		}
	}

	for _, m := range legal {
		if m.To != toSq || m.Promo != promo {
			continue
		}
		if b.Sq[m.From].Type != pt {
			continue
		}
		if fromFile >= 0 && (m.From%8) != fromFile {
			continue
		}
		if fromRank >= 0 && (m.From/8) != fromRank {
			continue
		}
		return m, nil
	}
	return Move{}, fmt.Errorf("no matching legal move for %q", san)
}

// ExtractPuzzlePieceMixture matches the C++ analyzer's canonical piece-mixture signature
// so Lichess puzzles can be indexed by the exact piece combination that solves them.
func ExtractPuzzlePieceMixture(fen string, movesUCI []string) string {
	b, err := NewBoardFromFEN(fen)
	if err != nil {
		return "Pawn+King"
	}
	legal := b.LegalMoves()
	findUCI := func(u string) (Move, bool) {
		for _, m := range legal {
			if m.UCI() == u {
				return m, true
			}
		}
		return Move{}, false
	}

	// Lichess puzzles start with the opponent's setup move (index 0), then the solver moves at index 1, 3, 5...
	if len(movesUCI) > 1 {
		if m0, ok := findUCI(movesUCI[0]); ok {
			b.MakeMove(m0)
			movesUCI = movesUCI[1:]
		}
	}

	solver := b.STM
	involved := map[PieceType]bool{}
	for i := 0; i < len(movesUCI) && i < 6; i++ {
		legal = b.LegalMoves()
		m, ok := findUCI(movesUCI[i])
		if !ok {
			break
		}
		if b.STM == solver {
			involved[b.Sq[m.From].Type] = true
		}
		b.MakeMove(m)
	}

	rooksOnBoard := 0
	nonKing := 0
	remaining := map[PieceType]bool{}
	for _, p := range b.Sq {
		if p.Type != NoPiece && p.Color == solver && p.Type != King {
			nonKing++
			remaining[p.Type] = true
			if p.Type == Rook {
				rooksOnBoard++
			}
		}
	}
	if nonKing <= 4 {
		if rooksOnBoard >= 2 {
			return "Rook+Rook"
		}
		if len(remaining) == 1 && remaining[Pawn] {
			return "Pawn+King"
		}
	}

	var combo []PieceType
	for _, pt := range []PieceType{Queen, Rook, Bishop, Knight, Pawn} {
		if involved[pt] {
			combo = append(combo, pt)
		}
	}
	if len(combo) == 1 && involved[King] {
		combo = append(combo, King)
	}
	if len(combo) == 1 {
		for _, pt := range []PieceType{Queen, Rook, Bishop, Knight, Pawn, King} {
			if pt != combo[0] && (remaining[pt] || pt == King) {
				combo = append(combo, pt)
				break
			}
		}
	}
	if len(combo) == 0 {
		return "Pawn+King"
	}
	if len(combo) == 1 {
		return PieceName(combo[0])
	}
	if len(combo) > 3 {
		combo = combo[:3]
	}
	names := make([]string, len(combo))
	for i, pt := range combo {
		names[i] = PieceName(pt)
	}
	return strings.Join(names, "+")
}
