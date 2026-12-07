#pragma once

#include <algorithm>
#include <array>
#include <cctype>
#include <cmath>
#include <optional>
#include <set>
#include <sstream>
#include <string>
#include <vector>

namespace analyzer {

enum Color { WHITE = 0, BLACK = 1 };
enum PieceType { NONE = 0, PAWN = 1, KNIGHT = 2, BISHOP = 3, ROOK = 4, QUEEN = 5, KING = 6 };

struct Piece {
    Color color = WHITE;
    PieceType type = NONE;
    bool empty() const { return type == NONE; }
};

struct Move {
    int from = -1; // 0..63 (a1=0 .. h8=63)
    int to = -1;
    PieceType promo = NONE;
    bool is_ep = false;
    bool is_castle = false;

    std::string to_uci() const {
        if (from < 0 || to < 0) return "";
        std::string s;
        s += char('a' + (from % 8));
        s += char('1' + (from / 8));
        s += char('a' + (to % 8));
        s += char('1' + (to / 8));
        if (promo != NONE) {
            const char pchars[] = {' ', ' ', 'n', 'b', 'r', 'q', ' '};
            s += pchars[promo];
        }
        return s;
    }
};

inline std::string piece_type_name(PieceType pt) {
    switch (pt) {
        case PAWN: return "Pawn";
        case KNIGHT: return "Knight";
        case BISHOP: return "Bishop";
        case ROOK: return "Rook";
        case QUEEN: return "Queen";
        case KING: return "King";
        default: return "";
    }
}

inline int piece_cp_value(PieceType pt) {
    switch (pt) {
        case PAWN: return 100;
        case KNIGHT: return 320;
        case BISHOP: return 330;
        case ROOK: return 500;
        case QUEEN: return 900;
        default: return 0;
    }
}

class Board {
public:
    std::array<Piece, 64> sq{};
    Color stm = WHITE;
    int castling = 0; // bitmask: 1=WK, 2=WQ, 4=BK, 8=BQ
    int ep_sq = -1;
    int halfmove = 0;
    int fullmove = 1;

    Board() { set_startpos(); }

    void set_startpos() {
        set_fen("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1");
    }

    bool set_fen(const std::string& fen) {
        sq.fill(Piece{});
        std::istringstream iss(fen);
        std::string placement, turn, cast, ep;
        if (!(iss >> placement >> turn >> cast >> ep)) return false;
        halfmove = 0;
        fullmove = 1;
        iss >> halfmove >> fullmove;

        int r = 7, f = 0;
        for (char c : placement) {
            if (c == '/') {
                --r;
                f = 0;
            } else if (std::isdigit(static_cast<unsigned char>(c))) {
                f += (c - '0');
            } else {
                if (r < 0 || r > 7 || f < 0 || f > 7) return false;
                Color col = std::isupper(static_cast<unsigned char>(c)) ? WHITE : BLACK;
                char lc = static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
                PieceType pt = NONE;
                if (lc == 'p') pt = PAWN;
                else if (lc == 'n') pt = KNIGHT;
                else if (lc == 'b') pt = BISHOP;
                else if (lc == 'r') pt = ROOK;
                else if (lc == 'q') pt = QUEEN;
                else if (lc == 'k') pt = KING;
                sq[r * 8 + f] = Piece{col, pt};
                ++f;
            }
        }

        stm = (turn == "b") ? BLACK : WHITE;
        castling = 0;
        for (char c : cast) {
            if (c == 'K') castling |= 1;
            else if (c == 'Q') castling |= 2;
            else if (c == 'k') castling |= 4;
            else if (c == 'q') castling |= 8;
        }

        if (ep != "-" && ep.size() == 2) {
            ep_sq = (ep[1] - '1') * 8 + (ep[0] - 'a');
        } else {
            ep_sq = -1;
        }
        return true;
    }

    std::string to_fen() const {
        std::string out;
        for (int r = 7; r >= 0; --r) {
            int empty = 0;
            for (int f = 0; f < 8; ++f) {
                const Piece& p = sq[r * 8 + f];
                if (p.empty()) {
                    ++empty;
                } else {
                    if (empty > 0) {
                        out += std::to_string(empty);
                        empty = 0;
                    }
                    const char map[] = {' ', 'p', 'n', 'b', 'r', 'q', 'k'};
                    char c = map[p.type];
                    if (p.color == WHITE) c = static_cast<char>(std::toupper(static_cast<unsigned char>(c)));
                    out += c;
                }
            }
            if (empty > 0) out += std::to_string(empty);
            if (r > 0) out += '/';
        }
        out += (stm == WHITE) ? " w " : " b ";
        std::string cast;
        if (castling & 1) cast += 'K';
        if (castling & 2) cast += 'Q';
        if (castling & 4) cast += 'k';
        if (castling & 8) cast += 'q';
        out += cast.empty() ? "-" : cast;
        out += ' ';
        if (ep_sq >= 0) {
            out += char('a' + (ep_sq % 8));
            out += char('1' + (ep_sq / 8));
        } else {
            out += '-';
        }
        out += ' ' + std::to_string(halfmove) + ' ' + std::to_string(fullmove);
        return out;
    }

    int material_diff(Color perspective) const {
        int score = 0;
        for (const auto& p : sq) {
            if (p.empty() || p.type == KING) continue;
            int v = piece_cp_value(p.type);
            score += (p.color == perspective) ? v : -v;
        }
        return score;
    }

    int find_king(Color c) const {
        for (int i = 0; i < 64; ++i) {
            if (sq[i].type == KING && sq[i].color == c) return i;
        }
        return -1;
    }

    bool is_attacked_by(int s, Color by) const {
        int r = s / 8, f = s % 8;

        // Pawns
        int pr = (by == WHITE) ? r - 1 : r + 1;
        if (pr >= 0 && pr < 8) {
            if (f > 0 && sq[pr * 8 + (f - 1)].color == by && sq[pr * 8 + (f - 1)].type == PAWN) return true;
            if (f < 7 && sq[pr * 8 + (f + 1)].color == by && sq[pr * 8 + (f + 1)].type == PAWN) return true;
        }

        // Knights
        static const int kd[8][2] = {{-2,-1},{-2,1},{-1,-2},{-1,2},{1,-2},{1,2},{2,-1},{2,1}};
        for (auto& d : kd) {
            int nr = r + d[0], nf = f + d[1];
            if (nr >= 0 && nr < 8 && nf >= 0 && nf < 8) {
                const auto& p = sq[nr * 8 + nf];
                if (p.color == by && p.type == KNIGHT) return true;
            }
        }

        // King
        for (int dr = -1; dr <= 1; ++dr) {
            for (int df = -1; df <= 1; ++df) {
                if (dr == 0 && df == 0) continue;
                int nr = r + dr, nf = f + df;
                if (nr >= 0 && nr < 8 && nf >= 0 && nf < 8) {
                    const auto& p = sq[nr * 8 + nf];
                    if (p.color == by && p.type == KING) return true;
                }
            }
        }

        // Orthogonal (Rook / Queen)
        static const int od[4][2] = {{1,0},{-1,0},{0,1},{0,-1}};
        for (auto& d : od) {
            int nr = r + d[0], nf = f + d[1];
            while (nr >= 0 && nr < 8 && nf >= 0 && nf < 8) {
                const auto& p = sq[nr * 8 + nf];
                if (!p.empty()) {
                    if (p.color == by && (p.type == ROOK || p.type == QUEEN)) return true;
                    break;
                }
                nr += d[0]; nf += d[1];
            }
        }

        // Diagonal (Bishop / Queen)
        static const int dd[4][2] = {{1,1},{1,-1},{-1,1},{-1,-1}};
        for (auto& d : dd) {
            int nr = r + d[0], nf = f + d[1];
            while (nr >= 0 && nr < 8 && nf >= 0 && nf < 8) {
                const auto& p = sq[nr * 8 + nf];
                if (!p.empty()) {
                    if (p.color == by && (p.type == BISHOP || p.type == QUEEN)) return true;
                    break;
                }
                nr += d[0]; nf += d[1];
            }
        }
        return false;
    }

    bool in_check(Color c) const {
        int ks = find_king(c);
        if (ks < 0) return false;
        return is_attacked_by(ks, c == WHITE ? BLACK : WHITE);
    }

    void make_move_unchecked(const Move& m) {
        Piece moving = sq[m.from];
        Piece target = sq[m.to];
        bool reset_hm = (moving.type == PAWN || !target.empty() || m.is_ep);

        sq[m.to] = moving;
        sq[m.from] = Piece{};

        if (m.promo != NONE) {
            sq[m.to].type = m.promo;
        }
        if (m.is_ep) {
            int cap_sq = (stm == WHITE) ? (m.to - 8) : (m.to + 8);
            sq[cap_sq] = Piece{};
        }
        if (m.is_castle) {
            if (m.to == 6) { sq[5] = sq[7]; sq[7] = Piece{}; }
            else if (m.to == 2) { sq[3] = sq[0]; sq[0] = Piece{}; }
            else if (m.to == 62) { sq[61] = sq[63]; sq[63] = Piece{}; }
            else if (m.to == 58) { sq[59] = sq[56]; sq[56] = Piece{}; }
        }

        // Update castling rights
        if (moving.type == KING) {
            if (stm == WHITE) castling &= ~(1 | 2);
            else castling &= ~(4 | 8);
        }
        if (m.from == 0 || m.to == 0) castling &= ~2;
        if (m.from == 7 || m.to == 7) castling &= ~1;
        if (m.from == 56 || m.to == 56) castling &= ~8;
        if (m.from == 63 || m.to == 63) castling &= ~4;

        // En passant square
        if (moving.type == PAWN && std::abs(m.to - m.from) == 16) {
            ep_sq = (m.from + m.to) / 2;
        } else {
            ep_sq = -1;
        }

        halfmove = reset_hm ? 0 : (halfmove + 1);
        if (stm == BLACK) ++fullmove;
        stm = (stm == WHITE) ? BLACK : WHITE;
    }

    std::vector<Move> generate_legal_moves() const {
        std::vector<Move> pseudo;
        Color us = stm;
        Color them = (us == WHITE) ? BLACK : WHITE;

        for (int s = 0; s < 64; ++s) {
            const Piece& p = sq[s];
            if (p.empty() || p.color != us) continue;
            int r = s / 8, f = s % 8;

            if (p.type == PAWN) {
                int dir = (us == WHITE) ? 1 : -1;
                int start_r = (us == WHITE) ? 1 : 6;
                int promo_r = (us == WHITE) ? 7 : 0;

                int nr = r + dir;
                if (nr >= 0 && nr < 8) {
                    int fwd = nr * 8 + f;
                    if (sq[fwd].empty()) {
                        if (nr == promo_r) {
                            for (PieceType pr : {QUEEN, ROOK, BISHOP, KNIGHT})
                                pseudo.push_back(Move{s, fwd, pr});
                        } else {
                            pseudo.push_back(Move{s, fwd});
                            if (r == start_r) {
                                int fwd2 = (r + 2 * dir) * 8 + f;
                                if (sq[fwd2].empty()) pseudo.push_back(Move{s, fwd2});
                            }
                        }
                    }
                    for (int df : {-1, 1}) {
                        int nf = f + df;
                        if (nf < 0 || nf > 7) continue;
                        int cap = nr * 8 + nf;
                        if (!sq[cap].empty() && sq[cap].color == them) {
                            if (nr == promo_r) {
                                for (PieceType pr : {QUEEN, ROOK, BISHOP, KNIGHT})
                                    pseudo.push_back(Move{s, cap, pr});
                            } else {
                                pseudo.push_back(Move{s, cap});
                            }
                        } else if (cap == ep_sq) {
                            pseudo.push_back(Move{s, cap, NONE, true, false});
                        }
                    }
                }
            } else if (p.type == KNIGHT) {
                static const int kd[8][2] = {{-2,-1},{-2,1},{-1,-2},{-1,2},{1,-2},{1,2},{2,-1},{2,1}};
                for (auto& d : kd) {
                    int nr = r + d[0], nf = f + d[1];
                    if (nr < 0 || nr >= 8 || nf < 0 || nf >= 8) continue;
                    int to = nr * 8 + nf;
                    if (sq[to].empty() || sq[to].color == them) pseudo.push_back(Move{s, to});
                }
            } else if (p.type == BISHOP || p.type == ROOK || p.type == QUEEN) {
                static const int dirs[8][2] = {{1,0},{-1,0},{0,1},{0,-1},{1,1},{1,-1},{-1,1},{-1,-1}};
                int start_i = (p.type == BISHOP) ? 4 : 0;
                int end_i = (p.type == ROOK) ? 4 : 8;
                for (int i = start_i; i < end_i; ++i) {
                    int nr = r + dirs[i][0], nf = f + dirs[i][1];
                    while (nr >= 0 && nr < 8 && nf >= 0 && nf < 8) {
                        int to = nr * 8 + nf;
                        if (sq[to].empty()) {
                            pseudo.push_back(Move{s, to});
                        } else {
                            if (sq[to].color == them) pseudo.push_back(Move{s, to});
                            break;
                        }
                        nr += dirs[i][0]; nf += dirs[i][1];
                    }
                }
            } else if (p.type == KING) {
                for (int dr = -1; dr <= 1; ++dr) {
                    for (int df = -1; df <= 1; ++df) {
                        if (dr == 0 && df == 0) continue;
                        int nr = r + dr, nf = f + df;
                        if (nr < 0 || nr >= 8 || nf < 0 || nf >= 8) continue;
                        int to = nr * 8 + nf;
                        if (sq[to].empty() || sq[to].color == them) pseudo.push_back(Move{s, to});
                    }
                }
                if (us == WHITE && s == 4 && !is_attacked_by(4, BLACK)) {
                    if ((castling & 1) && sq[5].empty() && sq[6].empty() &&
                        sq[7].type == ROOK && sq[7].color == WHITE &&
                        !is_attacked_by(5, BLACK) && !is_attacked_by(6, BLACK)) {
                        pseudo.push_back(Move{4, 6, NONE, false, true});
                    }
                    if ((castling & 2) && sq[3].empty() && sq[2].empty() && sq[1].empty() &&
                        sq[0].type == ROOK && sq[0].color == WHITE &&
                        !is_attacked_by(3, BLACK) && !is_attacked_by(2, BLACK)) {
                        pseudo.push_back(Move{4, 2, NONE, false, true});
                    }
                }
                if (us == BLACK && s == 60 && !is_attacked_by(60, WHITE)) {
                    if ((castling & 4) && sq[61].empty() && sq[62].empty() &&
                        sq[63].type == ROOK && sq[63].color == BLACK &&
                        !is_attacked_by(61, WHITE) && !is_attacked_by(62, WHITE)) {
                        pseudo.push_back(Move{60, 62, NONE, false, true});
                    }
                    if ((castling & 8) && sq[59].empty() && sq[58].empty() && sq[57].empty() &&
                        sq[56].type == ROOK && sq[56].color == BLACK &&
                        !is_attacked_by(59, WHITE) && !is_attacked_by(58, WHITE)) {
                        pseudo.push_back(Move{60, 58, NONE, false, true});
                    }
                }
            }
        }

        std::vector<Move> legal;
        for (const auto& m : pseudo) {
            Board copy = *this;
            copy.make_move_unchecked(m);
            if (!copy.in_check(us)) legal.push_back(m);
        }
        return legal;
    }

    std::optional<Move> find_uci_move(const std::string& uci) const {
        for (const auto& m : generate_legal_moves()) {
            if (m.to_uci() == uci) return m;
        }
        return std::nullopt;
    }

    std::string move_to_san(const Move& m) const {
        if (m.is_castle) {
            Board after = *this;
            after.make_move_unchecked(m);
            std::string s = (m.to % 8 == 6) ? "O-O" : "O-O-O";
            if (after.in_check(after.stm)) {
                s += after.generate_legal_moves().empty() ? "#" : "+";
            }
            return s;
        }

        Piece p = sq[m.from];
        bool is_capture = (!sq[m.to].empty() || m.is_ep);
        std::string san;

        if (p.type == PAWN) {
            if (is_capture) {
                san += char('a' + (m.from % 8));
                san += 'x';
            }
            san += char('a' + (m.to % 8));
            san += char('1' + (m.to / 8));
            if (m.promo != NONE) {
                const char pch[] = {' ', ' ', 'N', 'B', 'R', 'Q', ' '};
                san += '=';
                san += pch[m.promo];
            }
        } else {
            const char pch[] = {' ', ' ', 'N', 'B', 'R', 'Q', 'K'};
            san += pch[p.type];
            bool need_file = false, need_rank = false, need_disambig = false;
            for (const auto& other : generate_legal_moves()) {
                if (other.from == m.from || other.to != m.to) continue;
                if (sq[other.from].type == p.type) {
                    need_disambig = true;
                    if ((other.from % 8) == (m.from % 8)) need_rank = true;
                    if ((other.from / 8) == (m.from / 8)) need_file = true;
                }
            }
            if (need_disambig) {
                if (!need_file && !need_rank) need_file = true;
                if (need_file) san += char('a' + (m.from % 8));
                if (need_rank) san += char('1' + (m.from / 8));
            }
            if (is_capture) san += 'x';
            san += char('a' + (m.to % 8));
            san += char('1' + (m.to / 8));
        }

        Board after = *this;
        after.make_move_unchecked(m);
        if (after.in_check(after.stm)) {
            san += after.generate_legal_moves().empty() ? "#" : "+";
        }
        return san;
    }

    // Extracts canonical piece-mixture signature from a PV sequence starting at this board.
    // Focuses on the moving player's pieces that participate in the missed best/mating line.
    std::string extract_piece_mixture(const std::vector<std::string>& pv_uci) const {
        Board sim = *this;
        Color attacker = stm;
        std::set<PieceType> involved;
        int rook_moves = 0;

        size_t limit = std::min<size_t>(pv_uci.size(), 6);
        for (size_t i = 0; i < limit; ++i) {
            auto opt_m = sim.find_uci_move(pv_uci[i]);
            if (!opt_m) break;
            if (sim.stm == attacker) {
                PieceType pt = sim.sq[opt_m->from].type;
                if (pt != NONE) {
                    involved.insert(pt);
                    if (pt == ROOK) ++rook_moves;
                }
            }
            sim.make_move_unchecked(*opt_m);
        }

        // Check for Rook+Rook endgame or two rooks of attacker remaining on board
        int rooks_on_board = 0;
        int non_king_pieces = 0;
        std::set<PieceType> remaining_types;
        for (const auto& p : sq) {
            if (!p.empty() && p.color == attacker && p.type != KING) {
                ++non_king_pieces;
                remaining_types.insert(p.type);
                if (p.type == ROOK) ++rooks_on_board;
            }
        }

        // If pure endgame (few non-king pieces left), include Pawn+King / Rook+Rook signature
        if (non_king_pieces <= 4) {
            if (rooks_on_board >= 2 || (rooks_on_board == 1 && involved.count(ROOK) &&
                std::count_if(sq.begin(), sq.end(), [](const Piece& p){ return p.type == ROOK; }) >= 2)) {
                return "Rook+Rook";
            }
            if (remaining_types.size() == 1 && remaining_types.count(PAWN)) {
                return "Pawn+King";
            }
        }

        // Build canonical sorted combination from involved pieces (excluding King unless King+Pawn)
        std::vector<PieceType> combo;
        for (PieceType pt : {QUEEN, ROOK, BISHOP, KNIGHT, PAWN}) {
            if (involved.count(pt)) combo.push_back(pt);
        }
        if (combo.size() == 1 && involved.count(KING)) {
            combo.push_back(KING);
        }
        // If only 1 piece moved in a short line, pair it with the second most active remaining piece
        if (combo.size() == 1) {
            for (PieceType pt : {QUEEN, ROOK, BISHOP, KNIGHT, PAWN, KING}) {
                if (pt != combo[0] && (remaining_types.count(pt) || pt == KING)) {
                    combo.push_back(pt);
                    break;
                }
            }
        }

        if (combo.empty()) return "Pawn+King";
        if (combo.size() == 1) return piece_type_name(combo[0]);

        // Keep top 2-3 participating pieces for crisp cohort grouping (e.g. Queen+Bishop, Rook+Knight)
        std::string res;
        size_t max_parts = std::min<size_t>(combo.size(), 3);
        for (size_t i = 0; i < max_parts; ++i) {
            if (i > 0) res += "+";
            res += piece_type_name(combo[i]);
        }
        return res;
    }
};

}  // namespace analyzer
