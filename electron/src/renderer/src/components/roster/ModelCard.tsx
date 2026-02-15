import { GlowDot } from "../ui/GlowDot";
import type { VoteBallot } from "../../types/protocol";

interface ModelCardProps {
  alias: string;
  color: string;
  status: "calling" | "done" | "idle";
  voteReady?: boolean;
  excerpt?: string;
  cost?: number;
  ballot?: VoteBallot;
}

export function ModelCard({ alias, color, status, voteReady, excerpt, cost, ballot }: ModelCardProps) {
  const isActive = status === "calling";

  return (
    <div
      className={`border-l-2 rounded-r-md px-3 py-2.5 transition-all duration-300 ${
        isActive
          ? "bg-surface-2/80 animate-pulse-glow"
          : "bg-transparent hover:bg-surface-2/40"
      }`}
      style={{
        borderLeftColor: color,
        ["--glow-color" as string]: isActive ? `${color}44` : "transparent",
      }}
    >
      <div className="flex items-center gap-2 mb-1">
        <GlowDot
          active={isActive}
          color={isActive ? color : "var(--color-subtle)"}
        />
        <span
          className="font-display font-semibold text-xs tracking-wider"
          style={{ color }}
        >
          {alias.toUpperCase()}
        </span>
        {ballot ? (
          <span className="text-success text-[10px] font-mono ml-auto tracking-wider">
            VOTED
          </span>
        ) : voteReady ? (
          <span className="text-subtle text-[10px] font-mono ml-auto tracking-wider">
            READY
          </span>
        ) : null}
      </div>

      {/* Ballot display when voted */}
      {ballot && (
        <div className="mt-1 space-y-1">
          <div className="flex items-center gap-2">
            <div
              role="progressbar"
              aria-valuenow={ballot.confidence}
              aria-valuemin={0}
              aria-valuemax={100}
              aria-label={`${alias} confidence: ${ballot.confidence}%`}
              className="flex-1 h-1.5 bg-surface-2 rounded-full overflow-hidden"
            >
              <div
                className="h-full bg-success/70 rounded-full transition-all duration-700"
                style={{ width: `${ballot.confidence}%` }}
              />
            </div>
            <span className="text-[10px] font-mono text-muted tabular-nums">
              {ballot.confidence}%
            </span>
          </div>
          <p className="text-[10px] text-muted font-mono truncate" title={ballot.vote}>
            {ballot.vote}
          </p>
        </div>
      )}

      {/* Streaming excerpt */}
      {!ballot && excerpt && (
        <p className="text-[11px] text-muted leading-snug truncate font-mono">
          {excerpt}
        </p>
      )}
      {!ballot && isActive && !excerpt && (
        <p className="text-[11px] text-subtle italic">
          Processing...
        </p>
      )}

      {/* Per-model cost */}
      {cost != null && cost > 0 && !ballot && (
        <p aria-label={`Cost: $${cost.toFixed(4)}`} className="text-[10px] text-subtle font-mono mt-1">
          ${cost.toFixed(4)}
        </p>
      )}
    </div>
  );
}
