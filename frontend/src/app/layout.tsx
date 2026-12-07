import type { Metadata } from "next";
import Script from "next/script";
import "chessground/assets/chessground.base.css";
import "chessground/assets/chessground.brown.css";
import "chessground/assets/chessground.cburnett.css";
import "./globals.css";

export const metadata: Metadata = {
  title: "GrandmasterIQ — Chess Game Analyzer & Adaptive Puzzle Trainer",
  description: "Deep Stockfish C++ game review, piece-mixture weakness detection, Lichess puzzles, and owner analytics.",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body className="min-h-screen bg-[#0f1115] text-[#e6e9ef] antialiased">
        {children}
        <Script src="https://checkout.razorpay.com/v1/checkout.js" strategy="lazyOnload" />
      </body>
    </html>
  );
}
