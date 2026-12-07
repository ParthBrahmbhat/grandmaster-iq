"use client";

import React, { useEffect, useRef } from "react";
import { Chessground } from "chessground";
import type { Api } from "chessground/api";
import type { Key } from "chessground/types";
import type { DrawShape } from "chessground/draw";

type ChessBoardViewProps = {
  fen: string;
  orientation?: "white" | "black";
  lastMoveUci?: string;
  arrows?: { uci: string; brush: "green" | "blue" | "yellow" | "red" }[];
  interactive?: boolean;
  turnColor?: "white" | "black";
  dests?: Map<Key, Key[]>;
  onUserMove?: (orig: Key, dest: Key) => void;
};

function parseUciSquares(uci?: string): [Key, Key] | undefined {
  if (!uci || uci.length < 4) return undefined;
  return [uci.slice(0, 2) as Key, uci.slice(2, 4) as Key];
}

export default function ChessBoardView({
  fen,
  orientation = "white",
  lastMoveUci,
  arrows = [],
  interactive = false,
  turnColor = "white",
  dests,
  onUserMove,
}: ChessBoardViewProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const apiRef = useRef<Api | null>(null);

  useEffect(() => {
    if (!containerRef.current) return;
    const api = Chessground(containerRef.current, {
      fen,
      orientation,
      viewOnly: !interactive,
      animation: { enabled: true, duration: 180 },
      drawable: { enabled: true, visible: true },
    });
    apiRef.current = api;
    return () => {
      api.destroy();
      apiRef.current = null;
    };
  }, []);

  useEffect(() => {
    const api = apiRef.current;
    if (!api) return;

    const shapes: DrawShape[] = arrows
      .map((a) => {
        const pair = parseUciSquares(a.uci);
        if (!pair) return null;
        return { orig: pair[0], dest: pair[1], brush: a.brush } as DrawShape;
      })
      .filter((x): x is DrawShape => x !== null);

    api.set({
      fen,
      orientation,
      lastMove: parseUciSquares(lastMoveUci),
      viewOnly: !interactive,
      turnColor,
      movable: interactive
        ? {
            free: false,
            color: turnColor,
            dests,
            showDests: true,
            events: {
              after: (orig, dest) => {
                if (onUserMove) onUserMove(orig, dest);
              },
            },
          }
        : { free: false },
      drawable: {
        autoShapes: shapes,
      },
    });
  }, [fen, orientation, lastMoveUci, arrows, interactive, turnColor, dests, onUserMove]);

  return (
    <div className="aspect-square w-full max-w-[520px] overflow-hidden rounded-lg shadow-2xl ring-1 ring-zinc-700">
      <div ref={containerRef} className="h-full w-full" />
    </div>
  );
}
