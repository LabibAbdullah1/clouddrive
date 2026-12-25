import type { ReactNode } from 'react';

export function LoadingState({ message }: { message: string }) {
  return (
    <div
      className="surface-card flex flex-col items-center justify-center px-6 py-12 text-center"
      role="status"
      aria-live="polite"
    >
      <div
        className="mb-3 h-5 w-5 rounded-full border-2 border-[var(--border-strong)] border-t-[var(--accent)]"
        aria-hidden="true"
      />
      <p className="m-0 text-sm text-[var(--text-muted)]">{message}</p>
    </div>
  );
}

export function ErrorState({
  title = 'Gagal memuat data',
  message,
  onRetry,
}: {
  title?: string;
  message: string;
  onRetry?: () => void;
}) {
  return (
    <div
      className="surface-card flex flex-col items-center justify-center px-6 py-12 text-center"
      role="alert"
    >
      <h2 className="m-0 text-base font-semibold text-[var(--danger)]">{title}</h2>
      <p className="mt-1.5 mb-0 max-w-md text-sm text-[var(--text-muted)]">{message}</p>
      {onRetry && (
        <button type="button" className="btn mt-4" onClick={onRetry}>
          Coba lagi
        </button>
      )}
    </div>
  );
}

export function EmptyState({
  title,
  description,
  action,
}: {
  title: string;
  description: string;
  action?: ReactNode;
}) {
  return (
    <div className="surface-card flex flex-col items-center justify-center px-6 py-14 text-center">
      <h2 className="m-0 text-base font-semibold text-[var(--text)]">{title}</h2>
      <p className="mt-1.5 mb-0 max-w-md text-sm text-[var(--text-muted)]">{description}</p>
      {action && <div className="mt-4 flex flex-wrap justify-center gap-2">{action}</div>}
    </div>
  );
}
