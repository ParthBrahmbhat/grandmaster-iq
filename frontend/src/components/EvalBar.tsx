"use client";

import React from "react";

type EvalBarProps = {
  evalCp: number; // from White perspective
  mate: number | null;
  orientation?: "white" | "black";
};

export default function EvalBar({ evalCp, mate, orientation = "white" }: EvalBarProps) {
  let whitePct = 50;
  let label = "0.0";

  if (mate !== null && mate !== undefined) {
    if (mate > 0 || (mate === 0 && evalCp > 0)) {
      whitePct = 100;
      label = mate === 0 ? "M" : `M${Math.abs(mate)}`;
    } else {
      whitePct = 0;
      label = mate === 0 ? "M" : `-M${Math.abs(mate)}`;
    }
  } else {
    const clamped = Math.max(-1200, Math.min(1200, evalCp));
    whitePct = 50 + 50 * (2 / (1 + Math.exp(-0.00368208 * clamped)) - 1);
    const pawns = (evalCp / 100).toFixed(1);
    label = evalCp > 0 ? `+${pawns}` : pawns;
  }

  const topIsBlack = orientation === "white";
  const topPct = topIsBlack ? 100 - whitePct : whitePct;

  return (
    <div className="relative flex h-full w-7 flex-col overflow-hidden rounded-md border border-zinc-700 bg-zinc-900 select-none">
      <div
        className={`w-full transition-all duration-300 ${topIsBlack ? "bg-zinc-800" : "bg-zinc-100"}`}
        style={{ height: `${topPct}%` }}
      />
      <div
        className={`w-full flex-1 transition-all duration-300 ${topIsBlack ? "bg-zinc-100" : "bg-zinc-800"}`}
      />
      <span
        className={`absolute left-1/2 -translate-x-1/2 text-[10px] font-bold tracking-tight ${
          whitePct >= 50
            ? topIsBlack
              ? "bottom-1 text-zinc-900"
              : "top-1 text-zinc-900"
            : topIsBlack
              ? "top-1 text-zinc-100"
              : "bottom-1 text-zinc-100"
        }`}
      >
        {label}
      </span>
    </div>
  );
}
