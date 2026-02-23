import { Badge } from "../ui/Badge";
import { GlowDot } from "../ui/GlowDot";
import { PHASE_LABELS } from "../../lib/models";
import { useElapsedTimer } from "../../hooks/useElapsedTimer";

interface DashboardHeaderProps {
  phase: string;
  turnIndex: number;
  currentSpeaker?: string;
  voteIntentCount: number;
  agentCount: number;
  votingStarted: boolean;
  totalCost: number;
  connected: boolean;
  topic: string;
  statusLine: string;
  startedAtUnix?: number;
  onShutdown?: () => void;
  shutdownPending?: boolean;
}

function formatTimer(seconds: number): string {
  const m = Math.floor(seconds / 60);
  const s = seconds % 60;
  return `${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
}

export function DashboardHeader({
  phase,
  turnIndex,
  currentSpeaker,
  voteIntentCount,
  agentCount,
  votingStarted,
  totalCost,
  connected,
  topic,
  statusLine,
  startedAtUnix,
  onShutdown,
  shutdownPending,
}: DashboardHeaderProps) {
  const phaseLabel = PHASE_LABELS[phase] ?? phase.toUpperCase();
  const badgeVariant = phase === "complete" ? "success" : phase === "error" ? "error" : "accent";
  const isActive = phase !== "init" && phase !== "complete" && phase !== "error";
  const elapsed = useElapsedTimer(startedAtUnix, isActive);

  // Build room progress indicator
  let progressText = "";
  if (votingStarted || phase === "voting") {
    progressText = `Voting ${voteIntentCount}/${agentCount}`;
  } else {
    progressText = `Turn ${turnIndex + 1}`;
    if (currentSpeaker) progressText += ` · ${currentSpeaker}`;
  }

  return (
    <header aria-label="Debate status" className="border-b border-border-dim pt-9">
      {/* Top bar */}
      <div className="flex items-center justify-between px-4 py-3">
        <div className="flex items-center gap-4">
          <span className="font-display font-bold text-accent tracking-[0.2em] text-sm">
            WAR ROOM
          </span>
          <span aria-live="polite" aria-atomic="true">
            <Badge label={phaseLabel} variant={badgeVariant} />
          </span>
          {isActive && (
            <span className="text-subtle text-xs font-mono tabular-nums">
              {formatTimer(elapsed)}
            </span>
          )}
          <span className="text-muted text-xs font-mono">
            {progressText}
          </span>
        </div>
        <div className="flex items-center gap-4">
          <span className="font-mono text-xs text-muted">
            ${totalCost.toFixed(4)}
          </span>
          {onShutdown && (
            <button
              aria-label="Cancel debate"
              onClick={onShutdown}
              disabled={shutdownPending}
              className="text-[10px] font-display tracking-wider text-error/70 hover:text-error transition-colors disabled:opacity-50 cursor-pointer"
            >
              {shutdownPending ? "STOPPING..." : "CANCEL"}
            </button>
          )}
          <GlowDot
            active={connected}
            color={connected ? "var(--color-success)" : "var(--color-error)"}
          />
        </div>
      </div>

      {/* Subtitle row */}
      {(topic || statusLine) && (
        <div className="px-4 pb-2 flex items-center gap-3 text-xs">
          {topic && (
            <span className="text-muted truncate max-w-md" title={topic}>
              {topic}
            </span>
          )}
          {statusLine && (
            <span className="text-subtle italic truncate">
              {statusLine}
            </span>
          )}
        </div>
      )}
    </header>
  );
}
