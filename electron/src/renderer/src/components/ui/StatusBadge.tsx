interface StatusBadgeProps {
  status: string;
}

export function StatusBadge({ status }: StatusBadgeProps) {
  const colorClass =
    status === "complete"
      ? "bg-green-900/30 text-green-400"
      : status === "error"
        ? "bg-red-900/30 text-red-400"
        : "bg-yellow-900/30 text-yellow-400";

  return (
    <span
      className={`text-xs font-display tracking-wider px-2 py-1 rounded ${colorClass}`}
    >
      {status.toUpperCase()}
    </span>
  );
}
