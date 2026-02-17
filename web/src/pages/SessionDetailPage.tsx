import { useEffect, useState } from "react";
import { Link, useParams } from "wouter";

interface VoteBallot {
  vote: string;
  confidence: number;
  reasoning?: string;
}

interface TranscriptEvent {
  id: string;
  turn: number;
  role: string;
  actor?: string;
  content?: string;
  toolName?: string;
  createdAt: string;
}

interface SessionDetail {
  id: string;
  topic: string;
  status: string;
  created_at?: string;
  updated_at?: string;
  cost_report?: string;
  chat?: {
    transcript?: TranscriptEvent[];
    final_outcome?: string;
    vote_ballots?: Record<string, VoteBallot>;
    total_cost?: number;
  };
}

function renderEventContent(ev: TranscriptEvent): string {
  if (ev.toolName) {
    return `${ev.toolName}: ${ev.content ?? ""}`.trim();
  }
  return ev.content ?? "";
}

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

  const transcript = session?.chat?.transcript ?? [];
  const ballots = Object.entries(session?.chat?.vote_ballots ?? {});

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

        {loading && <p className="text-muted font-body">Loading session...</p>}
        {error && <p className="text-red-400 font-body">Error: {error}</p>}

        {session && (
          <>
            <div className="mb-8">
              <h1 className="font-display font-bold text-2xl text-accent tracking-widest mb-2">
                {session.topic || session.id}
              </h1>
              <div className="flex items-center gap-3">
                <span className="text-subtle text-xs font-body">{session.id}</span>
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

            {session.chat?.final_outcome && (
              <div className="bg-surface border border-border-dim rounded-lg px-5 py-4 mb-4">
                <h3 className="font-display font-semibold text-sm text-accent tracking-wider mb-2">
                  FINAL OUTCOME
                </h3>
                <p className="text-text font-body text-sm whitespace-pre-wrap leading-relaxed">
                  {session.chat.final_outcome}
                </p>
              </div>
            )}

            {ballots.length > 0 && (
              <div className="bg-surface border border-border-dim rounded-lg px-5 py-4 mb-4">
                <h3 className="font-display font-semibold text-sm text-accent tracking-wider mb-2">
                  BALLOTS
                </h3>
                <div className="space-y-2">
                  {ballots.map(([actor, ballot]) => (
                    <div key={actor} className="text-sm font-body text-text">
                      <span className="text-accent">{actor}</span>: {ballot.vote} ({ballot.confidence}%)
                    </div>
                  ))}
                </div>
              </div>
            )}

            {transcript.length > 0 ? (
              <div className="space-y-3">
                {transcript.map((ev) => (
                  <div key={ev.id} className="bg-surface border border-border-dim rounded-lg px-5 py-4">
                    <div className="text-xs text-subtle font-body mb-1">
                      Turn {ev.turn} • {(ev.actor || ev.role).toUpperCase()}
                    </div>
                    <p className="text-text font-body text-sm whitespace-pre-wrap leading-relaxed">
                      {renderEventContent(ev)}
                    </p>
                  </div>
                ))}
              </div>
            ) : (
              <p className="text-subtle font-body">No transcript events available.</p>
            )}
          </>
        )}
      </div>
    </div>
  );
}
