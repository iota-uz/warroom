// Mirrors internal/web/protocol.go

export interface ClientMsg {
  type: "submit_topic" | "answer_user";
  topic?: string;
  toolCallID?: string;
  answer?: string;
}

export interface ServerMsg {
  type:
    | "state"
    | "phase_change"
    | "ask_user"
    | "round_complete"
    | "complete"
    | "error"
    | "stream";
  data: unknown;
}

export interface StateSnapshot {
  phase: string;
  statusLine: string;
  topic: string;
  currentRound: number;
  currentModelIx: number;
  sessionDir: string;
  activities: Activity[];
  roundResults?: Record<number, Record<string, string>>;
  roundSummaries?: Record<number, string>;
  totalCost: number;
  logLines?: string[];

  // Progress fields
  startedAtUnix?: number;
  discoveryTurn: number;
  maxDiscoveryTurns: number;
  modelsTotal: number;
  modelsDone: number;
  modelCosts?: Record<string, number>;
  roundCount: number;
}

export interface Activity {
  round: number;
  modelKey: string;
  charCount: number;
  excerpt: string;
  status: string;
  isSystem: boolean;
  label?: string;
}

export interface AskUserData {
  toolCallID: string;
  argsJSON: string;
}

export interface AskUserOption {
  label: string;
  description: string;
}

export interface AskUserQuestion {
  question: string;
  header: string;
  options: AskUserOption[];
  multiSelect: boolean;
}

export interface RoundCompleteData {
  round: number;
  results: Record<string, string>;
  summary?: string;
}

export interface CompleteData {
  sessionDir: string;
  totalCost: number;
}

export interface ErrorData {
  message: string;
}

export interface StreamData {
  modelKey: string;
  excerpt: string;
  charCount: number;
  streamType?: "content" | "tool";
}
