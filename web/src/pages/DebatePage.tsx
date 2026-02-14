import { useEffect, useRef } from "react";
import { useSearch } from "wouter";
import { useDebate } from "../hooks/useDebate";
import { DebateDashboard } from "../components/dashboard/DebateDashboard";

export function DebatePage() {
  const searchString = useSearch();
  const params = new URLSearchParams(searchString);
  const topic = params.get("topic") ?? undefined;
  const noDiscovery = params.get("noDiscovery") === "true";

  const { state, connect, answerUser } = useDebate({ noDiscovery });
  const connectedRef = useRef(false);

  useEffect(() => {
    if (connectedRef.current) return;
    connectedRef.current = true;
    connect(topic);
  }, [topic, connect]);

  return <DebateDashboard state={state} onAnswer={answerUser} />;
}
