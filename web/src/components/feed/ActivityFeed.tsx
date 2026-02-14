import { useEffect, useRef } from "react";
import { ActivityItem } from "./ActivityItem";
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

  const elements = activities.map((activity, itemIndex) => (
      <ActivityItem
        key={itemIndex}
        activity={activity}
        animationDelay={Math.min(itemIndex * 30, 300)}
        streamType={streamTypes?.[activity.modelKey]}
      />
  ));

  return (
    <div className="flex flex-col gap-0.5 py-2">
      {elements}
      <div ref={endRef} />
    </div>
  );
}
