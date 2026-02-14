import { useEffect, useState } from "react";
import { Link, useParams } from "wouter";

interface RoundData {
  name: string;
  results?: Record<string, string>;
  reasoning?: Record<string, string>;
  summary?: string;
}

interface SessionDetail {
  id: string;
  topic: string;
  status: string;
  preset?: string;
  created_at?: string;
  updated_at?: string;
  verdict?: string;
  cost_report?: string;
  // New format: rounds keyed by number.
  rounds?: Record<string, RoundData> | null;
  // Legacy format: summaries separate.
  summaries?: Record<string, string> | null;
}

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
  const [session, setSession] = useState<SessionDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    fetch(`/api/v1/sessions/${id}`)
      .then((r) => {
        if (!r.ok) throw new Error(`Session not found (${r.status})`);
        return r.json();
      })
      .then((data) => {
        setSession(data);
        setLoading(false);
      })
      .catch((err) => {
        setError(err.message);
        setLoading(false);
      });
  }, [id]);

  // Extract summaries from either new or legacy format.
  const getSummaries = (): [string, string][] => {
    if (!session) return [];

    // New format: summaries are inside each round.
    if (session.rounds) {
      const entries: [string, string][] = [];
      for (const [round, rd] of Object.entries(session.rounds)) {
        const roundData = rd as RoundData;
        if (roundData.summary) {
          entries.push([round, roundData.summary]);
        }
      }
      return entries.sort(([a], [b]) => Number(a) - Number(b));
    }

    // Legacy format: separate summaries object.
    if (session.summaries) {
      return Object.entries(session.summaries).sort(
        ([a], [b]) => Number(a) - Number(b),
      );
    }

    return [];
  };

  const summaries = session ? getSummaries() : [];

  return (
    <div className="min-h-screen bg-dot-grid relative">
      <div className="noise-overlay" />
      <div className="max-w-4xl mx-auto px-6 py-12">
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
                <span
                  className={`text-xs font-display tracking-wider px-2 py-1 rounded ${
                    session.status === "complete"
                      ? "bg-green-900/30 text-green-400"
                      : session.status === "error"
                        ? "bg-red-900/30 text-red-400"
                        : "bg-yellow-900/30 text-yellow-400"
                  }`}
                >
                  {session.status.toUpperCase()}
                </span>
              </div>
            </div>

            {summaries.length > 0 && (
              <div className="space-y-4">
                {summaries.map(([round, summary]) => (
                  <div
                    key={round}
                    className="bg-surface border border-border-dim rounded-lg px-5 py-4"
                  >
                    <h3 className="font-display font-semibold text-sm text-accent tracking-wider mb-2">
                      ROUND {round} &mdash;{" "}
                      {ROUND_LABELS[round] ?? `Round ${round}`}
                    </h3>
                    <p className="text-text font-body text-sm whitespace-pre-wrap leading-relaxed">
                      {summary}
                    </p>
                  </div>
                ))}
              </div>
            )}

            {summaries.length === 0 && (
              <p className="text-subtle font-body">
                No round summaries available.
              </p>
            )}
          </>
        )}
      </div>
    </div>
  );
}
