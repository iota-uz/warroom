import { memo, useCallback, useEffect, useRef, useState } from "react";
import { DashboardHeader } from "./DashboardHeader";
import { ModelRoster } from "../roster/ModelRoster";
import { AskUserOverlay } from "../askuser/AskUserOverlay";
import { CompletionSummary } from "../complete/CompletionSummary";
import { ErrorBanner } from "../ui/ErrorBanner";
import { Badge } from "../ui/Badge";
import { transcriptToMarkdown, copyOrDownload } from "../../lib/export";
import type { DebateState } from "../../hooks/useDebate";
import type { Activity, TranscriptEvent } from "../../types/protocol";

interface DebateDashboardProps {
  state: DebateState;
  onAnswer: (toolCallID: string, answer: string) => void;
  onForceVote: () => Promise<void>;
  onOperatorMessage: (message: string) => Promise<void>;
  onShutdown: () => Promise<void>;
  onGoHome: () => void;
  onDismissError: () => void;
}

function roleBadge(role: string) {
  switch (role) {
    case "user":
      return { label: "OPERATOR", variant: "accent" as const };
    case "agent":
      return { label: "AGENT", variant: "success" as const };
    case "tool":
      return { label: "TOOL", variant: "default" as const };
    case "vote":
      return { label: "VOTE", variant: "accent" as const };
    default:
      return { label: "SYSTEM", variant: "default" as const };
  }
}

function renderActivityLine(activity: Activity): string {
  if (activity.isSystem) {
    return activity.label ?? "";
  }
  const status = activity.status === "calling" ? "calling" : activity.status;
  const excerpt = activity.excerpt ? ` ${activity.excerpt}` : "";
  return `[${activity.modelKey}] ${status}${excerpt}`;
}

/** Renders inline markdown: **bold**, *italic*, `code`, and ### headings */
function renderMarkdownContent(text: string): React.ReactNode[] {
  const lines = text.split("\n");
  const result: React.ReactNode[] = [];

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];

    // Headings
    const headingMatch = line.match(/^(#{1,3})\s+(.+)$/);
    if (headingMatch) {
      const level = headingMatch[1].length;
      const cls =
        level === 1
          ? "text-base font-display font-bold text-text"
          : level === 2
            ? "text-sm font-display font-semibold text-text"
            : "text-sm font-display font-medium text-muted";
      result.push(
        <div key={i} className={`${cls} mt-2 mb-1`}>
          {headingMatch[2]}
        </div>,
      );
      continue;
    }

    // Regular lines with inline formatting
    result.push(
      <span key={i}>
        {renderInlineMarkdown(line)}
        {i < lines.length - 1 ? "\n" : ""}
      </span>,
    );
  }
  return result;
}

function renderInlineMarkdown(text: string): React.ReactNode[] {
  const parts: React.ReactNode[] = [];
  // Match **bold**, *italic*, `code`
  const regex = /(\*\*(.+?)\*\*|\*(.+?)\*|`(.+?)`)/g;
  let last = 0;
  let match;
  let key = 0;

  while ((match = regex.exec(text)) !== null) {
    if (match.index > last) {
      parts.push(text.slice(last, match.index));
    }
    if (match[2]) {
      parts.push(
        <strong key={key++} className="font-semibold text-text-bright">
          {match[2]}
        </strong>,
      );
    } else if (match[3]) {
      parts.push(
        <em key={key++} className="italic text-muted">
          {match[3]}
        </em>,
      );
    } else if (match[4]) {
      parts.push(
        <code
          key={key++}
          className="bg-surface-2 px-1 py-0.5 rounded text-[0.85em] font-mono text-accent"
        >
          {match[4]}
        </code>,
      );
    }
    last = match.index + match[0].length;
  }
  if (last < text.length) {
    parts.push(text.slice(last));
  }
  return parts;
}

// F06: Memoized transcript event component — only re-renders when the event changes
const TranscriptEventItem = memo(function TranscriptEventItem({ event }: { event: TranscriptEvent }) {
  const badge = roleBadge(event.role);
  const actor = event.actor || event.role;
  const content = (event.content ?? "").trim();
  const isTool = event.role === "tool";
  const isVote = event.role === "vote";

  const borderClass = isTool
    ? "border-border-dim/60 bg-surface/40"
    : isVote
      ? "border-accent/30 bg-accent/5"
      : "border-border-dim bg-surface/70";

  return (
    <article
      aria-label={`${actor}, turn ${event.turn}, ${badge.label.toLowerCase()}`}
      className={`rounded-lg border px-4 py-3 animate-fade-in ${borderClass}`}
    >
      <div className="flex flex-wrap items-center gap-2 mb-2">
        <Badge label={badge.label} variant={badge.variant} />
        <span className="font-display text-xs tracking-wider text-accent">
          {actor}
        </span>
        <span className="text-subtle text-[11px] font-mono">
          turn {event.turn}
        </span>
        {event.toolName && (
          <Badge
            label={event.toolName}
            variant="default"
            className="text-[10px]"
          />
        )}
      </div>
      <div
        className={`text-sm leading-relaxed font-body whitespace-pre-wrap break-words ${
          isTool ? "text-muted font-mono text-xs" : "text-text"
        }`}
      >
        {content
          ? renderMarkdownContent(content)
          : event.toolName
            ? `${event.toolName} executed`
            : "(empty)"}
      </div>
    </article>
  );
});

export function DebateDashboard({
  state,
  onAnswer,
  onForceVote,
  onOperatorMessage,
  onShutdown,
  onGoHome,
  onDismissError,
}: DebateDashboardProps) {
  const { snapshot, askUser, complete, error, connected } = state;

  const phase = snapshot?.phase ?? "init";
  const activities = snapshot?.activities ?? [];
  const transcript = snapshot?.transcript ?? [];
  const isBootstrapping =
    phase === "init" ||
    phase === "api_key_setup" ||
    phase === "loading_topic" ||
    phase === "resume_loading";
  const isTerminal = phase === "complete" || phase === "error";
  const canOperate = connected && !isTerminal && phase !== "topic_input" && !askUser;
  const voteInFlight = snapshot?.votingStarted ?? false;

  const [operatorInput, setOperatorInput] = useState("");
  const [controlError, setControlError] = useState<string | null>(null);
  const [messagePending, setMessagePending] = useState(false);
  const [forceVotePending, setForceVotePending] = useState(false);
  const [shutdownPending, setShutdownPending] = useState(false);
  const [exportFlash, setExportFlash] = useState(false);

  const transcriptRef = useRef<HTMLDivElement>(null);
  const stickToBottomRef = useRef(true);

  useEffect(() => {
    if (!stickToBottomRef.current) {
      return;
    }
    const el = transcriptRef.current;
    if (!el) {
      return;
    }
    el.scrollTop = el.scrollHeight;
  }, [transcript.length, activities.length, askUser, complete]);

  const handleTranscriptScroll = () => {
    const el = transcriptRef.current;
    if (!el) {
      return;
    }
    const distanceFromBottom =
      el.scrollHeight - el.scrollTop - el.clientHeight;
    stickToBottomRef.current = distanceFromBottom < 64;
  };

  const submitOperatorMessage = async () => {
    const text = operatorInput.trim();
    if (!text || messagePending || !canOperate) {
      return;
    }
    setControlError(null);
    setMessagePending(true);
    try {
      await onOperatorMessage(text);
      setOperatorInput("");
    } catch (err) {
      setControlError(
        err instanceof Error ? err.message : "failed to send operator message",
      );
    } finally {
      setMessagePending(false);
    }
  };

  const handleForceVote = async () => {
    if (!canOperate || voteInFlight || forceVotePending) {
      return;
    }
    setControlError(null);
    setForceVotePending(true);
    try {
      await onForceVote();
    } catch (err) {
      setControlError(
        err instanceof Error ? err.message : "failed to force vote",
      );
    } finally {
      setForceVotePending(false);
    }
  };

  const handleShutdown = async () => {
    if (shutdownPending) return;
    if (!window.confirm("Cancel this debate? API calls in progress will be lost.")) return;
    setShutdownPending(true);
    try {
      await onShutdown();
    } catch {
      setShutdownPending(false);
    }
  };

  const exportTimerRef = useRef<ReturnType<typeof setTimeout>>(undefined);
  const handleExport = useCallback(async () => {
    const md = transcriptToMarkdown(transcript, snapshot?.topic);
    const copied = await copyOrDownload(
      md,
      `warroom-${snapshot?.sessionDir || "transcript"}.md`,
    );
    if (copied) {
      setExportFlash(true);
      clearTimeout(exportTimerRef.current);
      exportTimerRef.current = setTimeout(() => setExportFlash(false), 2000);
    }
  }, [transcript, snapshot?.topic, snapshot?.sessionDir]);

  useEffect(() => {
    return () => clearTimeout(exportTimerRef.current);
  }, []);

  // F31: Keyboard shortcuts — use ref to avoid re-registering on every render
  const handleExportRef = useRef(handleExport);
  handleExportRef.current = handleExport;
  const transcriptLenRef = useRef(transcript.length);
  transcriptLenRef.current = transcript.length;
  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      const meta = e.metaKey || e.ctrlKey;
      if (meta && e.key === "e" && transcriptLenRef.current > 0) {
        e.preventDefault();
        void handleExportRef.current();
      }
    };
    window.addEventListener("keydown", handler);
    return () => window.removeEventListener("keydown", handler);
  }, []);

  return (
    <div className="h-screen flex flex-col bg-base noise-overlay">
      <DashboardHeader
        phase={phase}
        turnIndex={snapshot?.turnIndex ?? 0}
        currentSpeaker={snapshot?.currentSpeaker}
        voteIntentCount={snapshot?.voteIntentCount ?? 0}
        agentCount={snapshot?.agentCount ?? 6}
        votingStarted={snapshot?.votingStarted ?? false}
        totalCost={snapshot?.totalCost ?? 0}
        connected={connected}
        topic={snapshot?.topic ?? ""}
        statusLine={snapshot?.statusLine ?? ""}
        startedAtUnix={snapshot?.startedAtUnix}
        onShutdown={canOperate ? handleShutdown : undefined}
        shutdownPending={shutdownPending}
      />

      <div className="flex-1 flex min-h-0">
        {snapshot && (
          <ModelRoster
            activities={activities}
            transcript={transcript}
            currentSpeaker={snapshot?.currentSpeaker}
            phase={phase}
            agentCount={snapshot?.agentCount ?? 6}
            totalCost={snapshot?.totalCost ?? 0}
            modelCosts={snapshot?.modelCosts}
            voteBallots={snapshot?.voteBallots}
            votingStarted={snapshot?.votingStarted ?? false}
          />
        )}

        <main className="flex-1 min-w-0 flex flex-col">
          <div
            ref={transcriptRef}
            onScroll={handleTranscriptScroll}
            className="flex-1 overflow-y-auto min-h-0 px-4 py-3 space-y-3"
          >
            {complete ? (
              <CompletionSummary
                complete={complete}
                snapshot={snapshot}
                onGoHome={onGoHome}
              />
            ) : transcript.length > 0 ? (
              transcript.map((event) => (
                <TranscriptEventItem key={event.id} event={event} />
              ))
            ) : activities.length > 0 ? (
              <div className="space-y-2">
                {activities.slice(-14).map((activity, idx) => (
                  <div
                    key={`${activity.modelKey}-${activity.status}-${idx}`}
                    className="rounded-md border border-border-dim bg-surface/40 px-3 py-2 text-xs font-mono text-muted whitespace-pre-wrap break-words"
                  >
                    {renderActivityLine(activity)}
                  </div>
                ))}
              </div>
            ) : (
              <div className="flex items-center justify-center h-full text-subtle text-sm italic font-body">
                {isBootstrapping ? (
                  <div className="flex items-center gap-3">
                    <div className="w-4 h-4 border-2 border-accent/50 border-t-accent rounded-full animate-spin" />
                    <span>Initializing room...</span>
                  </div>
                ) : (
                  "Waiting for first turn..."
                )}
              </div>
            )}
          </div>

          {askUser && (
            <div className="mx-4 mb-2">
              <AskUserOverlay
                argsJSON={askUser.argsJSON}
                toolCallID={askUser.toolCallID}
                onAnswer={onAnswer}
              />
            </div>
          )}

          <div className={`border-t border-border-dim px-4 py-3 bg-surface/40 ${askUser ? "opacity-50 pointer-events-none" : ""}`}>
            <div className="flex items-center gap-2 mb-2">
              <span className="text-[11px] font-display text-muted tracking-[0.18em]">
                OPERATOR CONTROLS
              </span>
              {voteInFlight && (
                <Badge label="VOTING IN PROGRESS" variant="accent" />
              )}
              {transcript.length > 0 && (
                <button
                  onClick={() => void handleExport()}
                  className="ml-auto text-[10px] font-display tracking-wider text-subtle hover:text-muted transition-colors cursor-pointer"
                >
                  {exportFlash ? "COPIED!" : "EXPORT MD"}
                </button>
              )}
            </div>
            <div className="flex items-end gap-2">
              <textarea
                aria-label="Operator message"
                value={operatorInput}
                onChange={(e) => setOperatorInput(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && !e.shiftKey) {
                    e.preventDefault();
                    void submitOperatorMessage();
                  }
                }}
                disabled={!canOperate || messagePending}
                rows={2}
                placeholder="Send an operator message to the room"
                className="flex-1 resize-none bg-base border border-border-dim rounded-md px-3 py-2 text-sm text-text font-body placeholder:text-subtle focus:outline-none focus:ring-1 focus:ring-accent/50"
              />
              <button
                onClick={() => void submitOperatorMessage()}
                disabled={
                  !canOperate ||
                  messagePending ||
                  operatorInput.trim() === ""
                }
                className="h-10 px-4 rounded-md bg-accent text-base font-display text-xs tracking-wider font-semibold disabled:opacity-50 disabled:cursor-not-allowed cursor-pointer"
              >
                {messagePending ? "SENDING..." : "SEND"}
              </button>
              <button
                onClick={() => void handleForceVote()}
                disabled={!canOperate || voteInFlight || forceVotePending}
                className="h-10 px-4 rounded-md border border-border-bright text-muted hover:text-text hover:border-accent/50 text-xs font-display tracking-wider disabled:opacity-50 disabled:cursor-not-allowed cursor-pointer"
              >
                {forceVotePending ? "FORCING..." : "FORCE VOTE"}
              </button>
            </div>
            {controlError && (
              <p className="mt-2 text-xs text-error font-mono">
                {controlError}
              </p>
            )}
          </div>

          {error && (
            <ErrorBanner
              message={error}
              onDismiss={onDismissError}
              onGoHome={onGoHome}
              showRestart={!connected}
            />
          )}
        </main>
      </div>
    </div>
  );
}
