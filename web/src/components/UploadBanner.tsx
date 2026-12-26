import { formatBytes } from '../lib/format';
import { IconClose } from '../lib/icons';
import type { UploadProgressItem } from '../lib/types';

export function UploadBanner({
  items,
  onDismiss,
}: {
  items: UploadProgressItem[];
  onDismiss: (id: string) => void;
}) {
  if (items.length === 0) return null;

  return (
    <section
      className="surface-card mb-4 divide-y divide-[var(--border)] overflow-hidden"
      aria-label="Progres upload"
      aria-live="polite"
    >
      {items.map((item) => (
        <div key={item.id} className="flex items-center gap-3 px-4 py-3">
          <div className="min-w-0 flex-1">
            <div className="flex items-center justify-between gap-2 text-sm">
              <span className="truncate font-medium text-[var(--text)]">{item.name}</span>
              <span className="shrink-0 text-xs text-[var(--text-muted)]">
                {item.status === 'uploading' &&
                  `${item.percent}% (${formatBytes(item.loaded)} / ${formatBytes(item.total)})`}
                {item.status === 'done' && (
                  <span className="font-medium text-[var(--ok)]">Selesai</span>
                )}
                {item.status === 'error' && (
                  <span className="font-medium text-[var(--danger)]">Gagal</span>
                )}
              </span>
            </div>
            {item.status === 'uploading' && (
              <div className="mt-1.5 h-1.5 w-full overflow-hidden rounded bg-[var(--surface-subtle)]">
                <div
                  className="h-full rounded bg-[var(--accent)] transition-[width] duration-150 ease-out"
                  style={{ width: `${item.percent}%` }}
                />
              </div>
            )}
            {item.status === 'error' && item.error && (
              <p className="mt-1 mb-0 text-xs text-[var(--danger)]">{item.error}</p>
            )}
          </div>
          {item.status === 'uploading' && item.abort ? (
            <button
              type="button"
              className="btn btn-ghost px-2.5 text-xs"
              onClick={item.abort}
              aria-label={`Batalkan upload ${item.name}`}
            >
              Batal
            </button>
          ) : (
            <button
              type="button"
              className="btn btn-ghost tap-target px-2"
              onClick={() => onDismiss(item.id)}
              aria-label={`Tutup notifikasi ${item.name}`}
            >
              <IconClose size={16} />
            </button>
          )}
        </div>
      ))}
    </section>
  );
}
