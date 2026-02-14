import { useEffect, useState } from "react";

interface SessionInfo {
  id: string;
  topic: string;
  status: string;
}

interface RoundData {
  name: string;
  results?: Record<string, string>;
  reasoning?: Record<string, string>;
  summary?: string;
}

interface SessionDetail {
  id: string;
  topic: string;
  status: string;
  preset?: string;
  created_at?: string;
  updated_at?: string;
  verdict?: string;
  cost_report?: string;
  rounds?: Record<string, RoundData> | null;
  summaries?: Record<string, string> | null;
}

export type { SessionInfo, SessionDetail, RoundData };

export function useSessionList() {
  const [sessions, setSessions] = useState<SessionInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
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

  return { sessions, loading, error };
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

  const getSummaries = (): [string, string][] => {
    if (!session) return [];

    if (session.rounds) {
      const entries: [string, string][] = [];
      for (const [round, rd] of Object.entries(session.rounds)) {
        const roundData = rd as RoundData;
        if (roundData.summary) {
          entries.push([round, roundData.summary]);
        }
      }
      return entries.sort(([a], [b]) => Number(a) - Number(b));
    }

    if (session.summaries) {
      return Object.entries(session.summaries).sort(
        ([a], [b]) => Number(a) - Number(b),
      );
    }

    return [];
  };

  return { session, loading, error, getSummaries };
}
