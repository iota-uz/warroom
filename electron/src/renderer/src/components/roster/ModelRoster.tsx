import { useRef, useMemo, memo } from "react";
import { ModelCard } from "./ModelCard";
import type { Activity, TranscriptEvent, VoteBallot } from "../../types/protocol";

interface ModelRosterProps {
  activities: Activity[];
  transcript: TranscriptEvent[];
  currentSpeaker?: string;
  phase: string;
  agentCount: number;
  totalCost: number;
  modelCosts?: Record<string, number>;
  voteBallots?: Record<string, VoteBallot>;
  votingStarted: boolean;
}

interface ModelStatus {
  status: "calling" | "done" | "idle";
  voteReady: boolean;
  excerpt?: string;
}

const AGENT_COLORS = [
  "#00d4aa",
  "#ff6b9d",
  "#74b9ff",
  "#ffa502",
  "#a29bfe",
  "#fd79a8",
  "#7ed6df",
  "#ffbe76",
] as const;

function collectAgents(
  activities: Activity[],
  transcript: TranscriptEvent[],
  currentSpeaker?: string,
) {
  const ordered = new Set<string>();
  for (const a of activities) {
    if (!a.isSystem && a.modelKey.trim() !== "") {
      ordered.add(a.modelKey.trim());
    }
  }
  for (const ev of transcript) {
    const actor = (ev.actor ?? "").trim();
    if (actor === "" || actor === "operator" || actor === "system") {
      continue;
    }
    if (ev.role === "agent" || ev.role === "tool" || ev.role === "vote") {
      ordered.add(actor);
    }
  }
  if (currentSpeaker && currentSpeaker.trim() !== "") {
    ordered.add(currentSpeaker.trim());
  }
  return Array.from(ordered);
}

function deriveModelStatuses(
  activities: Activity[],
  transcript: TranscriptEvent[],
  phase: string,
  currentSpeaker?: string,
): Map<string, ModelStatus> {
  const statuses = new Map<string, ModelStatus>();

  for (const a of activities) {
    if (a.isSystem) continue;
    statuses.set(a.modelKey, {
      status: a.status === "calling" ? "calling" : "done",
      voteReady: statuses.get(a.modelKey)?.voteReady ?? false,
      excerpt: a.excerpt || undefined,
    });
  }

  for (const ev of transcript) {
    if (ev.role !== "tool" || ev.toolName !== "start_vote" || !ev.actor) {
      continue;
    }
    const prev = statuses.get(ev.actor) ?? { status: "idle" as const, voteReady: false };
    statuses.set(ev.actor, { ...prev, voteReady: true });
  }

  if ((phase === "chat_room" || phase === "ask_user") && currentSpeaker) {
    const prev = statuses.get(currentSpeaker) ?? { status: "idle" as const, voteReady: false };
    statuses.set(currentSpeaker, { ...prev, status: "calling" });
  }

  return statuses;
}

// F16: Use stable key to avoid recomputing on every stream tick.
// The agent list only changes when new agents appear, not on every excerpt update.
function useStableAgentList(
  activities: Activity[],
  transcript: TranscriptEvent[],
  currentSpeaker?: string,
): string[] {
  const prevRef = useRef<string[]>([]);
  const agents = collectAgents(activities, transcript, currentSpeaker);
  const key = agents.join(",");
  const prevKey = prevRef.current.join(",");
  if (key !== prevKey) {
    prevRef.current = agents;
  }
  return prevRef.current;
}

export const ModelRoster = memo(function ModelRoster({
  activities,
  transcript,
  currentSpeaker,
  phase,
  agentCount,
  totalCost,
  modelCosts,
  voteBallots,
  votingStarted,
}: ModelRosterProps) {
  const statuses = deriveModelStatuses(activities, transcript, phase, currentSpeaker);
  const aliases = useStableAgentList(activities, transcript, currentSpeaker);

  const isVoting = votingStarted || phase === "voting";
  const ballotCount = useMemo(
    () => Object.keys(voteBallots ?? {}).length,
    [voteBallots],
  );

  return (
    <aside role="complementary" aria-label="Model roster" className="w-60 border-r border-border-dim flex flex-col bg-surface/50">
      <div className="px-4 py-3 border-b border-border-dim">
        <h2 className="font-display text-[11px] font-semibold text-muted tracking-[0.2em]">
          AGENTS
        </h2>
      </div>

      <div className="flex-1 overflow-y-auto p-2 space-y-1">
        {aliases.map((alias, index) => {
          const s = statuses.get(alias);
          const color = AGENT_COLORS[index % AGENT_COLORS.length];
          const cost = modelCosts?.[alias];
          const ballot = voteBallots?.[alias];
          return (
            <ModelCard
              key={alias}
              alias={alias}
              color={color}
              status={s?.status ?? "idle"}
              voteReady={s?.voteReady}
              excerpt={s?.excerpt}
              cost={cost}
              ballot={isVoting ? ballot : undefined}
            />
          );
        })}
        {aliases.length === 0 && (
          <p className="text-subtle text-xs px-2 py-2 italic">Waiting for agent turns...</p>
        )}
      </div>

      <div className="px-4 py-3 border-t border-border-dim space-y-1">
        <div className="flex items-center justify-between text-xs">
          <span className="text-subtle">Roster</span>
          <span className="font-mono text-muted">{aliases.length || 0}/{agentCount}</span>
        </div>
        {isVoting ? (
          <>
            <div className="flex items-center justify-between text-xs">
              <span className="text-subtle">Voted</span>
              <span className="font-mono text-accent">{ballotCount}/{agentCount}</span>
            </div>
            <div
              role="progressbar"
              aria-valuenow={agentCount > 0 ? Math.round((ballotCount / agentCount) * 100) : 0}
              aria-valuemin={0}
              aria-valuemax={100}
              aria-label={`Voting progress: ${ballotCount} of ${agentCount} agents voted`}
              className="h-1 bg-surface-2 rounded-full overflow-hidden mt-1"
            >
              <div
                className="h-full bg-accent transition-all duration-500 rounded-full"
                style={{ width: `${agentCount > 0 ? (ballotCount / agentCount) * 100 : 0}%` }}
              />
            </div>
          </>
        ) : (
          <div className="flex items-center justify-between text-xs">
            <span className="text-subtle">Total Cost</span>
            <span className="font-mono text-muted">${totalCost.toFixed(4)}</span>
          </div>
        )}
      </div>
    </aside>
  );
});
