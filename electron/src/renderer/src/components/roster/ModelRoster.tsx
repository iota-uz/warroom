import { useMemo } from "react";
import { ModelCard } from "./ModelCard";
import type { Activity, TranscriptEvent } from "../../types/protocol";

interface ModelRosterProps {
  activities: Activity[];
  transcript: TranscriptEvent[];
  currentSpeaker?: string;
  phase: string;
  agentCount: number;
  totalCost: number;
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

export function ModelRoster({
  activities,
  transcript,
  currentSpeaker,
  phase,
  agentCount,
  totalCost,
}: ModelRosterProps) {
  const statuses = useMemo(
    () => deriveModelStatuses(activities, transcript, phase, currentSpeaker),
    [activities, transcript, phase, currentSpeaker],
  );
  const aliases = useMemo(
    () => collectAgents(activities, transcript, currentSpeaker),
    [activities, transcript, currentSpeaker],
  );

  return (
    <aside className="w-60 border-r border-border-dim flex flex-col bg-surface/50">
      <div className="px-4 py-3 border-b border-border-dim">
        <h2 className="font-display text-[11px] font-semibold text-muted tracking-[0.2em]">
          AGENTS
        </h2>
      </div>

      <div className="flex-1 overflow-y-auto p-2 space-y-1">
        {aliases.map((alias, index) => {
          const s = statuses.get(alias);
          const color = AGENT_COLORS[index % AGENT_COLORS.length];
          return (
            <ModelCard
              key={alias}
              alias={alias}
              color={color}
              status={s?.status ?? "idle"}
              voteReady={s?.voteReady}
              excerpt={s?.excerpt}
            />
          );
        })}
        {aliases.length === 0 && (
          <p className="text-subtle text-xs px-2 py-2 italic">Waiting for agent turns...</p>
        )}
      </div>

      <div className="px-4 py-3 border-t border-border-dim">
        <div className="flex items-center justify-between text-xs">
          <span className="text-subtle">Roster</span>
          <span className="font-mono text-muted">{aliases.length || 0}/{agentCount}</span>
        </div>
        <div className="flex items-center justify-between text-xs mt-1">
          <span className="text-subtle">{phase === "voting" ? "Status" : "Total Cost"}</span>
          {phase === "voting" ? (
            <span className="font-mono text-muted">Voting</span>
          ) : (
          <span className="font-mono text-muted">${totalCost.toFixed(4)}</span>
          )}
        </div>
      </div>
    </aside>
  );
}
