import type {
  AskUserData,
  CompleteData,
  ErrorData,
  StateSnapshot,
  StreamData,
} from "../types/protocol";
import type { DebateState } from "./useDebate";

type SetState = React.Dispatch<React.SetStateAction<DebateState>>;

export function createNotificationListener(setState: SetState) {
  return (method: string, params: unknown) => {
    switch (method) {
      case "state": {
        const snap = params as StateSnapshot;
        setState((s) => {
          return {
            ...s,
            snapshot: snap,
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
          // Walk backwards to find the last "calling" activity for this model (O(n))
          const activities = [...s.snapshot.activities];
          for (let i = activities.length - 1; i >= 0; i--) {
            const a = activities[i];
            if (a.modelKey === sd.modelKey && a.status === "calling") {
              activities[i] = {
                ...a,
                excerpt: sd.excerpt,
                charCount: sd.charCount,
              };
              break;
            }
          }
          return {
            ...s,
            snapshot: { ...s.snapshot, activities },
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
  };
}

/**
 * Subscribe to the `onUpdateDownloaded` IPC event.
 * Returns a cleanup function that removes the listener.
 */
export function listenForUpdateDownloaded(
  onUpdateReady: (version: string) => void,
): () => void {
  return window.electronAPI.onUpdateDownloaded(onUpdateReady);
}
