import { GlowDot } from "../shared/GlowDot";
import type { ModelMeta } from "../../lib/models";

interface ModelCardProps {
  model: ModelMeta;
  status: "calling" | "done" | "idle";
  excerpt?: string;
  cost?: number;
  streamType?: "content" | "tool";
}

export function ModelCard({ model, status, excerpt, cost, streamType }: ModelCardProps) {
  const isActive = status === "calling";
  const isToolCall = isActive && streamType === "tool";

  return (
    <div
      className={`border-l-2 rounded-r-md px-3 py-2.5 transition-all duration-300 ${
        isActive
          ? "bg-surface-2/80 animate-pulse-glow"
          : "bg-transparent hover:bg-surface-2/40"
      }`}
      style={{
        borderLeftColor: model.color,
        ["--glow-color" as string]: isActive ? model.glowColor + "40" : "transparent",
      }}
    >
      <div className="flex items-center gap-2 mb-1">
        <GlowDot
          active={isActive}
          color={isActive ? model.glowColor : "var(--color-subtle)"}
        />
        <span
          className="font-display font-semibold text-xs tracking-wider"
          style={{ color: model.color }}
        >
          {model.name.toUpperCase()}
        </span>
        {cost != null && cost > 0 && (
          <span className="text-subtle text-[10px] font-mono ml-auto">
            ${cost.toFixed(4)}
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
          {isToolCall ? "Executing tool..." : "Processing..."}
        </p>
      )}
    </div>
  );
}
