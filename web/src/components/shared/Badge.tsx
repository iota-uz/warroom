interface BadgeProps {
  label: string;
  variant?: "default" | "success" | "error" | "accent";
  className?: string;
}

const VARIANTS = {
  default: "bg-surface-2 text-muted",
  success: "bg-success/20 text-success",
  error: "bg-error/20 text-error",
  accent: "bg-accent/20 text-accent",
};

export function Badge({ label, variant = "default", className = "" }: BadgeProps) {
  return (
    <span
      className={`inline-flex items-center px-2 py-0.5 rounded text-xs font-semibold font-display tracking-wider ${VARIANTS[variant]} ${className}`}
    >
      {label}
    </span>
  );
}
