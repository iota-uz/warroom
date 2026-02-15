import { Panel } from "../ui/Panel";
import { BallotCard } from "../ui/BallotCard";
import type { CompleteData, StateSnapshot } from "../../types/protocol";

interface CompletionSummaryProps {
  complete: CompleteData;
  snapshot: StateSnapshot | null;
  onGoHome?: () => void;
}

export function CompletionSummary({ complete, snapshot, onGoHome }: CompletionSummaryProps) {
  const ballots = snapshot?.voteBallots ?? {};
  const outcome = snapshot?.finalOutcome ?? "UNSET";
  const sortedBallots = Object.entries(ballots).sort(
    ([, a], [, b]) => b.confidence - a.confidence,
  );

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
        {onGoHome && (
          <button
            onClick={onGoHome}
            className="mt-4 text-xs font-display tracking-wider text-accent hover:text-accent-dim transition-colors cursor-pointer"
          >
            START NEW DEBATE
          </button>
        )}
      </Panel>

      <Panel>
        <h3 className="font-display text-xs font-semibold text-muted tracking-[0.15em] mb-3">
          FINAL OUTCOME
        </h3>
        <p className="font-body text-sm text-success leading-relaxed whitespace-pre-wrap">
          {outcome}
        </p>
      </Panel>

      {sortedBallots.length > 0 && (
        <Panel>
          <h3 className="font-display text-xs font-semibold text-muted tracking-[0.15em] mb-3">
            BALLOTS ({sortedBallots.length})
          </h3>
          <div className="space-y-2">
            {sortedBallots.map(([agent, ballot]) => (
              <BallotCard key={agent} agent={agent} ballot={ballot} />
            ))}
          </div>
        </Panel>
      )}
    </div>
  );
}
