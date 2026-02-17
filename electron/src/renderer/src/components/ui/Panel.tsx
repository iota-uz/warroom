interface PanelProps {
  children: React.ReactNode;
  className?: string;
}

export function Panel({ children, className = "" }: PanelProps) {
  return (
    <div
      className={`bg-surface border border-border-dim rounded-lg p-4 ${className}`}
    >
      {children}
    </div>
  );
}
