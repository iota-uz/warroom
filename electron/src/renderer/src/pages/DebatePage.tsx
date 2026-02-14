import { useEffect, useRef } from "react";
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
  const connectedRef = useRef(false);

  useEffect(() => {
    if (connectedRef.current) return;
    connectedRef.current = true;
    connect(topic, resume);
  }, [topic, resume, connect]);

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
