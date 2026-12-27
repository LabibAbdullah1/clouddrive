import { IconClose, IconCopy, IconFolderMove } from '../lib/icons';

export interface ClipboardItem {
  mode: 'cut' | 'copy';
  files: { file_id: string; rel_path: string; version: number }[];
  folders: string[];
}

export function ClipboardBar({
  clipboard,
  currentFolder,
  busy,
  onPaste,
  onCancel,
}: {
  clipboard: ClipboardItem | null;
  currentFolder: string;
  busy?: boolean;
  onPaste: () => void;
  onCancel: () => void;
}) {
  if (!clipboard) return null;
  const total = clipboard.files.length + clipboard.folders.length;
  if (total === 0) return null;

  const isCut = clipboard.mode === 'cut';
  return (
    <div
      className="fixed bottom-6 left-1/2 z-40 hidden w-auto max-w-[92vw] -translate-x-1/2 items-center justify-between gap-3 rounded-full border border-[var(--accent)]/45 bg-[var(--surface)] px-4 py-2 shadow-[var(--shadow-overlay)] sm:flex"
      role="region"
      aria-label="Clipboard pindah atau salin"
    >
      <div className="flex min-w-0 items-center gap-2 text-sm">
        {isCut ? (
          <IconFolderMove size={16} className="shrink-0 text-[var(--accent)]" />
        ) : (
          <IconCopy size={16} className="shrink-0 text-[var(--accent)]" />
        )}
        <span className="truncate font-medium text-[var(--text)]">
          {isCut ? 'Potong' : 'Salin'} {total} item. Buka folder tujuan lalu klik Tempel.
        </span>
      </div>
      <div className="flex items-center gap-2">
        <button
          type="button"
          className="btn btn-primary min-h-[44px] px-3 text-xs sm:min-h-[36px]"
          disabled={busy}
          onClick={onPaste}
        >
          {busy ? 'Memproses...' : `Tempel di ${currentFolder || 'Root'}`}
        </button>
        <button
          type="button"
          className="btn btn-ghost min-h-[44px] min-w-[44px] px-2 text-xs sm:min-h-[36px] sm:min-w-0"
          disabled={busy}
          onClick={onCancel}
          aria-label="Batal tempel"
          title="Batal"
        >
          <IconClose size={16} />
        </button>
      </div>
    </div>
  );
}
