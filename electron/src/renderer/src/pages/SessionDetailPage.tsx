import { Link, useParams } from "wouter";
import { PageShell } from "../layouts/PageShell";
import { StatusBadge } from "../components/ui/StatusBadge";
import { Collapsible } from "../components/ui/Collapsible";
import { useSessionDetail } from "../hooks/useSessions";

const ROUND_LABELS: Record<string, string> = {
  "0": "Research",
  "1": "Pitch",
  "2": "Challenge",
  "3": "Convergence",
  "4": "Synthesis",
  "5": "Vote",
};

export function SessionDetailPage() {
  const { id } = useParams<{ id: string }>();
  const { session, loading, error, getSummaries } = useSessionDetail(id!);

  const summaries = getSummaries();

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

          {summaries.length > 0 ? (
            <div className="space-y-4">
              {summaries.map(([round, summary]) => (
                <Collapsible
                  key={round}
                  title={`ROUND ${round} \u2014 ${ROUND_LABELS[round] ?? `Round ${round}`}`}
                  defaultOpen
                  className="bg-surface border border-border-dim rounded-lg px-5 py-4"
                  buttonClassName="text-sm text-accent"
                  panelClassName="text-sm text-text font-body leading-relaxed"
                >
                  {summary}
                </Collapsible>
              ))}
            </div>
          ) : (
            <p className="text-subtle font-body">
              No round summaries available.
            </p>
          )}
        </>
      )}
    </PageShell>
  );
}
