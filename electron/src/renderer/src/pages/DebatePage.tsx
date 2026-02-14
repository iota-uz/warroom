import { useEffect, useRef } from "react";
import { useSearch } from "wouter";
import { useDebate } from "../hooks/useDebate";
import { DebateDashboard } from "../components/dashboard/DebateDashboard";

export function DebatePage() {
  const searchString = useSearch();
  const params = new URLSearchParams(searchString);
  const topic = params.get("topic") ?? undefined;

  const { state, connect, answerUser, forceVote, operatorMessage } = useDebate();
  const connectedRef = useRef(false);

  useEffect(() => {
    if (connectedRef.current) return;
    connectedRef.current = true;
    connect(topic);
  }, [topic, connect]);

  return (
    <DebateDashboard
      state={state}
      onAnswer={answerUser}
      onForceVote={forceVote}
      onOperatorMessage={operatorMessage}
    />
  );
}
