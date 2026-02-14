import { GlowDot } from "../ui/GlowDot";

interface ModelCardProps {
  alias: string;
  color: string;
  status: "calling" | "done" | "idle";
  voteReady?: boolean;
  excerpt?: string;
}

export function ModelCard({ alias, color, status, voteReady, excerpt }: ModelCardProps) {
  const isActive = status === "calling";

  return (
    <div
      className={`border-l-2 rounded-r-md px-3 py-2.5 transition-all duration-300 ${
        isActive
          ? "bg-surface-2/80 animate-pulse-glow"
          : "bg-transparent hover:bg-surface-2/40"
      }`}
      style={{
        borderLeftColor: color,
        ["--glow-color" as string]: isActive ? `${color}44` : "transparent",
      }}
    >
      <div className="flex items-center gap-2 mb-1">
        <GlowDot
          active={isActive}
          color={isActive ? color : "var(--color-subtle)"}
        />
        <span
          className="font-display font-semibold text-xs tracking-wider"
          style={{ color }}
        >
          {alias.toUpperCase()}
        </span>
        {voteReady && (
          <span className="text-subtle text-[10px] font-mono ml-auto tracking-wider">
            READY
          </span>
        )}
      </div>
      {excerpt && (
        <p className="text-[11px] text-muted leading-snug truncate font-mono">
          {excerpt}
        </p>
      )}
      {isActive && !excerpt && (
        <p className="text-[11px] text-subtle italic">
          Processing...
        </p>
      )}
    </div>
  );
}
