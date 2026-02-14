import { DashboardHeader } from "./DashboardHeader";
import { RoundTimeline } from "../timeline/RoundTimeline";
import { ModelRoster } from "../roster/ModelRoster";
import { ActivityFeed } from "../feed/ActivityFeed";
import { AskUserOverlay } from "../askuser/AskUserOverlay";
import { CompletionSummary } from "../complete/CompletionSummary";
import type { DebateState } from "../../hooks/useDebate";

interface DebateDashboardProps {
  state: DebateState;
  onAnswer: (toolCallID: string, answer: string) => void;
}

export function DebateDashboard({ state, onAnswer }: DebateDashboardProps) {
  const { snapshot, askUser, complete, error, connected, streamTypes } = state;

  const phase = snapshot?.phase ?? "init";
  const activities = snapshot?.activities ?? [];
  const transcript = snapshot?.transcript ?? [];
  const logLines = snapshot?.logLines ?? [];

  // Interview phases: before the debate proper starts, hide debate chrome.
  const isInterviewPhase =
    phase === "init" ||
    phase === "api_key_setup" ||
    phase === "topic_input" ||
    phase === "loading_topic";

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
        isInterviewPhase={isInterviewPhase}
      />

      <div className="flex-1 flex min-h-0">
        {/* Left: Model Roster — hidden during interview */}
        {!isInterviewPhase && (
          <ModelRoster
            activities={activities}
            turnIndex={snapshot?.turnIndex ?? 0}
            totalCost={snapshot?.totalCost ?? 0}
            modelCosts={snapshot?.modelCosts}
            streamTypes={streamTypes}
          />
        )}

        {/* Center: Timeline + Feed */}
        <main className={`flex-1 flex flex-col min-w-0 ${isInterviewPhase ? "max-w-2xl mx-auto w-full" : ""}`}>
          {/* Round timeline — hidden during interview */}
          {!isInterviewPhase && (
            <RoundTimeline
              turnIndex={snapshot?.turnIndex ?? 0}
              currentSpeaker={snapshot?.currentSpeaker}
              voteIntentCount={snapshot?.voteIntentCount ?? 0}
              agentCount={snapshot?.agentCount ?? 6}
              votingStarted={snapshot?.votingStarted ?? false}
            />
          )}

          {/* Activity Feed */}
          <div className="flex-1 overflow-y-auto min-h-0">
            {complete ? (
              <div className="p-4">
                <CompletionSummary complete={complete} snapshot={snapshot} />
              </div>
            ) : isInterviewPhase && activities.length === 0 && !askUser ? (
              <div className="flex items-center justify-center h-full">
                <div className="text-center space-y-3">
                  <div className="w-2 h-2 rounded-full bg-accent animate-pulse-dot mx-auto" />
                  <p className="text-muted text-sm font-body">
                    Initializing...
                  </p>
                </div>
              </div>
            ) : (
              <ActivityFeed activities={activities} streamTypes={streamTypes} />
            )}
          </div>

          {/* Inline AskUser form */}
          {askUser && (
            <div className="mx-4 mb-2">
              <AskUserOverlay
                argsJSON={askUser.argsJSON}
                toolCallID={askUser.toolCallID}
                onAnswer={onAnswer}
              />
            </div>
          )}

          {/* Error banner */}
          {error && (
            <div className="mx-4 mb-2 px-4 py-3 bg-error/10 border border-error/30 rounded-md text-error text-xs font-mono">
              {error}
            </div>
          )}
        </main>

        {/* Right: Summaries + Logs — hidden during interview */}
        {!isInterviewPhase && (
          <aside className="w-70 border-l border-border-dim flex flex-col bg-surface/50">
            <div className="px-4 py-3 border-b border-border-dim">
              <h2 className="font-display text-[11px] font-semibold text-muted tracking-[0.2em]">
                INTEL FEED
              </h2>
            </div>

            <div className="flex-1 overflow-y-auto p-2 space-y-1">
              {transcript.length > 0 ? (
                transcript.slice(-40).map((ev) => (
                  <div key={ev.id} className="px-3 py-2 rounded-md bg-surface-2/40">
                    <div className="text-[10px] text-subtle font-mono mb-1">
                      [{ev.turn}] {ev.actor || ev.role}
                    </div>
                    <div className="text-[11px] text-muted font-mono leading-relaxed whitespace-pre-wrap">
                      {ev.content || ""}
                    </div>
                  </div>
                ))
              ) : (
                <p className="text-subtle text-xs italic px-3 py-2">
                  Transcript events will appear here...
                </p>
              )}
            </div>

            {/* Log lines */}
            {logLines.length > 0 && (
              <div className="border-t border-border-dim max-h-40 overflow-y-auto">
                <div className="px-4 py-2">
                  <h3 className="font-display text-[10px] font-semibold text-subtle tracking-wider mb-1">
                    LOG
                  </h3>
                  {logLines.slice(-20).map((line, i) => (
                    <div
                      key={i}
                      className="text-[10px] text-subtle font-mono truncate"
                    >
                      {line}
                    </div>
                  ))}
                </div>
              </div>
            )}
          </aside>
        )}
      </div>

    </div>
  );
}
