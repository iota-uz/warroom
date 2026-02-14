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
          const activities = s.snapshot.activities.map((a, i, arr) => {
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
