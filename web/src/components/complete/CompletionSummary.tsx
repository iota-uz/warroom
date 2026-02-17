import { Panel } from "../shared/Panel";
import type { CompleteData, StateSnapshot } from "../../types/protocol";

interface CompletionSummaryProps {
  complete: CompleteData;
  snapshot: StateSnapshot | null;
}

export function CompletionSummary({ complete, snapshot }: CompletionSummaryProps) {
  const ballots = snapshot?.voteBallots ?? {};
  const outcome = snapshot?.finalOutcome ?? "UNSET";

  return (
    <div className="animate-fade-in space-y-4">
      <Panel className="text-center">
        <h2 className="font-display font-bold text-success text-xl tracking-[0.2em] mb-3">
          MISSION COMPLETE
        </h2>
        <div className="flex items-center justify-center gap-6 text-xs font-mono text-muted">
          <span>Cost: ${complete.totalCost.toFixed(4)}</span>
          <span className="text-border-bright">|</span>
          <span className="truncate max-w-xs" title={complete.sessionDir}>
            Session: {complete.sessionDir.split("/").pop() ?? complete.sessionDir}
          </span>
        </div>
      </Panel>

      <Panel>
        <h3 className="font-display text-xs font-semibold text-muted tracking-[0.15em] mb-3">
          FINAL OUTCOME
        </h3>
        <p className="font-mono text-sm text-success">{outcome}</p>
        {Object.keys(ballots).length > 0 && (
          <div className="mt-3 space-y-1 text-xs font-mono">
            {Object.entries(ballots)
              .sort(([a], [b]) => a.localeCompare(b))
              .map(([agent, ballot]) => (
                <div key={agent} className="text-subtle">
                  {agent}: {ballot.vote} @ {ballot.confidence}
                </div>
              ))}
          </div>
        )}
      </Panel>
    </div>
  );
}
