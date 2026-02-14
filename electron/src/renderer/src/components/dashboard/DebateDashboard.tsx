import { useEffect, useRef, useState } from "react";
import { DashboardHeader } from "./DashboardHeader";
import { ModelRoster } from "../roster/ModelRoster";
import { AskUserOverlay } from "../askuser/AskUserOverlay";
import { CompletionSummary } from "../complete/CompletionSummary";
import { ErrorBanner } from "../ui/ErrorBanner";
import { Badge } from "../ui/Badge";
import type { DebateState } from "../../hooks/useDebate";
import type { Activity, TranscriptEvent } from "../../types/protocol";

interface DebateDashboardProps {
  state: DebateState;
  onAnswer: (toolCallID: string, answer: string) => void;
  onForceVote: () => Promise<void>;
  onOperatorMessage: (message: string) => Promise<void>;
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

function renderTranscriptContent(event: TranscriptEvent): string {
  const content = (event.content ?? "").trim();
  if (content !== "") {
    return content;
  }
  if (event.toolName) {
    return `${event.toolName} executed`;
  }
  return "(empty)";
}

export function DebateDashboard({
  state,
  onAnswer,
  onForceVote,
  onOperatorMessage,
}: DebateDashboardProps) {
  const { snapshot, askUser, complete, error, connected } = state;

  const phase = snapshot?.phase ?? "init";
  const activities = snapshot?.activities ?? [];
  const transcript = snapshot?.transcript ?? [];
  const isBootstrapping = phase === "init" || phase === "api_key_setup" || phase === "loading_topic";
  const isTerminal = phase === "complete" || phase === "error";
  const canOperate = connected && !isTerminal && phase !== "topic_input";
  const voteInFlight = snapshot?.votingStarted ?? false;

  const [operatorInput, setOperatorInput] = useState("");
  const [controlError, setControlError] = useState<string | null>(null);
  const [messagePending, setMessagePending] = useState(false);
  const [forceVotePending, setForceVotePending] = useState(false);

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
    const distanceFromBottom = el.scrollHeight - el.scrollTop - el.clientHeight;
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
      setControlError(err instanceof Error ? err.message : "failed to send operator message");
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
      setControlError(err instanceof Error ? err.message : "failed to force vote");
    } finally {
      setForceVotePending(false);
    }
  };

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
          />
        )}

        <main className="flex-1 min-w-0 flex flex-col">
          <div
            ref={transcriptRef}
            onScroll={handleTranscriptScroll}
            className="flex-1 overflow-y-auto min-h-0 px-4 py-3 space-y-3"
          >
            {complete ? (
              <CompletionSummary complete={complete} snapshot={snapshot} />
            ) : transcript.length > 0 ? (
              transcript.map((event) => {
                const badge = roleBadge(event.role);
                const actor = event.actor || event.role;
                return (
                  <article
                    key={event.id}
                    className="rounded-lg border border-border-dim bg-surface/70 px-4 py-3 animate-fade-in"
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
                        <span className="text-subtle text-[11px] font-mono">
                          {event.toolName}
                        </span>
                      )}
                    </div>
                    <div className="text-sm leading-relaxed text-text font-body whitespace-pre-wrap break-words">
                      {renderTranscriptContent(event)}
                    </div>
                  </article>
                );
              })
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
                {isBootstrapping ? "Initializing room..." : "Waiting for first turn..."}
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

          <div className="border-t border-border-dim px-4 py-3 bg-surface/40">
            <div className="flex items-center gap-2 mb-2">
              <span className="text-[11px] font-display text-muted tracking-[0.18em]">
                OPERATOR CONTROLS
              </span>
              {voteInFlight && (
                <Badge label="VOTING IN PROGRESS" variant="accent" />
              )}
            </div>
            <div className="flex items-end gap-2">
              <textarea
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
                disabled={!canOperate || messagePending || operatorInput.trim() === ""}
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
              <p className="mt-2 text-xs text-error font-mono">{controlError}</p>
            )}
          </div>

          {error && <ErrorBanner message={error} />}
        </main>
      </div>
    </div>
  );
}
