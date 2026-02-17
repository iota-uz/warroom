interface StatusBadgeProps {
  status: string;
}

export function StatusBadge({ status }: StatusBadgeProps) {
  const colorClass =
    status === "complete"
      ? "bg-success/20 text-success"
      : status === "error"
        ? "bg-error/20 text-error"
        : "bg-accent/20 text-accent";

  return (
    <span
      className={`text-xs font-display tracking-wider px-2 py-1 rounded ${colorClass}`}
    >
      {status.toUpperCase()}
    </span>
  );
}
