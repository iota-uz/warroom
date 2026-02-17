import { useState } from "react";
import { Link, useLocation } from "wouter";

export function LandingScreen() {
  const [topic, setTopic] = useState("");
  const [, navigate] = useLocation();

  const handleSubmit = () => {
    if (topic.trim()) {
      navigate(`/debate?topic=${encodeURIComponent(topic.trim())}`);
    }
  };

  const handleDiscovery = () => {
    navigate("/debate");
  };

  return (
    <div className="min-h-screen bg-dot-grid flex items-center justify-center relative">
      <div className="noise-overlay" />
      <div className="w-full max-w-2xl px-6 animate-fade-in">
        {/* Logo */}
        <div className="text-center mb-12">
          <h1 className="font-display font-bold text-5xl md:text-6xl text-accent tracking-[0.3em] mb-4">
            WAR ROOM
          </h1>
          <p className="font-body text-muted text-lg tracking-wide">
            Six models. Six rounds. One verdict.
          </p>
        </div>

        {/* Input */}
        <div className="mb-6">
          <input
            type="text"
            value={topic}
            onChange={(e) => setTopic(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") handleSubmit();
            }}
            placeholder="Enter your strategic question..."
            className="w-full bg-surface border border-border-dim rounded-lg px-5 py-4 text-text font-body text-lg placeholder:text-subtle focus:outline-none focus:ring-2 focus:ring-accent/50 focus:border-accent/50 transition-all duration-300"
          />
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
          <button
            onClick={handleDiscovery}
            className="border border-border-bright text-muted hover:text-text hover:border-accent/50 font-display font-semibold tracking-wider px-6 py-3 rounded-lg transition-all duration-200 cursor-pointer"
          >
            DISCOVERY MODE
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
          MULTI-LLM STRATEGY DEBATE ENGINE
        </p>
      </div>
    </div>
  );
}
