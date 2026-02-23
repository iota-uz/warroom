import { useEffect, useRef, useState } from "react";
import { Link, useLocation } from "wouter";
import { PageShell } from "../../layouts/PageShell";
import { StatusBadge } from "../ui/StatusBadge";
import { useSessionList } from "../../hooks/useSessions";
import { listenForUpdateDownloaded } from "../../hooks/useNotifications";

interface PresetInfo {
  id: string;
  name: string;
  description: string;
}

interface ConfigData {
  presets: PresetInfo[];
  hasAPIKey: boolean;
}

const MAX_RECENT_SESSIONS = 5;

function formatDate(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (isNaN(d.getTime())) return "";
  return d.toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
    year: "numeric",
  });
}

export function LandingScreen() {
  const [topic, setTopic] = useState("");
  const [preset, setPreset] = useState("");
  const [cheap, setCheap] = useState(false);
  const [showOptions, setShowOptions] = useState(false);
  const [config, setConfig] = useState<ConfigData | null>(null);
  const [configError, setConfigError] = useState(false);
  const [updateReady, setUpdateReady] = useState<string | null>(null);
  const [, navigate] = useLocation();
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  const { sessions, loading: sessionsLoading } = useSessionList();
  const recentSessions = sessions.slice(0, MAX_RECENT_SESSIONS);

  // F19: Retry config fetch with backoff for cold-start race
  useEffect(() => {
    let cancelled = false;
    const fetchConfig = async (retriesLeft: number, delayMs: number) => {
      try {
        const data = await window.electronAPI.getConfig();
        if (!cancelled) {
          setConfig(data as ConfigData);
          setConfigError(false);
        }
      } catch {
        if (!cancelled && retriesLeft > 0) {
          await new Promise((r) => setTimeout(r, delayMs));
          if (!cancelled) await fetchConfig(retriesLeft - 1, delayMs * 2);
        } else if (!cancelled) {
          setConfigError(true);
        }
      }
    };
    void fetchConfig(3, 1000);
    return () => { cancelled = true; };
  }, []);

  const handleSubmit = () => {
    if (topic.trim()) {
      const params = new URLSearchParams();
      params.set("topic", topic.trim());
      if (preset) params.set("preset", preset);
      if (cheap) params.set("cheap", "1");
      navigate(`/debate?${params.toString()}`);
    }
  };

  const handleReuse = (sessionTopic: string) => {
    setTopic(sessionTopic);
    textareaRef.current?.focus();
  };

  const handleResume = (e: React.MouseEvent, sessionId: string) => {
    e.preventDefault();
    e.stopPropagation();
    navigate(`/debate?resume=${encodeURIComponent(sessionId)}`);
  };

  // F09: Listen for update-downloaded events
  useEffect(() => {
    return listenForUpdateDownloaded((version) => setUpdateReady(version));
  }, []);

  const presets = config?.presets ?? [];
  const hasAPIKey = configError ? false : (config?.hasAPIKey ?? true);
  const hasSessions = !sessionsLoading && recentSessions.length > 0;

  return (
    <PageShell maxWidth="2xl" centered={!hasSessions}>
      <div className={`w-full animate-fade-in ${hasSessions ? "pt-14" : ""}`}>
        {/* Logo */}
        <div className="text-center mb-12">
          <h1 className="font-display font-bold text-5xl md:text-6xl text-accent tracking-[0.3em] mb-4">
            WAR ROOM
          </h1>
          <p className="font-body text-muted text-lg tracking-wide">
            Six equal agents. One shared room. One final vote.
          </p>
        </div>

        {/* F09: Update available banner */}
        {updateReady && (
          <div className="mb-6 px-4 py-3 bg-success/10 border border-success/30 rounded-lg text-center">
            <p className="text-success text-sm font-body">
              Version {updateReady} is ready. Restart the app to apply the update.
            </p>
          </div>
        )}

        {/* Connection / API key warning */}
        {configError && (
          <div className="mb-6 px-4 py-3 bg-error/10 border border-error/30 rounded-lg text-center">
            <p className="text-error text-sm font-body">
              Could not connect to the backend. The Go process may not be running.
            </p>
          </div>
        )}
        {!configError && !hasAPIKey && (
          <div className="mb-6 px-4 py-3 bg-error/10 border border-error/30 rounded-lg">
            <p className="text-error text-sm font-body mb-2 text-center">
              No API key detected.
            </p>
            <div className="flex items-center gap-2">
              <input
                type="password"
                placeholder="Enter your OpenRouter API key"
                aria-label="OpenRouter API key"
                className="flex-1 bg-base border border-border-dim rounded-md px-3 py-2 text-sm text-text font-mono placeholder:text-subtle focus:outline-none focus:ring-1 focus:ring-accent/50"
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    const val = (e.target as HTMLInputElement).value.trim();
                    if (val) {
                      void window.electronAPI.setApiKey(val).then(() => {
                        setConfig((prev) => prev ? { ...prev, hasAPIKey: true } : prev);
                        setConfigError(false);
                      }).catch(() => {
                        setConfigError(true);
                      });
                    }
                  }
                }}
              />
              <span className="text-[10px] text-subtle font-body">Press Enter to save</span>
            </div>
          </div>
        )}

        {/* Input */}
        <div className="mb-4">
          <textarea
            ref={textareaRef}
            value={topic}
            onChange={(e) => setTopic(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.shiftKey) {
                e.preventDefault();
                handleSubmit();
              }
            }}
            aria-label="Enter your strategic question"
            placeholder="Enter your strategic question..."
            rows={3}
            className="w-full bg-surface border border-border-dim rounded-lg px-5 py-4 text-text font-body text-lg placeholder:text-subtle focus:outline-none focus:ring-2 focus:ring-accent/50 focus:border-accent/50 transition-all duration-300 resize-none"
          />
        </div>

        {/* Options toggle */}
        <div className="mb-6">
          <button
            onClick={() => setShowOptions(!showOptions)}
            className="text-subtle hover:text-muted text-xs font-display tracking-wider transition-colors cursor-pointer"
          >
            {showOptions ? "HIDE OPTIONS" : "OPTIONS"}
            <span aria-hidden="true" className={`ml-1 inline-block transition-transform duration-200 ${showOptions ? "rotate-180" : ""}`}>
              &#x25BC;
            </span>
          </button>

          {showOptions && (
            <div className="mt-3 space-y-3 animate-fade-in">
              {/* Preset selector */}
              {presets.length > 0 && (
                <div>
                  <label className="block text-[11px] font-display text-muted tracking-[0.15em] mb-1.5">
                    PRESET
                  </label>
                  <select
                    value={preset}
                    onChange={(e) => setPreset(e.target.value)}
                    className="w-full bg-surface border border-border-dim rounded-md px-3 py-2 text-sm text-text font-body focus:outline-none focus:ring-1 focus:ring-accent/50 cursor-pointer"
                  >
                    <option value="">Default (Strategy)</option>
                    {presets.map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name} — {p.description}
                      </option>
                    ))}
                  </select>
                </div>
              )}

              {/* Cheap mode */}
              <label className="flex items-center gap-3 cursor-pointer">
                <input
                  type="checkbox"
                  checked={cheap}
                  onChange={(e) => setCheap(e.target.checked)}
                  className="accent-accent w-4 h-4"
                />
                <div>
                  <span className="text-sm text-text font-body">Cheap mode</span>
                  <p className="text-[11px] text-subtle font-body">
                    Use budget-friendly models for faster, lower-cost debates
                  </p>
                </div>
              </label>
            </div>
          )}
        </div>

        {/* CTAs */}
        <div className="flex items-center gap-4 justify-center">
          <button
            onClick={handleSubmit}
            disabled={!topic.trim()}
            className="bg-accent hover:bg-accent-dim text-base font-display font-bold tracking-widest px-8 py-3 rounded-lg transition-all duration-200 disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer"
          >
            START
          </button>
        </div>

        {/* Recent sessions */}
        {hasSessions && (
          <div className="mt-12">
            <div className="flex items-center justify-between mb-4">
              <h2 className="font-display text-xs font-bold text-muted tracking-[0.2em]">
                RECENT SESSIONS
              </h2>
              <Link
                href="/sessions"
                className="text-subtle hover:text-muted text-[11px] font-display tracking-wider transition-colors"
              >
                VIEW ALL
              </Link>
            </div>

            <div className="space-y-2">
              {recentSessions.map((s) => (
                <Link
                  key={s.id}
                  href={`/sessions/${s.id}`}
                  className="block bg-surface border border-border-dim rounded-lg px-4 py-3 hover:border-accent/50 transition-all duration-200"
                >
                  <div className="flex items-center justify-between gap-3">
                    <div className="min-w-0 flex-1">
                      <p className="text-text font-body text-sm truncate">
                        {s.topic || s.id}
                      </p>
                      <p className="text-subtle text-[11px] font-body mt-0.5">
                        {formatDate(s.createdAt)}
                      </p>
                    </div>
                    <div className="flex items-center gap-2 shrink-0">
                      {s.status === "in_progress" && (
                        <button
                          onClick={(e) => handleResume(e, s.id)}
                          className="text-[10px] font-display tracking-wider text-accent hover:text-accent-dim transition-colors px-2.5 py-1 border border-accent/30 hover:border-accent/60 rounded-md cursor-pointer"
                        >
                          RESUME
                        </button>
                      )}
                      {s.status !== "in_progress" && s.topic && (
                        <button
                          onClick={(e) => {
                            e.preventDefault();
                            e.stopPropagation();
                            handleReuse(s.topic);
                          }}
                          className="text-[10px] font-display tracking-wider text-subtle hover:text-muted transition-colors px-2.5 py-1 border border-border-dim hover:border-muted/40 rounded-md cursor-pointer"
                        >
                          REUSE
                        </button>
                      )}
                      <StatusBadge status={s.status} />
                    </div>
                  </div>
                </Link>
              ))}
            </div>
          </div>
        )}

        {/* Sessions link — only show when no recent sessions loaded yet */}
        {!hasSessions && !sessionsLoading && (
          <div className="text-center mt-8">
            <Link
              href="/sessions"
              className="text-subtle hover:text-muted text-sm font-display tracking-wider transition-colors"
            >
              VIEW PAST SESSIONS
            </Link>
          </div>
        )}

        {/* Subtle footer */}
        <p className="text-center text-subtle text-xs mt-12 pb-8 tracking-wide">
          CHAT-ROOM MULTI-LLM DECISION ENGINE
        </p>
      </div>
    </PageShell>
  );
}
