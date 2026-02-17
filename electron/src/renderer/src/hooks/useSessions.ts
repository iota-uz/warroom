import { useCallback, useEffect, useState } from "react";
import type { TranscriptEvent, VoteBallot } from "../types/protocol";

interface SessionInfo {
  id: string;
  topic: string;
  status: string;
  createdAt?: string;
}

interface SessionDetail {
  id: string;
  topic: string;
  status: string;
  preset?: string;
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

export type { SessionInfo, SessionDetail };

export function useSessionList() {
  const [sessions, setSessions] = useState<SessionInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const fetchSessions = useCallback(() => {
    setLoading(true);
    setError(null);
    window.electronAPI
      .listSessions()
      .then((data) => {
        const result = data as { sessions: SessionInfo[] };
        setSessions(result.sessions ?? []);
        setLoading(false);
      })
      .catch((err: Error) => {
        setError(err.message);
        setLoading(false);
      });
  }, []);

  useEffect(() => {
    fetchSessions();
  }, [fetchSessions]);

  return { sessions, loading, error, refresh: fetchSessions };
}

export function useSessionDetail(id: string) {
  const [session, setSession] = useState<SessionDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    window.electronAPI
      .getSession(id)
      .then((data) => {
        setSession(data as SessionDetail);
        setLoading(false);
      })
      .catch((err: Error) => {
        setError(err.message);
        setLoading(false);
      });
  }, [id]);
  return { session, loading, error };
}
