import { useState } from "react";
import { Link, useParams, useLocation } from "wouter";
import { PageShell } from "../layouts/PageShell";
import { StatusBadge } from "../components/ui/StatusBadge";
import { Collapsible } from "../components/ui/Collapsible";
import { useSessionDetail, type TranscriptEvent } from "../hooks/useSessions";

function renderEventContent(content?: string, toolName?: string): string {
  if (toolName) return `${toolName}: ${content ?? ""}`.trim();
  return content ?? "";
}

function sessionToMarkdown(
  topic: string,
  transcript: TranscriptEvent[],
): string {
  const lines: string[] = [`# War Room: ${topic}`, ""];
  for (const ev of transcript) {
    const actor = ev.actor || ev.role;
    const content = (ev.content ?? "").trim();
    const prefix = ev.toolName ? `[${ev.toolName}] ` : "";
    lines.push(`**${actor.toUpperCase()}** (turn ${ev.turn})${prefix}`);
    if (content) lines.push(content);
    lines.push("");
  }
  return lines.join("\n");
}

export function SessionDetailPage() {
  const { id } = useParams<{ id: string }>();
  const [, navigate] = useLocation();
  const { session, loading, error } = useSessionDetail(id!);
  const transcript = session?.chat?.transcript ?? [];
  const ballots = Object.entries(session?.chat?.vote_ballots ?? {}).sort(
    ([, a], [, b]) => b.confidence - a.confidence,
  );
  const [exportFlash, setExportFlash] = useState(false);

  const handleExport = async () => {
    if (!session) return;
    const md = sessionToMarkdown(session.topic, transcript);
    try {
      await navigator.clipboard.writeText(md);
      setExportFlash(true);
      setTimeout(() => setExportFlash(false), 2000);
    } catch {
      const blob = new Blob([md], { type: "text/markdown" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `warroom-${session.id}.md`;
      a.click();
      URL.revokeObjectURL(url);
    }
  };

  const canResume = session?.status === "in_progress";

  return (
    <PageShell>
      <div className="flex items-center justify-between mb-8">
        <Link
          href="/sessions"
          className="text-muted hover:text-text font-display text-sm tracking-wider transition-colors"
        >
          &larr; ALL SESSIONS
        </Link>
        <div className="flex items-center gap-3">
          {transcript.length > 0 && (
            <button
              onClick={() => void handleExport()}
              className="text-[10px] font-display tracking-wider text-subtle hover:text-muted transition-colors cursor-pointer"
            >
              {exportFlash ? "COPIED!" : "EXPORT MD"}
            </button>
          )}
          {canResume && (
            <button
              onClick={() => navigate(`/debate?resume=${encodeURIComponent(id!)}`)}
              className="text-[10px] font-display tracking-wider text-accent hover:text-accent-dim transition-colors px-3 py-1.5 border border-accent/30 hover:border-accent/60 rounded-md cursor-pointer"
            >
              RESUME
            </button>
          )}
        </div>
      </div>

      {loading && (
        <p className="text-muted font-body">Loading session...</p>
      )}

      {error && (
        <p className="text-red-400 font-body">Error: {error}</p>
      )}

      {session && (
        <>
          <div className="mb-8">
            <h1 className="font-display font-bold text-2xl text-accent tracking-widest mb-2">
              {session.topic || session.id}
            </h1>
            <div className="flex items-center gap-3">
              <span className="text-subtle text-xs font-body">
                {session.id}
              </span>
              <StatusBadge status={session.status} />
            </div>
          </div>

          {session.chat?.final_outcome && (
            <Collapsible
              title="FINAL OUTCOME"
              defaultOpen
              className="bg-surface border border-border-dim rounded-lg px-5 py-4 mb-4"
              buttonClassName="text-sm text-accent"
              panelClassName="text-sm text-text font-body leading-relaxed"
            >
              {session.chat.final_outcome}
            </Collapsible>
          )}

          {ballots.length > 0 && (
            <Collapsible
              title={`BALLOTS (${ballots.length})`}
              defaultOpen
              className="bg-surface border border-border-dim rounded-lg px-5 py-4 mb-4"
              buttonClassName="text-sm text-accent"
              panelClassName="text-sm text-text font-body leading-relaxed"
            >
              <div className="space-y-3">
                {ballots.map(([actor, ballot]) => (
                  <div key={actor} className="bg-surface-2/50 rounded-md px-3 py-2">
                    <div className="flex items-center justify-between mb-1">
                      <span className="text-accent font-display text-xs tracking-wider">
                        {actor.toUpperCase()}
                      </span>
                      <span className="font-mono text-[10px] text-muted">
                        {ballot.confidence}%
                      </span>
                    </div>
                    <div className="h-1.5 bg-base rounded-full overflow-hidden mb-1.5">
                      <div
                        className="h-full bg-success/70 rounded-full"
                        style={{ width: `${ballot.confidence}%` }}
                      />
                    </div>
                    <p className="font-mono text-xs text-success">{ballot.vote}</p>
                    {ballot.reasoning && (
                      <p className="text-[11px] text-muted font-body mt-1">
                        {ballot.reasoning}
                      </p>
                    )}
                  </div>
                ))}
              </div>
            </Collapsible>
          )}

          {transcript.length > 0 ? (
            <div className="space-y-4">
              {transcript.map((ev) => (
                <Collapsible
                  key={ev.id}
                  title={`TURN ${ev.turn} \u2014 ${(ev.actor || ev.role).toUpperCase()}`}
                  defaultOpen
                  className="bg-surface border border-border-dim rounded-lg px-5 py-4"
                  buttonClassName="text-sm text-accent"
                  panelClassName="text-sm text-text font-body leading-relaxed whitespace-pre-wrap"
                >
                  {renderEventContent(ev.content, ev.toolName)}
                </Collapsible>
              ))}
            </div>
          ) : (
            <p className="text-subtle font-body">No transcript events available.</p>
          )}
        </>
      )}
    </PageShell>
  );
}
