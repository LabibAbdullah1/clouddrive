import { IconClose, IconCopy, IconDownload, IconFolderMove, IconTrash } from '../lib/icons';

export function BulkActionBar({
  count,
  fileCount,
  canEdit,
  busy,
  onDownload,
  onCut,
  onCopy,
  onDelete,
  onClear,
}: {
  count: number;
  fileCount?: number;
  canEdit: boolean;
  busy?: boolean;
  onDownload: () => void;
  onCut?: () => void;
  onCopy?: () => void;
  onDelete?: () => void;
  onClear: () => void;
}) {
  if (count <= 0) return null;
  const dlCount = fileCount ?? count;

  return (
    <div
      className="fixed bottom-6 left-1/2 z-40 hidden w-auto max-w-[92vw] -translate-x-1/2 flex-wrap items-center justify-between gap-3 rounded-full border border-[var(--accent)]/40 bg-[var(--surface)] px-4 py-2 shadow-[var(--shadow-overlay)] sm:flex"
      role="region"
      aria-label="Aksi item terpilih"
    >
      <div className="flex items-center gap-2">
        <span className="text-sm font-semibold text-[var(--accent)]">
          {count} item dipilih
        </span>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {dlCount > 0 && (
          <button
            type="button"
            className="btn min-h-[44px] px-3 text-xs sm:min-h-[36px]"
            disabled={busy}
            onClick={onDownload}
          >
            <IconDownload size={15} />
            <span>{dlCount > 1 ? 'Download ZIP' : 'Download'}</span>
          </button>
        )}
        {canEdit && onCut && (
          <button
            type="button"
            className="btn min-h-[44px] px-3 text-xs sm:min-h-[36px]"
            disabled={busy}
            onClick={onCut}
          >
            <IconFolderMove size={15} />
            <span>Potong</span>
          </button>
        )}
        {canEdit && onCopy && (
          <button
            type="button"
            className="btn min-h-[44px] px-3 text-xs sm:min-h-[36px]"
            disabled={busy}
            onClick={onCopy}
          >
            <IconCopy size={15} />
            <span>Salin</span>
          </button>
        )}
        {canEdit && onDelete && (
          <button
            type="button"
            className="btn btn-danger min-h-[44px] px-3 text-xs sm:min-h-[36px]"
            disabled={busy}
            onClick={onDelete}
          >
            <IconTrash size={15} />
            <span>Hapus</span>
          </button>
        )}
        <button
          type="button"
          className="btn btn-ghost min-h-[44px] min-w-[44px] px-2 text-xs sm:min-h-[36px] sm:min-w-0"
          disabled={busy}
          onClick={onClear}
          aria-label="Batal pilih"
          title="Batal pilih"
        >
          <IconClose size={16} />
        </button>
      </div>
    </div>
  );
}
