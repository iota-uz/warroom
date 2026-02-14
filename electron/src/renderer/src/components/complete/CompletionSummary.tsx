import { Panel } from "../ui/Panel";
import type { CompleteData, StateSnapshot, VoteBallot } from "../../types/protocol";

interface CompletionSummaryProps {
  complete: CompleteData;
  snapshot: StateSnapshot | null;
  onGoHome?: () => void;
}

function BallotCard({ agent, ballot }: { agent: string; ballot: VoteBallot }) {
  return (
    <div className="bg-surface-2/50 rounded-md px-3 py-2.5 animate-slide-up">
      <div className="flex items-center justify-between mb-1.5">
        <span className="font-display text-xs font-semibold tracking-wider text-accent">
          {agent.toUpperCase()}
        </span>
        <span className="font-mono text-[10px] text-muted tabular-nums">
          {ballot.confidence}% confidence
        </span>
      </div>
      <div className="h-1.5 bg-base rounded-full overflow-hidden mb-2">
        <div
          className="h-full bg-success/70 rounded-full transition-all duration-700"
          style={{ width: `${ballot.confidence}%` }}
        />
      </div>
      <p className="font-mono text-sm text-success">{ballot.vote}</p>
      {ballot.reasoning && (
        <p className="text-[11px] text-muted font-body mt-1.5 leading-relaxed">
          {ballot.reasoning}
        </p>
      )}
    </div>
  );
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
