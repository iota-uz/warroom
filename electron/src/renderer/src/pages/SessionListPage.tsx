import { useEffect, useState } from "react";
import { Link } from "wouter";

interface SessionInfo {
  id: string;
  topic: string;
  status: string;
}

export function SessionListPage() {
  const [sessions, setSessions] = useState<SessionInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    window.electronAPI
      .listSessions()
      .then((data) => {
        const result = data as { sessions: SessionInfo[] };
        setSessions(result.sessions ?? []);
        setLoading(false);
      })
      .catch((err: Error) => {
        setError(err.message);
        setLoading(false);
      });
  }, []);

  return (
    <div className="min-h-screen bg-dot-grid relative">
      <div className="noise-overlay" />
      <div className="max-w-4xl mx-auto px-6 py-12">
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
                  <span
                    className={`ml-4 text-xs font-display tracking-wider px-2 py-1 rounded ${
                      s.status === "complete"
                        ? "bg-green-900/30 text-green-400"
                        : s.status === "error"
                          ? "bg-red-900/30 text-red-400"
                          : "bg-yellow-900/30 text-yellow-400"
                    }`}
                  >
                    {s.status.toUpperCase()}
                  </span>
                </div>
              </Link>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
