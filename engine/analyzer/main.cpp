// Chess_Analyzer C++ Engine Worker (analyzer.exe)
// Spawns our customized Stockfish binary over UCI, evaluates every ply with MultiPV,
// computes Chess.com-style Win% / Expected Points, Accuracy, Estimated Game Rating,
// classifies moves (Brilliant, Best, Good, Avg, Inaccurate, Blunder),
// and extracts participating piece-mixture weaknesses for missed mates/tactics/blunders.

#include "chess_board.hpp"

#include <algorithm>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <iostream>
#include <map>
#include <sstream>
#include <string>
#include <vector>

#ifdef _WIN32
#ifndef NOMINMAX
#define NOMINMAX
#endif
#include <windows.h>
#else
#include <sys/types.h>
#include <sys/wait.h>
#include <unistd.h>
#endif

namespace analyzer {

static bool g_debug = false;

struct EngineLine {
    int multipv = 1;
    int depth = 0;
    int cp = 0; // centipawns from side-to-move perspective
    bool is_mate = false;
    int mate_in = 0; // positive = stm mates, negative = stm gets mated
    std::vector<std::string> pv_uci;
    std::vector<std::string> pv_san;
};

struct MoveAnalysis {
    int ply = 0;
    std::string side_to_move;
    std::string san;
    std::string uci;
    std::string fen_before;
    std::string fen_after;
    int eval_cp_before = 0; // White perspective
    int eval_cp_after = 0;  // White perspective
    bool has_mate_before = false;
    int mate_before = 0;    // White perspective
    bool has_mate_after = false;
    int mate_after = 0;     // White perspective
    double win_pct_before = 50.0; // Moving player perspective
    double win_pct_after = 50.0;  // Moving player perspective
    double win_loss = 0.0;
    std::string classification;
    std::string best_move_uci;
    std::string best_move_san;
    std::vector<EngineLine> top_lines;
    bool missed_mate = false;
    std::string weakness_piece_mixture;
};

class UciProcess {
public:
    ~UciProcess() { close(); }

    bool start(const std::string& exe_path) {
#ifdef _WIN32
        SECURITY_ATTRIBUTES sa{};
        sa.nLength = sizeof(SECURITY_ATTRIBUTES);
        sa.bInheritHandle = TRUE;

        HANDLE stdout_rd = nullptr, stdout_wr = nullptr;
        HANDLE stdin_rd = nullptr, stdin_wr = nullptr;
        if (!CreatePipe(&stdout_rd, &stdout_wr, &sa, 0)) return false;
        if (!SetHandleInformation(stdout_rd, HANDLE_FLAG_INHERIT, 0)) return false;
        if (!CreatePipe(&stdin_rd, &stdin_wr, &sa, 0)) return false;
        if (!SetHandleInformation(stdin_wr, HANDLE_FLAG_INHERIT, 0)) return false;

        STARTUPINFOA si{};
        si.cb = sizeof(STARTUPINFOA);
        si.hStdError = stdout_wr;
        si.hStdOutput = stdout_wr;
        si.hStdInput = stdin_rd;
        si.dwFlags |= STARTF_USESTDHANDLES;

        PROCESS_INFORMATION pi{};
        std::string cmd = "\"" + exe_path + "\"";
        // Extract directory so Stockfish finds nnue file if external
        std::string work_dir;
        auto pos = exe_path.find_last_of("\\/");
        if (pos != std::string::npos) work_dir = exe_path.substr(0, pos);

        BOOL ok = CreateProcessA(
            nullptr,
            cmd.data(),
            nullptr,
            nullptr,
            TRUE,
            CREATE_NO_WINDOW,
            nullptr,
            work_dir.empty() ? nullptr : work_dir.c_str(),
            &si,
            &pi);

        CloseHandle(stdout_wr);
        CloseHandle(stdin_rd);

        if (!ok) {
            CloseHandle(stdout_rd);
            CloseHandle(stdin_wr);
            return false;
        }
        proc_ = pi.hProcess;
        thread_ = pi.hThread;
        rd_ = stdout_rd;
        wr_ = stdin_wr;
        return true;
#else
        int in_pipe[2], out_pipe[2];
        if (pipe(in_pipe) != 0 || pipe(out_pipe) != 0) return false;
        pid_ = fork();
        if (pid_ == 0) {
            dup2(in_pipe[0], STDIN_FILENO);
            dup2(out_pipe[1], STDOUT_FILENO);
            dup2(out_pipe[1], STDERR_FILENO);
            ::close(in_pipe[0]); ::close(in_pipe[1]);
            ::close(out_pipe[0]); ::close(out_pipe[1]);
            execl(exe_path.c_str(), exe_path.c_str(), nullptr);
            _exit(127);
        }
        ::close(in_pipe[0]);
        ::close(out_pipe[1]);
        wr_fd_ = in_pipe[1];
        rd_fd_ = out_pipe[0];
        return pid_ > 0;
#endif
    }

    void send(const std::string& line) {
        std::string msg = line + "\n";
#ifdef _WIN32
        DWORD written = 0;
        WriteFile(wr_, msg.c_str(), static_cast<DWORD>(msg.size()), &written, nullptr);
#else
        ssize_t unused = write(wr_fd_, msg.c_str(), msg.size());
        (void)unused;
#endif
    }

    bool read_line(std::string& out) {
        out.clear();
        while (true) {
            auto nl = buffer_.find('\n');
            if (nl != std::string::npos) {
                out = buffer_.substr(0, nl);
                if (!out.empty() && out.back() == '\r') out.pop_back();
                buffer_.erase(0, nl + 1);
                if (g_debug) std::cerr << "[READ] " << out << "\n";
                return true;
            }
            char tmp[4096];
#ifdef _WIN32
            DWORD read_bytes = 0;
            if (!ReadFile(rd_, tmp, sizeof(tmp), &read_bytes, nullptr) || read_bytes == 0) {
                if (!buffer_.empty()) { out = buffer_; buffer_.clear(); return true; }
                return false;
            }
            buffer_.append(tmp, read_bytes);
#else
            ssize_t n = read(rd_fd_, tmp, sizeof(tmp));
            if (n <= 0) {
                if (!buffer_.empty()) { out = buffer_; buffer_.clear(); return true; }
                return false;
            }
            buffer_.append(tmp, static_cast<size_t>(n));
#endif
        }
    }

    void wait_until(const std::string& token) {
        std::string line;
        while (read_line(line)) {
            if (line.rfind(token, 0) == 0) break;
        }
    }

    void close() {
#ifdef _WIN32
        if (wr_) {
            send("quit");
            CloseHandle(wr_);
            wr_ = nullptr;
        }
        if (rd_) { CloseHandle(rd_); rd_ = nullptr; }
        if (proc_) {
            WaitForSingleObject(proc_, 2000);
            CloseHandle(proc_);
            CloseHandle(thread_);
            proc_ = nullptr;
            thread_ = nullptr;
        }
#else
        if (wr_fd_ >= 0) {
            send("quit");
            ::close(wr_fd_);
            wr_fd_ = -1;
        }
        if (rd_fd_ >= 0) { ::close(rd_fd_); rd_fd_ = -1; }
        if (pid_ > 0) {
            waitpid(pid_, nullptr, 0);
            pid_ = -1;
        }
#endif
    }

private:
    std::string buffer_;
#ifdef _WIN32
    HANDLE proc_ = nullptr, thread_ = nullptr, rd_ = nullptr, wr_ = nullptr;
#else
    pid_t pid_ = -1;
    int rd_fd_ = -1, wr_fd_ = -1;
#endif
};

inline double cp_to_win_pct(int cp, bool is_mate, int mate_in) {
    if (is_mate) {
        return (mate_in > 0) ? 100.0 : 0.0;
    }
    double clamped = std::clamp(static_cast<double>(cp), -2500.0, 2500.0);
    return 50.0 + 50.0 * (2.0 / (1.0 + std::exp(-0.00368208 * clamped)) - 1.0);
}

inline int mate_to_effective_cp(int mate_in) {
    if (mate_in > 0) return 30000 - mate_in * 10;
    return -30000 - mate_in * 10;
}

inline double win_loss_to_accuracy(double win_loss) {
    double wl = std::max(0.0, win_loss);
    double acc = 103.1668 * std::exp(-0.04354 * wl) - 3.1669;
    return std::clamp(acc, 0.0, 100.0);
}

inline std::string json_escape(const std::string& s) {
    std::string out;
    out.reserve(s.size() + 8);
    for (char c : s) {
        if (c == '"') out += "\\\"";
        else if (c == '\\') out += "\\\\";
        else if (c == '\n') out += "\\n";
        else if (c == '\r') out += "\\r";
        else if (c == '\t') out += "\\t";
        else out += c;
    }
    return out;
}

static std::vector<EngineLine> analyze_position(UciProcess& sf, const std::string& fen, int depth, int multipv) {
    sf.send("position fen " + fen);
    sf.send("go depth " + std::to_string(depth));

    std::map<int, EngineLine> by_pv;
    std::string line;
    while (sf.read_line(line)) {
        if (line.rfind("bestmove ", 0) == 0) break;
        if (line.rfind("info ", 0) != 0) continue;

        std::istringstream iss(line);
        std::string tok;
        EngineLine el;
        bool has_score = false;
        bool has_pv = false;
        while (iss >> tok) {
            if (tok == "depth") iss >> el.depth;
            else if (tok == "multipv") iss >> el.multipv;
            else if (tok == "score") {
                std::string kind;
                iss >> kind;
                if (kind == "cp") {
                    iss >> el.cp;
                    el.is_mate = false;
                    has_score = true;
                } else if (kind == "mate") {
                    iss >> el.mate_in;
                    el.is_mate = true;
                    el.cp = mate_to_effective_cp(el.mate_in);
                    has_score = true;
                }
            } else if (tok == "pv") {
                has_pv = true;
                std::string mv;
                while (iss >> mv) el.pv_uci.push_back(mv);
                break;
            }
        }
        if (has_score && has_pv && el.multipv >= 1 && el.multipv <= multipv) {
            auto it = by_pv.find(el.multipv);
            if (it == by_pv.end() || el.depth >= it->second.depth) {
                by_pv[el.multipv] = std::move(el);
            }
        }
    }

    // Convert PVs to SAN
    Board b;
    b.set_fen(fen);
    std::vector<EngineLine> result;
    for (auto& [idx, el] : by_pv) {
        Board sim = b;
        for (size_t i = 0; i < std::min<size_t>(el.pv_uci.size(), 6); ++i) {
            auto opt_m = sim.find_uci_move(el.pv_uci[i]);
            if (!opt_m) break;
            el.pv_san.push_back(sim.move_to_san(*opt_m));
            sim.make_move_unchecked(*opt_m);
        }
        result.push_back(std::move(el));
    }
    return result;
}

static std::string classify_move(
    const Board& before,
    const Move& played,
    const std::string& best_uci,
    double win_before,
    double win_after,
    bool missed_mate,
    bool blundered_into_mate,
    bool best_was_only_move)
{
    double win_loss = std::max(0.0, win_before - win_after);
    if (blundered_into_mate) return "Blunder";
    if (missed_mate && win_loss > 8.0) return "Blunder";

    if (played.to_uci() == best_uci || win_loss <= 0.5) {
        // Check Brilliant criteria: material sacrifice (net material drop >= 250cp after move)
        // in a non-completely-won position where the move is best/near-best.
        Board after = before;
        after.make_move_unchecked(played);
        int mat_before = before.material_diff(before.stm);
        int mat_after = after.material_diff(before.stm);
        bool sacrificed_material = (mat_before - mat_after) >= 250;
        // Also check if moving piece moved onto a square attacked by opponent pawn/minor or is left hanging
        bool moving_piece_sac = false;
        PieceType moved_pt = before.sq[played.from].type;
        if (moved_pt >= KNIGHT && moved_pt <= QUEEN &&
            after.is_attacked_by(played.to, after.stm) &&
            piece_cp_value(moved_pt) > piece_cp_value(before.sq[played.to].type) + 150) {
            moving_piece_sac = true;
        }
        if ((sacrificed_material || moving_piece_sac || best_was_only_move) &&
            win_before >= 25.0 && win_before <= 90.0 && win_after >= 50.0) {
            return "Brilliant";
        }
        return "Best";
    }
    if (win_loss <= 4.0) return "Good";
    if (win_loss <= 9.0) return "Avg";
    if (win_loss <= 18.0) return "Inaccurate";
    return "Blunder";
}

static int estimate_game_rating(double avg_accuracy) {
    // Smooth mapping from game accuracy (0..100) to chess rating (400..2900)
    double acc = std::clamp(avg_accuracy, 15.0, 99.5);
    double rating = 350.0 + 24.5 * acc + std::pow(std::max(0.0, acc - 75.0), 1.65) * 1.4;
    return std::clamp(static_cast<int>(std::round(rating)), 400, 2950);
}

}  // namespace analyzer

int main(int argc, char** argv) {
    using namespace analyzer;

    std::string stockfish_path = "stockfish.exe";
    std::string start_fen = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";
    int depth = 16;
    int multipv = 3;
    int threads = 1;
    bool custom_eval = false;
    int pawn_bonus = 0, knight_bonus = 0, bishop_bonus = 0, rook_bonus = 0, queen_bonus = 0, bp_bonus = 45;
    std::vector<std::string> moves_uci;

    for (int i = 1; i < argc; ++i) {
        std::string arg = argv[i];
        auto next = [&]() -> std::string { return (i + 1 < argc) ? argv[++i] : ""; };
        if (arg == "--stockfish") stockfish_path = next();
        else if (arg == "--fen") start_fen = next();
        else if (arg == "--depth") depth = std::stoi(next());
        else if (arg == "--multipv") multipv = std::stoi(next());
        else if (arg == "--threads") threads = std::stoi(next());
        else if (arg == "--custom-eval") custom_eval = (next() == "true" || std::string(argv[i]) == "1");
        else if (arg == "--pawn-bonus") pawn_bonus = std::stoi(next());
        else if (arg == "--knight-bonus") knight_bonus = std::stoi(next());
        else if (arg == "--bishop-bonus") bishop_bonus = std::stoi(next());
        else if (arg == "--rook-bonus") rook_bonus = std::stoi(next());
        else if (arg == "--queen-bonus") queen_bonus = std::stoi(next());
        else if (arg == "--bp-bonus") bp_bonus = std::stoi(next());
        else if (arg == "--debug") g_debug = true;
        else if (arg == "--moves") {
            std::istringstream iss(next());
            std::string mv;
            while (iss >> mv) moves_uci.push_back(mv);
        }
    }

    // If --moves not passed via CLI, read moves whitespace-separated from stdin
    if (moves_uci.empty()) {
        std::string line;
        while (std::getline(std::cin, line)) {
            std::istringstream iss(line);
            std::string mv;
            while (iss >> mv) moves_uci.push_back(mv);
        }
    }

    UciProcess sf;
    if (!sf.start(stockfish_path)) {
        std::cerr << "{\"error\":\"failed to launch stockfish binary at " << json_escape(stockfish_path) << "\"}\n";
        return 1;
    }

    sf.send("uci");
    sf.wait_until("uciok");
    if (threads > 1) {
        sf.send("setoption name Threads value " + std::to_string(threads));
    }
    sf.send("setoption name MultiPV value " + std::to_string(multipv));
    if (custom_eval) {
        sf.send("setoption name CustomEvalEnabled value true");
        sf.send("setoption name CustomPawnBonus value " + std::to_string(pawn_bonus));
        sf.send("setoption name CustomKnightBonus value " + std::to_string(knight_bonus));
        sf.send("setoption name CustomBishopBonus value " + std::to_string(bishop_bonus));
        sf.send("setoption name CustomRookBonus value " + std::to_string(rook_bonus));
        sf.send("setoption name CustomQueenBonus value " + std::to_string(queen_bonus));
        sf.send("setoption name CustomBishopPairBonus value " + std::to_string(bp_bonus));
    }
    sf.send("isready");
    sf.wait_until("readyok");
    sf.send("ucinewgame");
    sf.send("isready");
    sf.wait_until("readyok");

    Board board;
    if (!board.set_fen(start_fen)) {
        std::cerr << "{\"error\":\"invalid start FEN\"}\n";
        return 1;
    }

    std::vector<MoveAnalysis> analyses;
    // Cache position evals from before -> after to avoid redundant re-evaluations
    std::vector<EngineLine> cached_lines = analyze_position(sf, board.to_fen(), depth, multipv);

    double w_acc_sum = 0.0, b_acc_sum = 0.0;
    int w_count = 0, b_count = 0;
    std::map<std::string, int> w_counts = {{"Brilliant",0},{"Best",0},{"Good",0},{"Avg",0},{"Inaccurate",0},{"Blunder",0}};
    std::map<std::string, int> b_counts = {{"Brilliant",0},{"Best",0},{"Good",0},{"Avg",0},{"Inaccurate",0},{"Blunder",0}};

    for (size_t idx = 0; idx < moves_uci.size(); ++idx) {
        auto opt_m = board.find_uci_move(moves_uci[idx]);
        if (!opt_m) {
            std::cerr << "{\"error\":\"illegal move at ply " << (idx + 1) << ": " << json_escape(moves_uci[idx]) << "\"}\n";
            return 1;
        }
        Move played = *opt_m;

        MoveAnalysis ma;
        ma.ply = static_cast<int>(idx + 1);
        ma.side_to_move = (board.stm == WHITE) ? "white" : "black";
        ma.san = board.move_to_san(played);
        ma.uci = played.to_uci();
        ma.fen_before = board.to_fen();
        ma.top_lines = cached_lines;

        EngineLine best_before = cached_lines.empty() ? EngineLine{} : cached_lines[0];
        ma.best_move_uci = best_before.pv_uci.empty() ? ma.uci : best_before.pv_uci[0];
        ma.best_move_san = best_before.pv_san.empty() ? ma.san : best_before.pv_san[0];

        int sign = (board.stm == WHITE) ? 1 : -1;
        ma.eval_cp_before = best_before.cp * sign;
        ma.has_mate_before = best_before.is_mate;
        ma.mate_before = best_before.mate_in * sign;
        ma.win_pct_before = cp_to_win_pct(best_before.cp, best_before.is_mate, best_before.mate_in);

        bool best_was_only_move = false;
        if (cached_lines.size() >= 2) {
            double w1 = cp_to_win_pct(cached_lines[0].cp, cached_lines[0].is_mate, cached_lines[0].mate_in);
            double w2 = cp_to_win_pct(cached_lines[1].cp, cached_lines[1].is_mate, cached_lines[1].mate_in);
            if (w1 - w2 >= 18.0) best_was_only_move = true;
        }

        Board after = board;
        after.make_move_unchecked(played);
        ma.fen_after = after.to_fen();

        auto legal_after = after.generate_legal_moves();
        std::vector<EngineLine> next_lines;
        if (legal_after.empty()) {
            // Game ended (checkmate or stalemate)
            EngineLine terminal;
            terminal.multipv = 1;
            terminal.depth = depth;
            if (after.in_check(after.stm)) {
                terminal.is_mate = true;
                terminal.mate_in = 0; // side to move is checkmated
                terminal.cp = -30000;
                ma.eval_cp_after = 30000 * sign;
                ma.has_mate_after = true;
                ma.mate_after = 0;
                ma.win_pct_after = 100.0;
            } else {
                terminal.cp = 0;
                ma.eval_cp_after = 0;
                ma.win_pct_after = 50.0;
            }
            next_lines.push_back(terminal);
        } else {
            next_lines = analyze_position(sf, ma.fen_after, depth, multipv);
            EngineLine opp_best = next_lines.empty() ? EngineLine{} : next_lines[0];
            // After board.stm moves, after.stm is opponent, so moving player's eval is -opp_best
            int opp_sign = (after.stm == WHITE) ? 1 : -1;
            ma.eval_cp_after = opp_best.cp * opp_sign;
            ma.has_mate_after = opp_best.is_mate;
            ma.mate_after = opp_best.mate_in * opp_sign;
            // Moving player win% = 100 - opponent win%
            ma.win_pct_after = 100.0 - cp_to_win_pct(opp_best.cp, opp_best.is_mate, opp_best.mate_in);
        }

        ma.win_loss = std::max(0.0, ma.win_pct_before - ma.win_pct_after);
        ma.missed_mate = (best_before.is_mate && best_before.mate_in > 0) &&
                         !(ma.win_pct_after >= 99.9);
        bool blundered_into_mate = (!best_before.is_mate || best_before.mate_in > 0) &&
                                   (!next_lines.empty() && next_lines[0].is_mate && next_lines[0].mate_in > 0);

        ma.classification = classify_move(
            board, played, ma.best_move_uci,
            ma.win_pct_before, ma.win_pct_after,
            ma.missed_mate, blundered_into_mate, best_was_only_move);

        if (ma.classification == "Inaccurate" || ma.classification == "Blunder" || ma.missed_mate) {
            ma.weakness_piece_mixture = board.extract_piece_mixture(best_before.pv_uci);
        }

        double move_acc = win_loss_to_accuracy(ma.win_loss);
        if (board.stm == WHITE) {
            w_acc_sum += move_acc;
            ++w_count;
            w_counts[ma.classification]++;
        } else {
            b_acc_sum += move_acc;
            ++b_count;
            b_counts[ma.classification]++;
        }

        analyses.push_back(std::move(ma));
        board = std::move(after);
        cached_lines = std::move(next_lines);
    }

    double white_acc = w_count > 0 ? (w_acc_sum / w_count) : 100.0;
    double black_acc = b_count > 0 ? (b_acc_sum / b_count) : 100.0;
    int white_rating = estimate_game_rating(white_acc);
    int black_rating = estimate_game_rating(black_acc);

    // Emit JSON
    std::cout << "{\n";
    std::cout << "  \"white_accuracy\": " << white_acc << ",\n";
    std::cout << "  \"black_accuracy\": " << black_acc << ",\n";
    std::cout << "  \"white_rating_est\": " << white_rating << ",\n";
    std::cout << "  \"black_rating_est\": " << black_rating << ",\n";
    std::cout << "  \"summary\": {\n";
    std::cout << "    \"white\": {\"Brilliant\":" << w_counts["Brilliant"] << ",\"Best\":" << w_counts["Best"]
              << ",\"Good\":" << w_counts["Good"] << ",\"Avg\":" << w_counts["Avg"]
              << ",\"Inaccurate\":" << w_counts["Inaccurate"] << ",\"Blunder\":" << w_counts["Blunder"] << "},\n";
    std::cout << "    \"black\": {\"Brilliant\":" << b_counts["Brilliant"] << ",\"Best\":" << b_counts["Best"]
              << ",\"Good\":" << b_counts["Good"] << ",\"Avg\":" << b_counts["Avg"]
              << ",\"Inaccurate\":" << b_counts["Inaccurate"] << ",\"Blunder\":" << b_counts["Blunder"] << "}\n";
    std::cout << "  },\n";
    std::cout << "  \"moves\": [\n";
    for (size_t i = 0; i < analyses.size(); ++i) {
        const auto& m = analyses[i];
        std::cout << "    {\n";
        std::cout << "      \"ply\": " << m.ply << ",\n";
        std::cout << "      \"side_to_move\": \"" << m.side_to_move << "\",\n";
        std::cout << "      \"san\": \"" << json_escape(m.san) << "\",\n";
        std::cout << "      \"uci\": \"" << json_escape(m.uci) << "\",\n";
        std::cout << "      \"fen_before\": \"" << json_escape(m.fen_before) << "\",\n";
        std::cout << "      \"fen_after\": \"" << json_escape(m.fen_after) << "\",\n";
        std::cout << "      \"eval_cp_before\": " << m.eval_cp_before << ",\n";
        std::cout << "      \"eval_cp_after\": " << m.eval_cp_after << ",\n";
        std::cout << "      \"mate_before\": " << (m.has_mate_before ? std::to_string(m.mate_before) : "null") << ",\n";
        std::cout << "      \"mate_after\": " << (m.has_mate_after ? std::to_string(m.mate_after) : "null") << ",\n";
        std::cout << "      \"win_pct_before\": " << m.win_pct_before << ",\n";
        std::cout << "      \"win_pct_after\": " << m.win_pct_after << ",\n";
        std::cout << "      \"win_loss\": " << m.win_loss << ",\n";
        std::cout << "      \"classification\": \"" << m.classification << "\",\n";
        std::cout << "      \"best_move_uci\": \"" << json_escape(m.best_move_uci) << "\",\n";
        std::cout << "      \"best_move_san\": \"" << json_escape(m.best_move_san) << "\",\n";
        std::cout << "      \"missed_mate\": " << (m.missed_mate ? "true" : "false") << ",\n";
        std::cout << "      \"weakness_piece_mixture\": \"" << json_escape(m.weakness_piece_mixture) << "\",\n";
        std::cout << "      \"top_lines\": [";
        for (size_t j = 0; j < m.top_lines.size(); ++j) {
            const auto& tl = m.top_lines[j];
            std::cout << "{\"multipv\":" << tl.multipv
                      << ",\"depth\":" << tl.depth
                      << ",\"cp\":" << tl.cp
                      << ",\"is_mate\":" << (tl.is_mate ? "true" : "false")
                      << ",\"mate_in\":" << tl.mate_in
                      << ",\"pv_uci\":[";
            for (size_t k = 0; k < std::min<size_t>(tl.pv_uci.size(), 6); ++k) {
                if (k > 0) std::cout << ",";
                std::cout << "\"" << json_escape(tl.pv_uci[k]) << "\"";
            }
            std::cout << "],\"pv_san\":[";
            for (size_t k = 0; k < tl.pv_san.size(); ++k) {
                if (k > 0) std::cout << ",";
                std::cout << "\"" << json_escape(tl.pv_san[k]) << "\"";
            }
            std::cout << "]}";
            if (j + 1 < m.top_lines.size()) std::cout << ",";
        }
        std::cout << "]\n";
        std::cout << "    }" << (i + 1 < analyses.size() ? "," : "") << "\n";
    }
    std::cout << "  ]\n";
    std::cout << "}\n";
    return 0;
}
