import type { TranscriptEvent } from "../../types/protocol";

interface IntelFeedProps {
  transcript: TranscriptEvent[];
  logLines: string[];
}

export function IntelFeed({ transcript, logLines }: IntelFeedProps) {
  return (
    <aside className="w-70 border-l border-border-dim flex flex-col bg-surface/50">
      <div className="px-4 py-3 border-b border-border-dim">
        <h2 className="font-display text-[11px] font-semibold text-muted tracking-[0.2em]">
          INTEL FEED
        </h2>
      </div>

      <div className="flex-1 overflow-y-auto p-2 space-y-1">
        {transcript.length > 0 ? (
          transcript.slice(-40).map((ev) => (
            <div key={ev.id} className="px-3 py-2 rounded-md bg-surface-2/40">
              <div className="text-[10px] text-subtle font-mono mb-1">
                [{ev.turn}] {ev.actor || ev.role}
              </div>
              <div className="text-[11px] text-muted font-mono leading-relaxed whitespace-pre-wrap">
                {ev.content || ""}
              </div>
            </div>
          ))
        ) : (
          <p className="text-subtle text-xs italic px-3 py-2">
            Transcript events will appear here...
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
