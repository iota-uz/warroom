import { DashboardHeader } from "./DashboardHeader";
import { IntelFeed } from "./IntelFeed";
import { InterviewPlaceholder } from "./InterviewPlaceholder";
import { RoundTimeline } from "../timeline/RoundTimeline";
import { ModelRoster } from "../roster/ModelRoster";
import { ActivityFeed } from "../feed/ActivityFeed";
import { AskUserOverlay } from "../askuser/AskUserOverlay";
import { CompletionSummary } from "../complete/CompletionSummary";
import { ErrorBanner } from "../ui/ErrorBanner";
import type { DebateState } from "../../hooks/useDebate";

interface DebateDashboardProps {
  state: DebateState;
  onAnswer: (toolCallID: string, answer: string) => void;
}

export function DebateDashboard({ state, onAnswer }: DebateDashboardProps) {
  const { snapshot, askUser, complete, error, connected, streamTypes } = state;

  const phase = snapshot?.phase ?? "init";
  const activities = snapshot?.activities ?? [];
  const summaries = snapshot?.roundSummaries ?? {};
  const logLines = snapshot?.logLines ?? [];

  const isInterviewPhase =
    phase === "init" ||
    phase === "api_key_setup" ||
    phase === "topic_input" ||
    phase === "loading_topic" ||
    phase === "discovery" ||
    phase === "ask_user";

  return (
    <div className="h-screen flex flex-col bg-base noise-overlay">
      <DashboardHeader
        phase={phase}
        currentRound={snapshot?.currentRound ?? 0}
        totalCost={snapshot?.totalCost ?? 0}
        connected={connected}
        topic={snapshot?.topic ?? ""}
        statusLine={snapshot?.statusLine ?? ""}
        startedAtUnix={snapshot?.startedAtUnix}
        discoveryTurn={snapshot?.discoveryTurn ?? 0}
        maxDiscoveryTurns={snapshot?.maxDiscoveryTurns ?? 0}
        modelsTotal={snapshot?.modelsTotal ?? 0}
        modelsDone={snapshot?.modelsDone ?? 0}
        roundCount={snapshot?.roundCount ?? 0}
        isInterviewPhase={isInterviewPhase}
      />

      <div className="flex-1 flex min-h-0">
        {/* Left: Model Roster */}
        {!isInterviewPhase && (
          <ModelRoster
            activities={activities}
            currentRound={snapshot?.currentRound ?? 0}
            totalCost={snapshot?.totalCost ?? 0}
            modelCosts={snapshot?.modelCosts}
            streamTypes={streamTypes}
          />
        )}

        {/* Center: Timeline + Feed */}
        <main className={`flex-1 flex flex-col min-w-0 ${isInterviewPhase ? "max-w-2xl mx-auto w-full" : ""}`}>
          {!isInterviewPhase && (
            <RoundTimeline
              currentRound={snapshot?.currentRound ?? 0}
              modelsTotal={snapshot?.modelsTotal ?? 0}
              modelsDone={snapshot?.modelsDone ?? 0}
              phase={phase}
              roundCount={snapshot?.roundCount ?? 0}
            />
          )}

          <div className="flex-1 overflow-y-auto min-h-0">
            {complete ? (
              <div className="p-4">
                <CompletionSummary complete={complete} snapshot={snapshot} />
              </div>
            ) : isInterviewPhase && activities.length === 0 && !askUser ? (
              <InterviewPlaceholder phase={phase} />
            ) : (
              <ActivityFeed activities={activities} streamTypes={streamTypes} />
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

          {error && <ErrorBanner message={error} />}
        </main>

        {/* Right: Intel Feed */}
        {!isInterviewPhase && (
          <IntelFeed summaries={summaries} logLines={logLines} />
        )}
      </div>
    </div>
  );
}
