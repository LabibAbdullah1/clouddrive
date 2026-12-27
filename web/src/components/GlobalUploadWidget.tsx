import { useEffect, useRef, useState } from 'react';
import { formatBytes } from '../lib/format';
import { IconChevronRight, IconClose, IconUpload } from '../lib/icons';
import type { UploadProgressItem } from '../lib/types';

function formatETA(sec?: number): string {
  if (!sec || !Number.isFinite(sec) || sec <= 0) return '';
  if (sec < 60) return `~${sec}d lagi`;
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  if (m < 60) return s > 0 ? `~${m}m ${s}d lagi` : `~${m}m lagi`;
  const h = Math.floor(m / 60);
  const rm = m % 60;
  return `~${h}j ${rm}m lagi`;
}

export function GlobalUploadWidget({
  items,
  onDismiss,
  onClearFinished,
}: {
  items: UploadProgressItem[];
  onDismiss: (id: string) => void;
  onClearFinished: () => void;
}) {
  const [minimized, setMinimized] = useState(false);
  const prevLenRef = useRef(0);

  // Automatically expand whenever a new upload item is added.
  useEffect(() => {
    if (items.length > prevLenRef.current) {
      setMinimized(false);
    }
    prevLenRef.current = items.length;
  }, [items.length]);

  if (items.length === 0) return null;

  const activeItems = items.filter((u) => u.status === 'uploading');
  const errorCount = items.filter((u) => u.status === 'error').length;
  const doneCount = items.filter((u) => u.status === 'done').length;

  const totalBytes = activeItems.reduce((sum, u) => sum + u.total, 0);
  const loadedBytes = activeItems.reduce((sum, u) => sum + u.loaded, 0);
  const avgPercent =
    activeItems.length > 0
      ? totalBytes > 0
        ? Math.round((loadedBytes / totalBytes) * 100)
        : Math.round(activeItems.reduce((sum, u) => sum + u.percent, 0) / activeItems.length)
      : 100;

  const headerText =
    activeItems.length > 0
      ? `Mengunggah ${activeItems.length} file · ${avgPercent}%`
      : errorCount > 0
        ? `${doneCount} selesai · ${errorCount} gagal`
        : `${doneCount} upload selesai`;

  return (
    <aside
      aria-label="Antrean upload"
      aria-live="polite"
      className="fixed inset-x-3 bottom-[calc(72px+env(safe-area-inset-bottom))] z-40 overflow-hidden rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface)] shadow-[var(--shadow-overlay)] lg:inset-x-auto lg:right-5 lg:bottom-5 lg:w-[360px]"
    >
      {/* Header bar */}
      <div className="flex items-center justify-between gap-2 bg-[var(--surface-subtle)] px-3.5 py-2.5">
        <button
          type="button"
          onClick={() => setMinimized((v) => !v)}
          className="flex min-w-0 flex-1 items-center gap-2 text-left text-xs font-semibold text-[var(--text)]"
          aria-expanded={!minimized}
        >
          <span
            className={`inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-full ${
              activeItems.length > 0
                ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                : errorCount > 0
                  ? 'bg-[var(--danger-soft)] text-[var(--danger)]'
                  : 'bg-[var(--ok-soft)] text-[var(--ok)]'
            }`}
          >
            <IconUpload size={13} />
          </span>
          <span className="truncate tabular-nums">{headerText}</span>
        </button>

        <div className="flex shrink-0 items-center gap-1">
          <button
            type="button"
            onClick={() => setMinimized((v) => !v)}
            aria-label={minimized ? 'Perluas panel upload' : 'Perkecil panel upload'}
            title={minimized ? 'Perluas' : 'Perkecil'}
            className="btn btn-ghost min-h-[32px] min-w-[32px] px-1.5"
          >
            <IconChevronRight
              size={15}
              className={`transition-transform duration-150 ${minimized ? '-rotate-90' : 'rotate-90'}`}
            />
          </button>
          {activeItems.length === 0 && (
            <button
              type="button"
              onClick={onClearFinished}
              aria-label="Tutup panel upload"
              title="Tutup"
              className="btn btn-ghost min-h-[32px] min-w-[32px] px-1.5"
            >
              <IconClose size={15} />
            </button>
          )}
        </div>
      </div>

      {/* Slim overall progress bar when minimized */}
      {minimized && activeItems.length > 0 && (
        <div className="h-1 w-full bg-[var(--border)]">
          <div
            className="h-full bg-[var(--accent)] transition-[width] duration-150 ease-out"
            style={{ width: `${avgPercent}%` }}
          />
        </div>
      )}

      {/* Expandable item list */}
      {!minimized && (
        <div className="max-h-[42dvh] divide-y divide-[var(--border)] overflow-y-auto overscroll-contain">
          {items.map((item) => {
            const etaText = formatETA(item.etaSeconds);
            const speedText =
              item.speedBps && item.speedBps > 0 ? `${formatBytes(item.speedBps)}/d` : '';
            return (
              <div key={item.id} className="flex items-center gap-3 px-3.5 py-2.5">
                <div className="min-w-0 flex-1">
                  <div className="flex items-center justify-between gap-2 text-xs">
                    <span className="flex min-w-0 items-center gap-1.5">
                      <span className="truncate font-medium text-[var(--text)]">{item.name}</span>
                      {item.resumed && item.status === 'uploading' && (
                        <span className="shrink-0 rounded bg-[var(--accent-soft)] px-1 py-0.5 text-[10px] font-medium text-[var(--accent)]">
                          Lanjutan
                        </span>
                      )}
                    </span>
                    <span className="shrink-0 tabular-nums text-[11px] text-[var(--text-muted)]">
                      {item.status === 'uploading' && `${item.percent}%`}
                      {item.status === 'done' && (
                        <span className="font-medium text-[var(--ok)]">Selesai</span>
                      )}
                      {item.status === 'error' && (
                        <span className="font-medium text-[var(--danger)]">Gagal</span>
                      )}
                    </span>
                  </div>
                  {item.status === 'uploading' && (
                    <>
                      <div className="mt-1.5 h-1.5 w-full overflow-hidden rounded bg-[var(--surface-subtle)]">
                        <div
                          className="h-full rounded bg-[var(--accent)] transition-[width] duration-150 ease-out"
                          style={{ width: `${item.percent}%` }}
                        />
                      </div>
                      <p className="mt-1 mb-0 tabular-nums text-[11px] text-[var(--text-muted)]">
                        {[
                          `${formatBytes(item.loaded)} / ${formatBytes(item.total)}`,
                          speedText,
                          etaText,
                        ]
                          .filter(Boolean)
                          .join(' · ')}
                      </p>
                    </>
                  )}
                  {item.status === 'error' && item.error && (
                    <p className="mt-1 mb-0 text-[11px] text-[var(--danger)]">{item.error}</p>
                  )}
                </div>
                {item.status === 'uploading' && item.abort ? (
                  <button
                    type="button"
                    className="btn btn-ghost min-h-[34px] px-2 text-xs"
                    onClick={item.abort}
                    aria-label={`Batalkan upload ${item.name}`}
                  >
                    Batal
                  </button>
                ) : (
                  <button
                    type="button"
                    className="btn btn-ghost min-h-[34px] min-w-[34px] px-1.5"
                    onClick={() => onDismiss(item.id)}
                    aria-label={`Tutup notifikasi ${item.name}`}
                  >
                    <IconClose size={14} />
                  </button>
                )}
              </div>
            );
          })}
        </div>
      )}
    </aside>
  );
}
