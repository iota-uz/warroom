import { useEffect, useRef } from "react";
import { ActivityItem } from "./ActivityItem";
import { ROUND_NAMES } from "../../lib/models";
import type { Activity } from "../../types/protocol";

interface ActivityFeedProps {
  activities: Activity[];
  streamTypes?: Record<string, "content" | "tool">;
}

export function ActivityFeed({ activities, streamTypes }: ActivityFeedProps) {
  const endRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [activities.length]);

  if (activities.length === 0) {
    return (
      <div className="flex items-center justify-center h-full text-subtle text-sm italic font-body">
        Awaiting deployment...
      </div>
    );
  }

  // Group activities by round, inserting round headers
  const elements: React.ReactNode[] = [];
  let lastRound = -1;
  let itemIndex = 0;

  for (const activity of activities) {
    if (activity.round !== lastRound && activity.round >= 0) {
      lastRound = activity.round;
      const roundName = ROUND_NAMES[activity.round] ?? `ROUND ${activity.round}`;
      elements.push(
        <div
          key={`round-header-${activity.round}`}
          className="flex items-center gap-3 px-3 py-2 mt-2 first:mt-0"
        >
          <div className="flex-1 h-px bg-border-dim" />
          <span className="font-display text-[10px] font-semibold text-muted tracking-[0.2em]">
            ROUND {activity.round}: {roundName}
          </span>
          <div className="flex-1 h-px bg-border-dim" />
        </div>,
      );
    }

    elements.push(
      <ActivityItem
        key={itemIndex}
        activity={activity}
        animationDelay={Math.min(itemIndex * 30, 300)}
        streamType={streamTypes?.[activity.modelKey]}
      />,
    );
    itemIndex++;
  }

  return (
    <div className="flex flex-col gap-0.5 py-2">
      {elements}
      <div ref={endRef} />
    </div>
  );
}
