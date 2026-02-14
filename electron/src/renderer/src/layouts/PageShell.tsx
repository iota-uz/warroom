interface PageShellProps {
  children: React.ReactNode;
  className?: string;
  maxWidth?: "2xl" | "4xl";
  centered?: boolean;
}

export function PageShell({
  children,
  className = "",
  maxWidth = "4xl",
  centered = false,
}: PageShellProps) {
  const maxWidthClass = maxWidth === "2xl" ? "max-w-2xl" : "max-w-4xl";

  return (
    <div
      className={`min-h-screen bg-dot-grid relative ${centered ? "flex items-center justify-center" : ""}`}
    >
      <div className="noise-overlay" />
      <div
        className={`${maxWidthClass} mx-auto px-6 ${centered ? "" : "pt-14 pb-12"} ${className}`}
      >
        {children}
      </div>
    </div>
  );
}
