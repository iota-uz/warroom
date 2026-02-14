interface ErrorBannerProps {
  message: string;
}

export function ErrorBanner({ message }: ErrorBannerProps) {
  return (
    <div className="mx-4 mb-2 px-4 py-3 bg-error/10 border border-error/30 rounded-md text-error text-xs font-mono">
      {message}
    </div>
  );
}
