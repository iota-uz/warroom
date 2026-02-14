import { Panel } from "../ui/Panel";
import { Collapsible } from "../ui/Collapsible";
import { ROUND_NAMES } from "../../lib/models";
import type { CompleteData, StateSnapshot } from "../../types/protocol";

interface CompletionSummaryProps {
  complete: CompleteData;
  snapshot: StateSnapshot | null;
}

export function CompletionSummary({ complete, snapshot }: CompletionSummaryProps) {
  const summaries = snapshot?.roundSummaries ?? {};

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

      {/* Round summaries */}
      {Object.keys(summaries).length > 0 && (
        <Panel>
          <h3 className="font-display text-xs font-semibold text-muted tracking-[0.15em] mb-3">
            ROUND SUMMARIES
          </h3>
          <div className="space-y-1">
            {Object.entries(summaries)
              .sort(([a], [b]) => Number(a) - Number(b))
              .map(([round, summary]) => {
                const roundNum = Number(round);
                const roundName = ROUND_NAMES[roundNum] ?? `ROUND ${roundNum}`;
                return (
                  <Collapsible
                    key={round}
                    title={`R${roundNum}: ${roundName}`}
                    buttonClassName="text-xs"
                    panelClassName="text-xs"
                  >
                    {summary}
                  </Collapsible>
                );
              })}
          </div>
        </Panel>
      )}
    </div>
  );
}
