// Mirrors internal/web/protocol.go

export interface ClientMsg {
  type: "submit_topic" | "answer_user" | "force_vote" | "operator_message";
  topic?: string;
  toolCallID?: string;
  answer?: string;
  message?: string;
}

export interface ServerMsg {
  type:
    | "state"
    | "phase_change"
    | "ask_user"
    | "complete"
    | "error"
    | "stream";
  data: unknown;
}

export interface StateSnapshot {
  phase: string;
  statusLine: string;
  topic: string;
  sessionDir: string;
  activities: Activity[];
  transcript?: TranscriptEvent[];
  turnIndex: number;
  currentSpeaker?: string;
  voteIntentCount: number;
  agentCount: number;
  votingStarted: boolean;
  forceVote: boolean;
  voteBallots?: Record<string, VoteBallot>;
  finalOutcome?: string;
  totalCost: number;
  logLines?: string[];

  startedAtUnix?: number;
  modelCosts?: Record<string, number>;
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

export interface TranscriptEvent {
  id: string;
  turn: number;
  role: string;
  actor?: string;
  content?: string;
  toolName?: string;
  toolCallID?: string;
  createdAt: string;
}

export interface VoteBallot {
  vote: string;
  confidence: number;
  reasoning?: string;
}
