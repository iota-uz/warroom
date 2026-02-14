interface InterviewPlaceholderProps {
  phase: string;
}

export function InterviewPlaceholder({ phase }: InterviewPlaceholderProps) {
  const message = phase === "topic_input" ? "Waiting for topic..." : "Initializing...";
  return (
    <div className="flex items-center justify-center h-full">
      <div className="text-center space-y-3">
        <div className="w-2 h-2 rounded-full bg-accent animate-pulse-dot mx-auto" />
        <p className="text-muted text-sm font-body">{message}</p>
      </div>
    </div>
  );
}
