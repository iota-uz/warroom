import { Link, useParams } from "wouter";
import { PageShell } from "../layouts/PageShell";
import { StatusBadge } from "../components/ui/StatusBadge";
import { Collapsible } from "../components/ui/Collapsible";
import { useSessionDetail } from "../hooks/useSessions";

function renderEventContent(content?: string, toolName?: string): string {
  if (toolName) return `${toolName}: ${content ?? ""}`.trim();
  return content ?? "";
}

export function SessionDetailPage() {
  const { id } = useParams<{ id: string }>();
  const { session, loading, error } = useSessionDetail(id!);
  const transcript = session?.chat?.transcript ?? [];
  const ballots = Object.entries(session?.chat?.vote_ballots ?? {});

  return (
    <PageShell>
      <div className="flex items-center justify-between mb-8">
        <Link
          href="/sessions"
          className="text-muted hover:text-text font-display text-sm tracking-wider transition-colors"
        >
          &larr; ALL SESSIONS
        </Link>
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
              title="BALLOTS"
              defaultOpen
              className="bg-surface border border-border-dim rounded-lg px-5 py-4 mb-4"
              buttonClassName="text-sm text-accent"
              panelClassName="text-sm text-text font-body leading-relaxed"
            >
              <div className="space-y-2">
                {ballots.map(([actor, ballot]) => (
                  <div key={actor}>
                    <span className="text-accent">{actor}</span>: {ballot.vote} ({ballot.confidence}%)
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
