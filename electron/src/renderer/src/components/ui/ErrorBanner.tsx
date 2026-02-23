import { useState } from "react";

interface ErrorBannerProps {
  message: string;
  onDismiss?: () => void;
  onGoHome?: () => void;
  showRestart?: boolean;
}

export function ErrorBanner({ message, onDismiss, onGoHome, showRestart }: ErrorBannerProps) {
  const [restarting, setRestarting] = useState(false);

  const handleRestart = async () => {
    setRestarting(true);
    try {
      await window.electronAPI.restartBackend();
      onDismiss?.();
    } catch {
      setRestarting(false);
    }
  };

  return (
    <div role="alert" aria-live="assertive" className="mx-4 mb-2 px-4 py-3 bg-error/10 border border-error/30 rounded-md animate-fade-in">
      <p className="text-error text-xs font-mono mb-2">{message}</p>
      <div className="flex items-center gap-3">
        {onDismiss && (
          <button
            onClick={onDismiss}
            className="text-[10px] font-display tracking-wider text-muted hover:text-text transition-colors cursor-pointer"
          >
            DISMISS
          </button>
        )}
        {onGoHome && (
          <button
            onClick={onGoHome}
            className="text-[10px] font-display tracking-wider text-accent hover:text-accent-dim transition-colors cursor-pointer"
          >
            GO HOME
          </button>
        )}
        {showRestart && (
          <button
            onClick={() => void handleRestart()}
            disabled={restarting}
            className="text-[10px] font-display tracking-wider text-success hover:text-success/80 transition-colors disabled:opacity-50 cursor-pointer"
          >
            {restarting ? "RESTARTING..." : "RESTART BACKEND"}
          </button>
        )}
      </div>
    </div>
  );
}
