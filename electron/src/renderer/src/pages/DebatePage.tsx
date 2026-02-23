import { useEffect } from "react";
import { useSearch, useLocation } from "wouter";
import { useDebate } from "../hooks/useDebate";
import { DebateDashboard } from "../components/dashboard/DebateDashboard";

export function DebatePage() {
  const searchString = useSearch();
  const [, navigate] = useLocation();
  const params = new URLSearchParams(searchString);
  const topic = params.get("topic") ?? undefined;
  const preset = params.get("preset") ?? undefined;
  const cheap = params.get("cheap") === "1";
  const resume = params.get("resume") ?? undefined;

  const { state, connect, answerUser, forceVote, operatorMessage, shutdown, reset, dismissError } =
    useDebate({ preset, cheap });

  // F13/F14: connect is now stable (no deps), so this effect only fires
  // when topic/resume actually change or on mount/unmount.
  useEffect(() => {
    connect(topic, resume);
    return () => {
      void window.electronAPI.debate.shutdown().catch((err) => {
        const msg = err instanceof Error ? err.message : "";
        if (!msg.includes("not running") && !msg.includes("terminated")) {
          console.error("[DebatePage] cleanup shutdown error:", err);
        }
      });
    };
  }, [topic, resume, connect]);

  // Warn the user before leaving during an active debate
  const isActive = state.connected && !state.complete && !state.error;
  useEffect(() => {
    if (!isActive) return;
    const handler = (event: BeforeUnloadEvent) => {
      event.preventDefault();
    };
    window.addEventListener("beforeunload", handler);
    return () => window.removeEventListener("beforeunload", handler);
  }, [isActive]);

  const handleShutdown = async () => {
    await shutdown();
    navigate("/");
  };

  const handleGoHome = () => {
    reset();
    navigate("/");
  };

  return (
    <DebateDashboard
      state={state}
      onAnswer={answerUser}
      onForceVote={forceVote}
      onOperatorMessage={operatorMessage}
      onShutdown={handleShutdown}
      onGoHome={handleGoHome}
      onDismissError={dismissError}
    />
  );
}
