import { useCallback, useEffect, useRef, useState } from "react";
import type {
  AskUserData,
  CompleteData,
  ErrorData,
  RoundCompleteData,
  ServerMsg,
  StateSnapshot,
  StreamData,
} from "../types/protocol";

export interface DebateState {
  connected: boolean;
  snapshot: StateSnapshot | null;
  askUser: AskUserData | null;
  complete: CompleteData | null;
  error: string | null;
  streamTypes: Record<string, "content" | "tool">;
}

interface UseDebateOptions {
  preset?: string;
  noDiscovery?: boolean;
}

export function useDebate(opts: UseDebateOptions = {}) {
  const [state, setState] = useState<DebateState>({
    connected: false,
    snapshot: null,
    askUser: null,
    complete: null,
    error: null,
    streamTypes: {},
  });
  const wsRef = useRef<WebSocket | null>(null);

  const connect = useCallback(
    (topic?: string) => {
      if (wsRef.current) {
        wsRef.current.close();
      }

      const params = new URLSearchParams();
      if (topic) params.set("topic", topic);
      if (opts.preset) params.set("preset", opts.preset);
      if (opts.noDiscovery) params.set("noDiscovery", "true");

      const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
      const url = `${protocol}//${window.location.host}/ws?${params}`;
      const ws = new WebSocket(url);
      wsRef.current = ws;

      ws.onopen = () => {
        setState((s) => ({ ...s, connected: true, error: null }));
      };

      ws.onclose = () => {
        setState((s) => ({ ...s, connected: false }));
        wsRef.current = null;
      };

      ws.onerror = () => {
        setState((s) => ({ ...s, error: "WebSocket connection failed" }));
      };

      ws.onmessage = (event) => {
        const msg = JSON.parse(event.data) as ServerMsg;
        switch (msg.type) {
          case "state": {
            // Preserve askUser if it's currently active — state broadcasts
            // arrive concurrently and must not dismiss the overlay mid-answer.
            // Preserve streamTypes — state broadcasts arrive between stream
            // events and clearing would cause tool indicators to flicker.
            const snap = msg.data as StateSnapshot;
            setState((s) => {
              // Clear streamTypes for models that are no longer "calling".
              const callingKeys = new Set(
                snap.activities
                  .filter((a) => a.status === "calling")
                  .map((a) => a.modelKey),
              );
              const streamTypes: Record<string, "content" | "tool"> = {};
              for (const [k, v] of Object.entries(s.streamTypes)) {
                if (callingKeys.has(k)) streamTypes[k] = v;
              }
              return {
                ...s,
                snapshot: snap,
                streamTypes,
                ...(s.askUser ? {} : { askUser: null }),
              };
            });
            break;
          }
          case "phase_change":
            // State update follows immediately after.
            break;
          case "ask_user":
            setState((s) => ({ ...s, askUser: msg.data as AskUserData }));
            break;
          case "round_complete": {
            const rc = msg.data as RoundCompleteData;
            setState((s) => {
              if (!s.snapshot) return s;
              const roundResults = { ...s.snapshot.roundResults, [rc.round]: rc.results };
              const roundSummaries = rc.summary
                ? { ...s.snapshot.roundSummaries, [rc.round]: rc.summary }
                : s.snapshot.roundSummaries;
              return {
                ...s,
                snapshot: { ...s.snapshot, roundResults, roundSummaries },
              };
            });
            break;
          }
          case "complete":
            setState((s) => ({
              ...s,
              complete: msg.data as CompleteData,
            }));
            break;
          case "stream": {
            const sd = msg.data as StreamData;
            setState((s) => {
              if (!s.snapshot) return s;
              // Track stream type per model.
              const streamTypes = sd.streamType
                ? { ...s.streamTypes, [sd.modelKey]: sd.streamType }
                : s.streamTypes;
              // Find the last "calling" activity for this model and update its excerpt.
              const activities = s.snapshot.activities.map((a, i, arr) => {
                // Walk backwards: only update the last matching one.
                const isLast =
                  a.modelKey === sd.modelKey &&
                  a.status === "calling" &&
                  !arr
                    .slice(i + 1)
                    .some(
                      (b) =>
                        b.modelKey === sd.modelKey && b.status === "calling",
                    );
                if (isLast) {
                  return { ...a, excerpt: sd.excerpt, charCount: sd.charCount };
                }
                return a;
              });
              return { ...s, snapshot: { ...s.snapshot, activities }, streamTypes };
            });
            break;
          }
          case "error":
            setState((s) => ({
              ...s,
              error: (msg.data as ErrorData).message,
            }));
            break;
        }
      };
    },
    [opts.preset, opts.noDiscovery],
  );

  const submitTopic = useCallback((topic: string) => {
    wsRef.current?.send(JSON.stringify({ type: "submit_topic", topic }));
  }, []);

  const answerUser = useCallback((toolCallID: string, answer: string) => {
    wsRef.current?.send(
      JSON.stringify({ type: "answer_user", toolCallID, answer }),
    );
    setState((s) => ({ ...s, askUser: null }));
  }, []);

  const disconnect = useCallback(() => {
    wsRef.current?.close();
    wsRef.current = null;
  }, []);

  useEffect(() => {
    return () => {
      wsRef.current?.close();
    };
  }, []);

  return { state, connect, submitTopic, answerUser, disconnect };
}
