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
  const mountedRef = useRef(true);

  // Stable refs for options to avoid connect identity changes (F14)
  const presetRef = useRef(opts.preset);
  const cheapRef = useRef(opts.cheap);
  presetRef.current = opts.preset;
  cheapRef.current = opts.cheap;

  const connect = useCallback(
    async (topic?: string, sessionId?: string) => {
      // F15: Register new listener BEFORE cleaning up old one to avoid drop window
      const listener = createNotificationListener(setState);
      const removeListener =
        window.electronAPI.debate.onNotification(listener);

      // Now clean up old listener
      cleanupRef.current?.();
      cleanupRef.current = removeListener;

      try {
        const result = (await window.electronAPI.debate.initialize({
          topic,
          preset: presetRef.current,
          cheap: cheapRef.current,
          sessionId,
        })) as { state: StateSnapshot };

        // F13: Guard against post-unmount state updates
        if (!mountedRef.current) return;

        setState((s) => ({
          ...s,
          connected: true,
          snapshot: result.state,
          error: null,
        }));
      } catch (err) {
        if (!mountedRef.current) return;
        setState((s) => ({
          ...s,
          error: err instanceof Error ? err.message : "Connection failed",
        }));
      }
    },
    [], // F14: No deps — reads from refs, identity never changes
  );

  // F03: answerUser now handles errors properly
  const answerUser = useCallback((toolCallID: string, answer: string) => {
    let savedAskUser: AskUserData | null = null;
    setState((s) => {
      savedAskUser = s.askUser;
      return { ...s, askUser: null };
    });
    window.electronAPI.debate.answerUser(toolCallID, answer).catch((err) => {
      if (!mountedRef.current) return;
      setState((s) => ({
        ...s,
        askUser: savedAskUser,
        error: err instanceof Error ? err.message : "Failed to submit answer",
      }));
    });
  }, []);

  const forceVote = useCallback(() => {
    return window.electronAPI.debate.forceVote();
  }, []);

  const operatorMessage = useCallback((message: string) => {
    return window.electronAPI.debate.operatorMessage(message);
  }, []);

  // F04: shutdown only swallows "process not running" errors
  const shutdown = useCallback(async () => {
    try {
      await window.electronAPI.debate.shutdown();
    } catch (err) {
      const msg = err instanceof Error ? err.message : "";
      if (!msg.includes("not running") && !msg.includes("terminated")) {
        console.error("[useDebate] shutdown error:", err);
      }
    }
    cleanupRef.current?.();
    cleanupRef.current = null;
    if (mountedRef.current) {
      setState(INITIAL_STATE);
    }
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
    mountedRef.current = true;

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
      mountedRef.current = false;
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
