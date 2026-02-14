import { getModel } from "../../lib/models";
import type { Activity } from "../../types/protocol";

interface ActivityItemProps {
  activity: Activity;
  animationDelay?: number;
  streamType?: "content" | "tool";
}

export function ActivityItem({ activity, animationDelay = 0, streamType }: ActivityItemProps) {
  if (activity.isSystem) {
    return (
      <div
        className="text-subtle text-xs italic px-3 py-1.5 border-l-2 border-border-dim animate-fade-in"
        style={{ animationDelay: `${animationDelay}ms` }}
      >
        {activity.label}
      </div>
    );
  }

  const model = getModel(activity.modelKey);
  const isCalling = activity.status === "calling";
  const isError = activity.status === "error";
  const isToolCall = isCalling && streamType === "tool";

  const placeholder = isToolCall ? "Using tool..." : "...";

  return (
    <div
      className={`flex items-start gap-3 px-3 py-2 border-l-2 animate-slide-up ${
        isCalling ? "bg-surface-2/50" : ""
      }`}
      style={{
        borderLeftColor: model.color,
        animationDelay: `${animationDelay}ms`,
      }}
    >
      <span
        className="font-display font-semibold text-xs tracking-wider min-w-[5rem] pt-0.5"
        style={{ color: model.color }}
      >
        {model.name.toUpperCase()}
      </span>
      <span
        className={`text-xs flex-1 font-mono leading-relaxed ${
          isError ? "text-error" : "text-muted"
        }`}
      >
        {activity.excerpt || (isCalling ? placeholder : "")}
      </span>
      {activity.charCount > 0 && (
        <span className="text-subtle text-[10px] font-mono shrink-0">
          {activity.charCount.toLocaleString()}c
        </span>
      )}
    </div>
  );
}
