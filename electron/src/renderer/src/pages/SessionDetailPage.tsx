import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useParams, useLocation } from "wouter";
import { PageShell } from "../layouts/PageShell";
import { StatusBadge } from "../components/ui/StatusBadge";
import { BallotCard } from "../components/ui/BallotCard";
import { Collapsible } from "../components/ui/Collapsible";
import { transcriptToMarkdown, copyOrDownload } from "../lib/export";
import { useSessionDetail } from "../hooks/useSessions";

function renderEventContent(content?: string, toolName?: string): string {
  if (toolName) return `${toolName}: ${content ?? ""}`.trim();
  return content ?? "";
}

export function SessionDetailPage() {
  const { id } = useParams<{ id: string }>();
  const [, navigate] = useLocation();

  // All hooks must be called before any conditional returns (React Rules of Hooks)
  const { session, loading, error } = useSessionDetail(id ?? "");
  const [exportFlash, setExportFlash] = useState(false);
  const exportTimerRef = useRef<ReturnType<typeof setTimeout>>(undefined);

  useEffect(() => {
    return () => clearTimeout(exportTimerRef.current);
  }, []);

  const transcript = session?.chat?.transcript ?? [];
  const ballots = Object.entries(session?.chat?.vote_ballots ?? {}).sort(
    ([, a], [, b]) => b.confidence - a.confidence,
  );

  const handleExport = useCallback(async () => {
    if (!session) return;
    const md = transcriptToMarkdown(transcript, session.topic);
    const copied = await copyOrDownload(md, `warroom-${session.id}.md`);
    if (copied) {
      setExportFlash(true);
      clearTimeout(exportTimerRef.current);
      exportTimerRef.current = setTimeout(() => setExportFlash(false), 2000);
    }
  }, [session, transcript]);

  // F17: Guard against undefined id — after all hooks
  if (!id) {
    navigate("/sessions");
    return null;
  }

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
              onClick={() => navigate(`/debate?resume=${encodeURIComponent(id)}`)}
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
        <p className="text-error font-body">Error: {error}</p>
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
              <div className="space-y-2">
                {ballots.map(([agent, ballot]) => (
                  <BallotCard key={agent} agent={agent} ballot={ballot} />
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
