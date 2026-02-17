import { useCallback, useEffect, useRef, useState } from "react";
import type {
  AskUserData,
  CompleteData,
  StateSnapshot,
} from "../types/protocol";
import { createNotificationListener, listenForUpdateDownloaded } from "./useNotifications";

export interface DebateState {
  connected: boolean;
  snapshot: StateSnapshot | null;
  askUser: AskUserData | null;
  complete: CompleteData | null;
  error: string | null;
  updateReady: string | null;
}

interface UseDebateOptions {
  preset?: string;
  cheap?: boolean;
}

const INITIAL_STATE: DebateState = {
  connected: false,
  snapshot: null,
  askUser: null,
  complete: null,
  error: null,
  updateReady: null,
};

export function useDebate(opts: UseDebateOptions = {}) {
  const [state, setState] = useState<DebateState>(INITIAL_STATE);
  const cleanupRef = useRef<(() => void) | null>(null);

  const connect = useCallback(
    async (topic?: string, sessionId?: string) => {
      cleanupRef.current?.();

      try {
        const listener = createNotificationListener(setState);
        const removeListener =
          window.electronAPI.debate.onNotification(listener);
        cleanupRef.current = removeListener;

        const result = (await window.electronAPI.debate.initialize({
          topic,
          preset: opts.preset,
          cheap: opts.cheap,
          sessionId,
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
    [opts.preset, opts.cheap],
  );

  const answerUser = useCallback((toolCallID: string, answer: string) => {
    void window.electronAPI.debate.answerUser(toolCallID, answer);
    setState((s) => ({ ...s, askUser: null }));
  }, []);

  const forceVote = useCallback(() => {
    return window.electronAPI.debate.forceVote();
  }, []);

  const operatorMessage = useCallback((message: string) => {
    return window.electronAPI.debate.operatorMessage(message);
  }, []);

  const shutdown = useCallback(async () => {
    try {
      await window.electronAPI.debate.shutdown();
    } catch {
      // ignore — process may already be gone
    }
    cleanupRef.current?.();
    cleanupRef.current = null;
    setState(INITIAL_STATE);
  }, []);

  const reset = useCallback(() => {
    cleanupRef.current?.();
    cleanupRef.current = null;
    setState(INITIAL_STATE);
  }, []);

  const dismissError = useCallback(() => {
    setState((s) => ({ ...s, error: null }));
  }, []);

  useEffect(() => {
    const removeBackendExited = window.electronAPI.onBackendExited(() => {
      setState((s) => ({
        ...s,
        connected: false,
        error: "Backend process exited unexpectedly",
      }));
    });

    const removeUpdateDownloaded = listenForUpdateDownloaded((version) => {
      setState((s) => ({ ...s, updateReady: version }));
    });

    return () => {
      cleanupRef.current?.();
      removeBackendExited();
      removeUpdateDownloaded();
    };
  }, []);

  return {
    state,
    connect,
    answerUser,
    forceVote,
    operatorMessage,
    shutdown,
    reset,
    dismissError,
  };
}
