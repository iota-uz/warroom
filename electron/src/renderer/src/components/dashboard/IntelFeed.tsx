import { Collapsible } from "../ui/Collapsible";
import { ROUND_NAMES } from "../../lib/models";

interface IntelFeedProps {
  summaries: Record<string, string>;
  logLines: string[];
}

export function IntelFeed({ summaries, logLines }: IntelFeedProps) {
  return (
    <aside className="w-70 border-l border-border-dim flex flex-col bg-surface/50">
      <div className="px-4 py-3 border-b border-border-dim">
        <h2 className="font-display text-[11px] font-semibold text-muted tracking-[0.2em]">
          INTEL FEED
        </h2>
      </div>

      <div className="flex-1 overflow-y-auto p-2 space-y-1">
        {Object.keys(summaries).length > 0 ? (
          Object.entries(summaries)
            .sort(([a], [b]) => Number(a) - Number(b))
            .map(([round, summary]) => {
              const roundNum = Number(round);
              const roundName = ROUND_NAMES[roundNum] ?? `R${roundNum}`;
              return (
                <Collapsible key={round} title={`R${roundNum}: ${roundName}`}>
                  {summary}
                </Collapsible>
              );
            })
        ) : (
          <p className="text-subtle text-xs italic px-3 py-2">
            Round summaries will appear here...
          </p>
        )}
      </div>

      {/* Log lines */}
      {logLines.length > 0 && (
        <div className="border-t border-border-dim max-h-40 overflow-y-auto">
          <div className="px-4 py-2">
            <h3 className="font-display text-[10px] font-semibold text-subtle tracking-wider mb-1">
              LOG
            </h3>
            {logLines.slice(-20).map((line, i) => (
              <div
                key={i}
                className="text-[10px] text-subtle font-mono truncate"
              >
                {line}
              </div>
            ))}
          </div>
        </div>
      )}
    </aside>
  );
}
