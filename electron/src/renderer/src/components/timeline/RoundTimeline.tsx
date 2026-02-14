interface RoundTimelineProps {
  turnIndex: number;
  currentSpeaker?: string;
  voteIntentCount: number;
  agentCount: number;
  votingStarted: boolean;
}

export function RoundTimeline({ turnIndex, currentSpeaker, voteIntentCount, agentCount, votingStarted }: RoundTimelineProps) {
  return (
    <div className="flex items-center justify-between gap-2 px-4 py-3 border-b border-border-dim">
      <div className="text-[11px] font-display tracking-[0.15em] text-muted">
        {votingStarted ? "FINAL VOTING" : "CHAT ROOM"}
      </div>
      <div className="text-[11px] font-mono text-subtle">
        {votingStarted
          ? `${voteIntentCount}/${agentCount} ready`
          : `turn ${turnIndex + 1}${currentSpeaker ? ` · ${currentSpeaker}` : ""}`}
      </div>
    </div>
  );
}
