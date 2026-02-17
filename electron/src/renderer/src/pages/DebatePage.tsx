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

  useEffect(() => {
    connect(topic, resume);
    return () => {
      // Disconnect when route params change or component unmounts
      void window.electronAPI.debate.shutdown().catch(() => {});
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
