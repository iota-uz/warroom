import { useEffect, useState } from "react";
import { Link, useLocation } from "wouter";
import { PageShell } from "../../layouts/PageShell";

interface PresetInfo {
  id: string;
  name: string;
  description: string;
}

interface ConfigData {
  presets: PresetInfo[];
  hasAPIKey: boolean;
}

export function LandingScreen() {
  const [topic, setTopic] = useState("");
  const [preset, setPreset] = useState("");
  const [cheap, setCheap] = useState(false);
  const [showOptions, setShowOptions] = useState(false);
  const [config, setConfig] = useState<ConfigData | null>(null);
  const [configError, setConfigError] = useState(false);
  const [, navigate] = useLocation();

  useEffect(() => {
    window.electronAPI
      .getConfig()
      .then((data) => setConfig(data as ConfigData))
      .catch(() => setConfigError(true));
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

  const presets = config?.presets ?? [];
  // If config fetch failed, assume key is missing (fail-safe).
  const hasAPIKey = configError ? false : (config?.hasAPIKey ?? true);

  return (
    <PageShell maxWidth="2xl" centered>
      <div className="w-full animate-fade-in">
        {/* Logo */}
        <div className="text-center mb-12">
          <h1 className="font-display font-bold text-5xl md:text-6xl text-accent tracking-[0.3em] mb-4">
            WAR ROOM
          </h1>
          <p className="font-body text-muted text-lg tracking-wide">
            Six equal agents. One shared room. One final vote.
          </p>
        </div>

        {/* Connection / API key warning */}
        {configError && (
          <div className="mb-6 px-4 py-3 bg-error/10 border border-error/30 rounded-lg text-center">
            <p className="text-error text-sm font-body">
              Could not connect to the backend. The Go process may not be running.
            </p>
          </div>
        )}
        {!configError && !hasAPIKey && (
          <div className="mb-6 px-4 py-3 bg-error/10 border border-error/30 rounded-lg text-center">
            <p className="text-error text-sm font-body">
              No API key detected. Set <code className="font-mono text-xs bg-surface-2 px-1 py-0.5 rounded">OPENROUTER_API_KEY</code> environment variable before starting.
            </p>
          </div>
        )}

        {/* Input */}
        <div className="mb-4">
          <textarea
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
            <span className={`ml-1 inline-block transition-transform duration-200 ${showOptions ? "rotate-180" : ""}`}>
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

        {/* Sessions link */}
        <div className="text-center mt-8">
          <Link
            href="/sessions"
            className="text-subtle hover:text-muted text-sm font-display tracking-wider transition-colors"
          >
            VIEW PAST SESSIONS
          </Link>
        </div>

        {/* Subtle footer */}
        <p className="text-center text-subtle text-xs mt-12 tracking-wide">
          CHAT-ROOM MULTI-LLM DECISION ENGINE
        </p>
      </div>
    </PageShell>
  );
}
