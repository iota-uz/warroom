import type { VoteBallot } from "../../types/protocol";

interface BallotCardProps {
  agent: string;
  ballot: VoteBallot;
}

export function BallotCard({ agent, ballot }: BallotCardProps) {
  return (
    <div className="bg-surface-2/50 rounded-md px-3 py-2.5 animate-slide-up">
      <div className="flex items-center justify-between mb-1.5">
        <span className="font-display text-xs font-semibold tracking-wider text-accent">
          {agent.toUpperCase()}
        </span>
        <span className="font-mono text-[10px] text-muted tabular-nums">
          {ballot.confidence}% confidence
        </span>
      </div>
      <div
        role="progressbar"
        aria-valuenow={ballot.confidence}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-label={`${agent} confidence: ${ballot.confidence}%`}
        className="h-1.5 bg-base rounded-full overflow-hidden mb-2"
      >
        <div
          className="h-full bg-success/70 rounded-full transition-all duration-700"
          style={{ width: `${ballot.confidence}%` }}
        />
      </div>
      <p className="font-mono text-sm text-success">{ballot.vote}</p>
      {ballot.reasoning && (
        <p className="text-[11px] text-muted font-body mt-1.5 leading-relaxed">
          {ballot.reasoning}
        </p>
      )}
    </div>
  );
}
