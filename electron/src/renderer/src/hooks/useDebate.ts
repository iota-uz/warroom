import { useCallback, useEffect, useRef, useState } from "react";
import type {
  AskUserData,
  CompleteData,
  ErrorData,
  RoundCompleteData,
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
  const cleanupRef = useRef<(() => void) | null>(null);

  const connect = useCallback(
    async (topic?: string) => {
      // Clean up previous notification listener
      cleanupRef.current?.();

      try {
        // Set up notification listener
        const removeListener = window.electronAPI.debate.onNotification(
          (method: string, params: unknown) => {
            switch (method) {
              case "state": {
                const snap = params as StateSnapshot;
                setState((s) => {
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
              case "phaseChange":
                // State update follows immediately
                break;
              case "askUser":
                setState((s) => ({ ...s, askUser: params as AskUserData }));
                break;
              case "roundComplete": {
                const rc = params as RoundCompleteData;
                setState((s) => {
                  if (!s.snapshot) return s;
                  const roundResults = {
                    ...s.snapshot.roundResults,
                    [rc.round]: rc.results,
                  };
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
                  complete: params as CompleteData,
                }));
                break;
              case "stream": {
                const sd = params as StreamData;
                setState((s) => {
                  if (!s.snapshot) return s;
                  const streamTypes = sd.streamType
                    ? { ...s.streamTypes, [sd.modelKey]: sd.streamType }
                    : s.streamTypes;
                  const activities = s.snapshot.activities.map((a, i, arr) => {
                    const isLast =
                      a.modelKey === sd.modelKey &&
                      a.status === "calling" &&
                      !arr
                        .slice(i + 1)
                        .some(
                          (b) =>
                            b.modelKey === sd.modelKey &&
                            b.status === "calling",
                        );
                    if (isLast) {
                      return {
                        ...a,
                        excerpt: sd.excerpt,
                        charCount: sd.charCount,
                      };
                    }
                    return a;
                  });
                  return {
                    ...s,
                    snapshot: { ...s.snapshot, activities },
                    streamTypes,
                  };
                });
                break;
              }
              case "error":
                setState((s) => ({
                  ...s,
                  error: (params as ErrorData).message,
                }));
                break;
            }
          },
        );
        cleanupRef.current = removeListener;

        // Initialize the debate via JSON-RPC
        const result = (await window.electronAPI.debate.initialize({
          topic,
          preset: opts.preset,
          noDiscovery: opts.noDiscovery,
        })) as { state: StateSnapshot };

        setState((s) => ({
          ...s,
          connected: true,
          snapshot: result.state,
          error: null,
        }));
      } catch (err) {
        setState((s) => ({
          ...s,
          error: err instanceof Error ? err.message : "Connection failed",
        }));
      }
    },
    [opts.preset, opts.noDiscovery],
  );

  const submitTopic = useCallback((topic: string) => {
    window.electronAPI.debate.submitTopic(topic);
  }, []);

  const answerUser = useCallback((toolCallID: string, answer: string) => {
    window.electronAPI.debate.answerUser(toolCallID, answer);
    setState((s) => ({ ...s, askUser: null }));
  }, []);

  const disconnect = useCallback(() => {
    cleanupRef.current?.();
    cleanupRef.current = null;
  }, []);

  useEffect(() => {
    return () => {
      cleanupRef.current?.();
    };
  }, []);

  return { state, connect, submitTopic, answerUser, disconnect };
}
