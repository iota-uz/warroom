import { Fragment } from "react";
import {
  Disclosure,
  DisclosureButton,
  DisclosurePanel,
  Transition,
} from "@headlessui/react";
import { DashboardHeader } from "./DashboardHeader";
import { RoundTimeline } from "../timeline/RoundTimeline";
import { ModelRoster } from "../roster/ModelRoster";
import { ActivityFeed } from "../feed/ActivityFeed";
import { AskUserOverlay } from "../askuser/AskUserOverlay";
import { CompletionSummary } from "../complete/CompletionSummary";
import { ROUND_NAMES } from "../../lib/models";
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
      />

      <div className="flex-1 flex min-h-0">
        {/* Left: Model Roster */}
        <ModelRoster
          activities={activities}
          currentRound={snapshot?.currentRound ?? 0}
          totalCost={snapshot?.totalCost ?? 0}
          modelCosts={snapshot?.modelCosts}
          streamTypes={streamTypes}
        />

        {/* Center: Timeline + Feed */}
        <main className="flex-1 flex flex-col min-w-0">
          <RoundTimeline
            currentRound={snapshot?.currentRound ?? 0}
            modelsTotal={snapshot?.modelsTotal ?? 0}
            modelsDone={snapshot?.modelsDone ?? 0}
            phase={phase}
            roundCount={snapshot?.roundCount ?? 0}
          />

          {/* Activity Feed */}
          <div className="flex-1 overflow-y-auto min-h-0">
            {complete ? (
              <div className="p-4">
                <CompletionSummary complete={complete} snapshot={snapshot} />
              </div>
            ) : (
              <ActivityFeed activities={activities} streamTypes={streamTypes} />
            )}
          </div>

          {/* Error banner */}
          {error && (
            <div className="mx-4 mb-2 px-4 py-3 bg-error/10 border border-error/30 rounded-md text-error text-xs font-mono">
              {error}
            </div>
          )}
        </main>

        {/* Right: Summaries + Logs */}
        <aside className="w-70 border-l border-border-dim flex flex-col bg-surface/50">
          <div className="px-4 py-3 border-b border-border-dim">
            <h2 className="font-display text-[11px] font-semibold text-muted tracking-[0.2em]">
              INTEL FEED
            </h2>
          </div>

          <div className="flex-1 overflow-y-auto p-2 space-y-1">
            {Object.keys(summaries).length > 0 ? (
              Object.entries(summaries)
                .sort(([a], [b]) => Number(a) - Number(b))
                .map(([round, summary]) => {
                  const roundNum = Number(round);
                  const roundName = ROUND_NAMES[roundNum] ?? `R${roundNum}`;
                  return (
                    <Disclosure key={round}>
                      <DisclosureButton className="w-full text-left px-3 py-2 rounded-md bg-surface-2/50 hover:bg-surface-2 transition-colors duration-150 flex items-center justify-between group cursor-pointer">
                        <span className="font-display text-[10px] font-semibold text-muted tracking-wider">
                          R{roundNum}: {roundName}
                        </span>
                        <span className="text-subtle text-[10px] group-data-[open]:rotate-180 transition-transform duration-200">
                          ▼
                        </span>
                      </DisclosureButton>
                      <Transition
                        as={Fragment}
                        enter="ease-out duration-200"
                        enterFrom="opacity-0 -translate-y-1"
                        enterTo="opacity-100 translate-y-0"
                        leave="ease-in duration-150"
                        leaveFrom="opacity-100 translate-y-0"
                        leaveTo="opacity-0 -translate-y-1"
                      >
                        <DisclosurePanel className="px-3 py-2 text-[11px] text-muted font-mono leading-relaxed whitespace-pre-wrap">
                          {summary}
                        </DisclosurePanel>
                      </Transition>
                    </Disclosure>
                  );
                })
            ) : (
              <p className="text-subtle text-xs italic px-3 py-2">
                Round summaries will appear here...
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
      </div>

      {/* AskUser overlay */}
      {askUser && (
        <AskUserOverlay
          argsJSON={askUser.argsJSON}
          toolCallID={askUser.toolCallID}
          onAnswer={onAnswer}
        />
      )}
    </div>
  );
}
