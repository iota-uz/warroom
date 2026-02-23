import { useEffect, useMemo, useState } from "react";
import { Link, useLocation } from "wouter";
import { PageShell } from "../layouts/PageShell";
import { StatusBadge } from "../components/ui/StatusBadge";
import { useSessionList } from "../hooks/useSessions";

export function SessionListPage() {
  const { sessions, loading, error, refresh } = useSessionList();
  const [, navigate] = useLocation();
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState<string>("all");

  useEffect(() => {
    const handleVisibility = () => {
      if (document.visibilityState === "visible") {
        refresh();
      }
    };
    document.addEventListener("visibilitychange", handleVisibility);
    return () => document.removeEventListener("visibilitychange", handleVisibility);
  }, [refresh]);

  const handleResume = (e: React.MouseEvent, sessionId: string) => {
    e.preventDefault();
    e.stopPropagation();
    navigate(`/debate?resume=${encodeURIComponent(sessionId)}`);
  };

  // F32: Filter sessions by search term and status
  const filtered = useMemo(() => {
    let result = sessions;
    if (search.trim()) {
      const q = search.toLowerCase();
      result = result.filter(
        (s) => (s.topic || "").toLowerCase().includes(q) || s.id.toLowerCase().includes(q),
      );
    }
    if (statusFilter !== "all") {
      result = result.filter((s) => s.status === statusFilter);
    }
    return result;
  }, [sessions, search, statusFilter]);

  return (
    <PageShell>
      <div className="flex items-center justify-between mb-8">
        <div className="flex items-center gap-4">
          <h1 className="font-display font-bold text-3xl text-accent tracking-widest">
            SESSIONS
          </h1>
          <button
            onClick={() => void window.electronAPI.openSessionsFolder()}
            className="text-[10px] font-display tracking-wider text-subtle hover:text-muted transition-colors cursor-pointer"
          >
            OPEN FOLDER
          </button>
          <button
            onClick={refresh}
            className="text-[10px] font-display tracking-wider text-subtle hover:text-muted transition-colors cursor-pointer"
          >
            REFRESH
          </button>
        </div>
        <Link
          href="/"
          className="text-muted hover:text-text font-display text-sm tracking-wider transition-colors"
        >
          &larr; BACK
        </Link>
      </div>

      {/* F32: Search and filter */}
      {sessions.length > 0 && (
        <div className="flex items-center gap-3 mb-6">
          <input
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Search sessions..."
            aria-label="Search sessions"
            className="flex-1 bg-surface border border-border-dim rounded-md px-3 py-2 text-sm text-text font-body placeholder:text-subtle focus:outline-none focus:ring-1 focus:ring-accent/50"
          />
          <select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
            aria-label="Filter by status"
            className="bg-surface border border-border-dim rounded-md px-3 py-2 text-sm text-text font-body focus:outline-none focus:ring-1 focus:ring-accent/50 cursor-pointer"
          >
            <option value="all">All</option>
            <option value="complete">Complete</option>
            <option value="in_progress">In Progress</option>
          </select>
        </div>
      )}

      {loading && (
        <p className="text-muted font-body">Loading sessions...</p>
      )}

      {error && (
        <p className="text-error font-body">Error: {error}</p>
      )}

      {!loading && !error && sessions.length === 0 && (
        <p className="text-subtle font-body">No sessions yet.</p>
      )}

      {!loading && !error && sessions.length > 0 && (
        <div className="space-y-3">
          {filtered.length === 0 && (
            <p className="text-subtle font-body">No sessions match your search.</p>
          )}
          {filtered.map((s) => (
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
                <div className="ml-4 flex items-center gap-3">
                  {s.status === "in_progress" && (
                    <button
                      onClick={(e) => handleResume(e, s.id)}
                      className="text-[10px] font-display tracking-wider text-accent hover:text-accent-dim transition-colors px-3 py-1.5 border border-accent/30 hover:border-accent/60 rounded-md cursor-pointer"
                    >
                      RESUME
                    </button>
                  )}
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
