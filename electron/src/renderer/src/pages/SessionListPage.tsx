import { Link } from "wouter";
import { PageShell } from "../layouts/PageShell";
import { StatusBadge } from "../components/ui/StatusBadge";
import { useSessionList } from "../hooks/useSessions";

export function SessionListPage() {
  const { sessions, loading, error } = useSessionList();

  return (
    <PageShell>
      <div className="flex items-center justify-between mb-8">
        <h1 className="font-display font-bold text-3xl text-accent tracking-widest">
          SESSIONS
        </h1>
        <Link
          href="/"
          className="text-muted hover:text-text font-display text-sm tracking-wider transition-colors"
        >
          &larr; BACK
        </Link>
      </div>

      {loading && (
        <p className="text-muted font-body">Loading sessions...</p>
      )}

      {error && (
        <p className="text-red-400 font-body">Error: {error}</p>
      )}

      {!loading && !error && sessions.length === 0 && (
        <p className="text-subtle font-body">No sessions yet.</p>
      )}

      {!loading && !error && sessions.length > 0 && (
        <div className="space-y-3">
          {sessions.map((s) => (
            <Link
              key={s.id}
              href={`/sessions/${s.id}`}
              className="block bg-surface border border-border-dim rounded-lg px-5 py-4 hover:border-accent/50 transition-all duration-200"
            >
              <div className="flex items-center justify-between">
                <div className="min-w-0 flex-1">
                  <p className="text-text font-body truncate">
                    {s.topic || s.id}
                  </p>
                  <p className="text-subtle text-xs font-body mt-1">
                    {s.id}
                  </p>
                </div>
                <div className="ml-4">
                  <StatusBadge status={s.status} />
                </div>
              </div>
            </Link>
          ))}
        </div>
      )}
    </PageShell>
  );
}
