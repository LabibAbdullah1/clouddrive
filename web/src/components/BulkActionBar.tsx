import { IconClose, IconCopy, IconDownload, IconFolderMove, IconTrash } from '../lib/icons';

export function BulkActionBar({
  count,
  canEdit,
  busy,
  onDownload,
  onCut,
  onCopy,
  onMove,
  onDelete,
  onClear,
}: {
  count: number;
  canEdit: boolean;
  busy?: boolean;
  onDownload: () => void;
  onCut?: () => void;
  onCopy?: () => void;
  onMove?: () => void;
  onDelete?: () => void;
  onClear: () => void;
}) {
  if (count <= 0) return null;

  return (
    <div
      className="surface-card mb-3 flex flex-wrap items-center justify-between gap-2 border-[var(--accent)]/40 bg-[var(--accent-soft)] px-3.5 py-2.5"
      role="region"
      aria-label="Aksi file terpilih"
    >
      <div className="flex items-center gap-2">
        <span className="text-sm font-semibold text-[var(--accent)]">
          {count} file dipilih
        </span>
      </div>
      <div className="flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          className="btn min-h-[36px] px-3 text-xs"
          disabled={busy}
          onClick={onDownload}
        >
          <IconDownload size={15} />
          <span>{count > 1 ? 'Download ZIP' : 'Download'}</span>
        </button>
        {canEdit && onCut && (
          <button
            type="button"
            className="btn min-h-[36px] px-3 text-xs"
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
            className="btn min-h-[36px] px-3 text-xs"
            disabled={busy}
            onClick={onCopy}
          >
            <IconCopy size={15} />
            <span>Salin</span>
          </button>
        )}
        {canEdit && onMove && (
          <button
            type="button"
            className="btn min-h-[36px] px-3 text-xs"
            disabled={busy}
            onClick={onMove}
          >
            <IconFolderMove size={15} />
            <span>Pindahkan</span>
          </button>
        )}
        {canEdit && onDelete && (
          <button
            type="button"
            className="btn btn-danger min-h-[36px] px-3 text-xs"
            disabled={busy}
            onClick={onDelete}
          >
            <IconTrash size={15} />
            <span>Hapus</span>
          </button>
        )}
        <button
          type="button"
          className="btn btn-ghost min-h-[36px] px-2 text-xs"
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
