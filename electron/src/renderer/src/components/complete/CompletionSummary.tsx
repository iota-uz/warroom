import { Fragment } from "react";
import {
  Disclosure,
  DisclosureButton,
  DisclosurePanel,
  Transition,
} from "@headlessui/react";
import { Panel } from "../shared/Panel";
import { ROUND_NAMES } from "../../lib/models";
import type { CompleteData, StateSnapshot } from "../../types/protocol";

interface CompletionSummaryProps {
  complete: CompleteData;
  snapshot: StateSnapshot | null;
}

export function CompletionSummary({ complete, snapshot }: CompletionSummaryProps) {
  const summaries = snapshot?.roundSummaries ?? {};

  return (
    <div className="animate-fade-in space-y-4">
      <Panel className="text-center">
        <h2 className="font-display font-bold text-success text-xl tracking-[0.2em] mb-3">
          MISSION COMPLETE
        </h2>
        <div className="flex items-center justify-center gap-6 text-xs font-mono text-muted">
          <span>Cost: ${complete.totalCost.toFixed(4)}</span>
          <span className="text-border-bright">|</span>
          <span className="truncate max-w-xs" title={complete.sessionDir}>
            Session: {complete.sessionDir.split("/").pop() ?? complete.sessionDir}
          </span>
        </div>
      </Panel>

      {/* Round summaries */}
      {Object.keys(summaries).length > 0 && (
        <Panel>
          <h3 className="font-display text-xs font-semibold text-muted tracking-[0.15em] mb-3">
            ROUND SUMMARIES
          </h3>
          <div className="space-y-1">
            {Object.entries(summaries)
              .sort(([a], [b]) => Number(a) - Number(b))
              .map(([round, summary]) => {
                const roundNum = Number(round);
                const roundName = ROUND_NAMES[roundNum] ?? `ROUND ${roundNum}`;
                return (
                  <Disclosure key={round}>
                    <DisclosureButton className="w-full text-left px-3 py-2 rounded-md bg-surface-2/50 hover:bg-surface-2 transition-colors duration-200 flex items-center justify-between group cursor-pointer">
                      <span className="font-display text-xs font-semibold text-muted tracking-wider">
                        R{roundNum}: {roundName}
                      </span>
                      <span className="text-subtle text-xs group-data-[open]:rotate-180 transition-transform duration-200">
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
                      <DisclosurePanel className="px-3 py-2 text-xs text-muted font-mono leading-relaxed whitespace-pre-wrap">
                        {summary}
                      </DisclosurePanel>
                    </Transition>
                  </Disclosure>
                );
              })}
          </div>
        </Panel>
      )}
    </div>
  );
}
