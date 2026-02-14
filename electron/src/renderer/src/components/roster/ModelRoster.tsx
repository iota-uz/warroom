import { useMemo } from "react";
import { MODELS, getModel } from "../../lib/models";
import { ModelCard } from "./ModelCard";
import type { Activity } from "../../types/protocol";

interface ModelRosterProps {
  activities: Activity[];
  currentRound: number;
  totalCost: number;
  modelCosts?: Record<string, number>;
  streamTypes?: Record<string, "content" | "tool">;
}

interface ModelStatus {
  status: "calling" | "done" | "idle";
  excerpt?: string;
}

function deriveModelStatuses(
  activities: Activity[],
  currentRound: number,
): Map<string, ModelStatus> {
  const statuses = new Map<string, ModelStatus>();

  // Process activities in order to find the latest status for each model
  for (const a of activities) {
    if (a.isSystem) continue;
    const model = getModel(a.modelKey);
    if (!MODELS.some((m) => m.key === model.key)) continue;

    if (a.round === currentRound) {
      statuses.set(a.modelKey, {
        status: a.status === "calling" ? "calling" : "done",
        excerpt: a.excerpt || undefined,
      });
    }
  }

  return statuses;
}

export function ModelRoster({ activities, currentRound, totalCost, modelCosts, streamTypes }: ModelRosterProps) {
  const statuses = useMemo(
    () => deriveModelStatuses(activities, currentRound),
    [activities, currentRound],
  );

  return (
    <aside className="w-60 border-r border-border-dim flex flex-col bg-surface/50">
      <div className="px-4 py-3 border-b border-border-dim">
        <h2 className="font-display text-[11px] font-semibold text-muted tracking-[0.2em]">
          OPERATIVES
        </h2>
      </div>

      <div className="flex-1 overflow-y-auto p-2 space-y-1">
        {MODELS.map((model) => {
          const s = statuses.get(model.key);
          return (
            <ModelCard
              key={model.key}
              model={model}
              status={s?.status ?? "idle"}
              excerpt={s?.excerpt}
              cost={modelCosts?.[model.key]}
              streamType={streamTypes?.[model.key]}
            />
          );
        })}
      </div>

      {/* Cost summary */}
      <div className="px-4 py-3 border-t border-border-dim">
        <div className="flex items-center justify-between text-xs">
          <span className="text-subtle">Total Cost</span>
          <span className="font-mono text-muted">${totalCost.toFixed(4)}</span>
        </div>
      </div>
    </aside>
  );
}
