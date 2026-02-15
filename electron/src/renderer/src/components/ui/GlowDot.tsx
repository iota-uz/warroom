interface GlowDotProps {
  active?: boolean;
  color?: string;
  className?: string;
}

export function GlowDot({ active = false, color, className = "" }: GlowDotProps) {
  return (
    <span
      role="status"
      aria-label={active ? "Connected" : "Disconnected"}
      className={`inline-block w-2 h-2 rounded-full shrink-0 ${active ? "animate-pulse-dot" : ""} ${className}`}
      style={{ backgroundColor: color ?? "var(--color-success)" }}
    />
  );
}
