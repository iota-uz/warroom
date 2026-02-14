import type {
  AskUserData,
  CompleteData,
  ErrorData,
  RoundCompleteData,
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
  };
}
