import type { ReactNode } from 'react';

export function LoadingState({
  message,
  variant = 'list',
}: {
  message: string;
  variant?: 'list' | 'grid' | 'cards';
}) {
  if (variant === 'grid') {
    return (
      <div className="flex flex-col gap-4" role="status" aria-live="polite">
        <span className="sr-only">{message}</span>
        {/* Folder skeleton matching FileGrid (2-col mobile cards, compact horizontal desktop chips) */}
        <div
          aria-hidden="true"
          className="grid grid-cols-2 gap-2.5 sm:grid-cols-[repeat(auto-fill,minmax(220px,1fr))] sm:gap-2.5"
        >
          {[0, 1, 2, 3].map((idx) => (
            <div
              key={`sf-${idx}`}
              className="surface-card flex flex-col gap-2 p-2.5 sm:min-h-[52px] sm:flex-row sm:items-center sm:py-2 sm:pl-3 sm:pr-2"
            >
              <div className="flex min-w-0 flex-1 items-center gap-2">
                <div className="h-5 w-5 shrink-0 animate-pulse rounded bg-[var(--surface-subtle)]" />
                <div className="h-3.5 w-3/5 animate-pulse rounded bg-[var(--surface-subtle)]" />
              </div>
              <div className="aspect-[16/10] w-full animate-pulse rounded-[var(--radius-sm)] bg-[var(--surface-subtle)] sm:hidden" />
            </div>
          ))}
        </div>
        {/* File card skeleton matching FileGrid aspect-[16/10] cards */}
        <div
          aria-hidden="true"
          className="grid grid-cols-2 gap-2.5 sm:grid-cols-[repeat(auto-fill,minmax(210px,1fr))] sm:gap-3"
        >
          {[0, 1, 2, 3, 4, 5].map((idx) => (
            <div key={`sg-${idx}`} className="surface-card flex flex-col gap-2 p-2.5 sm:p-3">
              <div className="flex min-h-[28px] items-center justify-between">
                <div className="hidden h-4 w-4 animate-pulse rounded bg-[var(--surface-subtle)] sm:block" />
                <div className="ml-auto h-5 w-2 animate-pulse rounded bg-[var(--surface-subtle)]" />
              </div>
              <div className="aspect-[16/10] w-full animate-pulse rounded-[var(--radius-sm)] bg-[var(--surface-subtle)]" />
              <div className="flex flex-col gap-1.5">
                <div
                  className={`h-3.5 animate-pulse rounded bg-[var(--surface-subtle)] ${
                    idx % 2 === 0 ? 'w-4/5' : 'w-3/5'
                  }`}
                />
                <div className="h-2.5 w-14 animate-pulse rounded bg-[var(--surface-subtle)]" />
              </div>
            </div>
          ))}
        </div>
      </div>
    );
  }

  if (variant === 'cards') {
    return (
      <div className="flex flex-col gap-3" role="status" aria-live="polite">
        <span className="sr-only">{message}</span>
        {[0, 1, 2].map((idx) => (
          <div
            key={`sc-${idx}`}
            aria-hidden="true"
            className="surface-card flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between"
          >
            <div className="flex min-w-0 flex-1 flex-col gap-2">
              <div className="h-4 w-1/2 animate-pulse rounded bg-[var(--surface-subtle)]" />
              <div className="h-3 w-1/3 animate-pulse rounded bg-[var(--surface-subtle)]" />
            </div>
            <div className="flex gap-2">
              <div className="h-9 w-16 animate-pulse rounded-[var(--radius-sm)] bg-[var(--surface-subtle)]" />
              <div className="h-9 w-24 animate-pulse rounded-[var(--radius-sm)] bg-[var(--surface-subtle)]" />
            </div>
          </div>
        ))}
      </div>
    );
  }

  // Default: 'list' variant matching exact FileTable desktop table & mobile gap-1 stack
  return (
    <div
      className="overflow-visible sm:rounded-[var(--radius-md)] sm:border sm:border-[var(--border)] sm:bg-[var(--surface)] sm:shadow-[var(--shadow-card)]"
      role="status"
      aria-live="polite"
    >
      <span className="sr-only">{message}</span>
      {/* Desktop table skeleton */}
      <div className="hidden sm:block" aria-hidden="true">
        <table className="w-full border-collapse text-left text-sm">
          <thead>
            <tr className="border-b border-[var(--border)] bg-[var(--surface-subtle)] text-xs font-medium text-[var(--text-muted)]">
              <th className="w-10 py-2.5 pl-4 pr-1" />
              <th className="px-3 py-2.5">Nama</th>
              <th className="w-24 px-3 py-2.5 text-right">Ukuran</th>
              <th className="hidden w-40 px-3 py-2.5 md:table-cell">Diperbarui</th>
              <th className="w-14 py-2.5 pr-3" />
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border)]">
            {[0, 1, 2, 3, 4, 5].map((idx) => (
              <tr key={`st-${idx}`}>
                <td className="py-3 pl-4 pr-1">
                  <div className="h-4 w-4 animate-pulse rounded bg-[var(--surface-subtle)]" />
                </td>
                <td className="px-3 py-3">
                  <div className="flex items-center gap-2.5">
                    <div className="h-5 w-5 shrink-0 animate-pulse rounded bg-[var(--surface-subtle)]" />
                    <div
                      className={`h-3.5 animate-pulse rounded bg-[var(--surface-subtle)] ${
                        idx % 3 === 0 ? 'w-3/5' : idx % 3 === 1 ? 'w-2/5' : 'w-1/2'
                      }`}
                    />
                  </div>
                </td>
                <td className="px-3 py-3">
                  <div className="ml-auto h-3 w-12 animate-pulse rounded bg-[var(--surface-subtle)]" />
                </td>
                <td className="hidden px-3 py-3 md:table-cell">
                  <div className="h-3 w-24 animate-pulse rounded bg-[var(--surface-subtle)]" />
                </td>
                <td className="py-3 pr-3">
                  <div className="ml-auto h-4 w-2 animate-pulse rounded bg-[var(--surface-subtle)]" />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {/* Mobile stacked rows skeleton */}
      <ul className="m-0 flex list-none flex-col gap-1 p-0 sm:hidden" aria-hidden="true">
        {[0, 1, 2, 3, 4, 5].map((idx) => (
          <li
            key={`sm-${idx}`}
            className="flex items-center gap-3 rounded-[var(--radius-sm)] bg-[var(--surface)] px-3 py-3"
          >
            <div className="h-7 w-7 shrink-0 animate-pulse rounded-[var(--radius-sm)] bg-[var(--surface-subtle)]" />
            <div className="flex min-w-0 flex-1 flex-col gap-1.5">
              <div
                className={`h-3.5 animate-pulse rounded bg-[var(--surface-subtle)] ${
                  idx % 3 === 0 ? 'w-3/5' : idx % 3 === 1 ? 'w-2/5' : 'w-1/2'
                }`}
              />
              <div className="h-2.5 w-20 animate-pulse rounded bg-[var(--surface-subtle)]" />
            </div>
            <div className="h-5 w-2 shrink-0 animate-pulse rounded bg-[var(--surface-subtle)]" />
          </li>
        ))}
      </ul>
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
