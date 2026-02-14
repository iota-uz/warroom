import { Badge } from "../shared/Badge";
import { GlowDot } from "../shared/GlowDot";
import { PHASE_LABELS } from "../../lib/models";
import { useElapsedTimer } from "../../hooks/useElapsedTimer";

interface DashboardHeaderProps {
  phase: string;
  currentRound: number;
  totalCost: number;
  connected: boolean;
  topic: string;
  statusLine: string;
  startedAtUnix?: number;
  discoveryTurn: number;
  maxDiscoveryTurns: number;
  modelsTotal: number;
  modelsDone: number;
  roundCount: number;
  isInterviewPhase?: boolean;
}

function formatTimer(seconds: number): string {
  const m = Math.floor(seconds / 60);
  const s = seconds % 60;
  return `${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
}

export function DashboardHeader({
  phase,
  currentRound,
  totalCost,
  connected,
  topic,
  statusLine,
  startedAtUnix,
  discoveryTurn,
  maxDiscoveryTurns,
  modelsTotal,
  modelsDone,
  roundCount,
  isInterviewPhase,
}: DashboardHeaderProps) {
  const phaseLabel = PHASE_LABELS[phase] ?? phase.toUpperCase();
  const badgeVariant = phase === "complete" ? "success" : phase === "error" ? "error" : "accent";
  const isActive = phase !== "init" && phase !== "complete" && phase !== "error";
  const elapsed = useElapsedTimer(startedAtUnix, isActive);

  // Build round/discovery indicator
  let progressText = "";
  if (phase === "discovery" || phase === "ask_user") {
    progressText = `Turn ${discoveryTurn}/${maxDiscoveryTurns}`;
  } else {
    const rc = roundCount || 6;
    progressText = `R${currentRound + 1}/${rc}`;
    if (phase === "round" && modelsTotal > 0) {
      progressText += ` · ${modelsDone}/${modelsTotal}`;
    }
  }

  return (
    <header className="border-b border-border-dim">
      {/* Top bar */}
      <div className={`flex items-center justify-between px-4 py-3 ${isInterviewPhase ? "max-w-2xl mx-auto w-full" : ""}`}>
        <div className="flex items-center gap-4">
          <span className="font-display font-bold text-accent tracking-[0.2em] text-sm">
            WAR ROOM
          </span>
          <Badge label={phaseLabel} variant={badgeVariant} />
          {isActive && (
            <span className="text-subtle text-xs font-mono tabular-nums">
              {formatTimer(elapsed)}
            </span>
          )}
          {!isInterviewPhase && (
            <span className="text-muted text-xs font-mono">
              {progressText}
            </span>
          )}
        </div>
        <div className="flex items-center gap-4">
          {!isInterviewPhase && (
            <span className="font-mono text-xs text-muted">
              ${totalCost.toFixed(4)}
            </span>
          )}
          <GlowDot
            active={connected}
            color={connected ? "var(--color-success)" : "var(--color-error)"}
          />
        </div>
      </div>

      {/* Subtitle row */}
      {(topic || statusLine) && (
        <div className={`px-4 pb-2 flex items-center gap-3 text-xs ${isInterviewPhase ? "max-w-2xl mx-auto w-full" : ""}`}>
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
