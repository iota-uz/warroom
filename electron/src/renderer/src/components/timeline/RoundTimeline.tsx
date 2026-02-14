import { ROUND_NAMES } from "../../lib/models";

interface RoundTimelineProps {
  currentRound: number;
  modelsTotal?: number;
  modelsDone?: number;
  phase?: string;
  roundCount?: number;
}

export function RoundTimeline({ currentRound, modelsTotal, modelsDone, phase, roundCount }: RoundTimelineProps) {
  const names = roundCount && roundCount !== ROUND_NAMES.length
    ? ROUND_NAMES.slice(0, roundCount)
    : ROUND_NAMES;

  return (
    <div className="flex items-center gap-1 px-4 py-3 border-b border-border-dim overflow-x-auto">
      {names.map((name, i) => {
        const isComplete = i < currentRound;
        const isCurrent = i === currentRound;
        const showProgress = isCurrent && phase === "round" && modelsTotal != null && modelsTotal > 0;

        return (
          <div
            key={name}
            className={`flex-1 min-w-0 text-center px-2 py-1.5 rounded text-[10px] font-display font-semibold tracking-wider transition-all duration-500 ${
              isComplete
                ? "bg-accent/20 text-accent"
                : isCurrent
                  ? "bg-accent/10 text-accent ring-1 ring-accent/50"
                  : "bg-surface-2 text-subtle"
            }`}
          >
            <span className="truncate block">
              {name}
              {showProgress && (
                <span className="ml-1 text-[9px] opacity-70">
                  {modelsDone}/{modelsTotal}
                </span>
              )}
            </span>
          </div>
        );
      })}
    </div>
  );
}
