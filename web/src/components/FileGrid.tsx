import { formatBytes } from '../lib/format';
import {
  IconDownload,
  IconEdit,
  IconFile,
  IconFolder,
  IconShare,
  IconTrash,
} from '../lib/icons';
import type { DirEntry, FileItem } from '../lib/types';

export function FileGrid({
  entries,
  canEdit,
  canShare,
  onOpenFolder,
  onOpenFile,
  onDownload,
  onRename,
  onShareFile,
  onShareFolder,
  onDelete,
}: {
  entries: DirEntry[];
  canEdit: boolean;
  canShare: boolean;
  onOpenFolder: (path: string) => void;
  onOpenFile: (file: FileItem) => void;
  onDownload: (file: FileItem) => void;
  onRename?: (file: FileItem) => void;
  onShareFile?: (file: FileItem) => void;
  onShareFolder?: (path: string) => void;
  onDelete?: (file: FileItem) => void;
}) {
  return (
    <div className="grid grid-cols-1 gap-3 min-[420px]:grid-cols-2 md:grid-cols-3 lg:grid-cols-4">
      {entries.map((entry) => {
        if (entry.kind === 'folder') {
          return (
            <div
              key={`g-dir:${entry.path}`}
              className="surface-card flex flex-col justify-between gap-3 p-3.5"
            >
              <button
                type="button"
                onClick={() => onOpenFolder(entry.path)}
                className="flex flex-col items-start gap-2.5 text-left"
              >
                <span className="inline-flex h-10 w-10 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent-soft)] text-[var(--accent)]">
                  <IconFolder size={22} />
                </span>
                <span className="w-full break-words text-sm font-semibold text-[var(--text)]">
                  {entry.name}
                </span>
                <span className="text-xs text-[var(--text-muted)]">{entry.count} item</span>
              </button>
              <div className="flex gap-1.5 border-t border-[var(--border)] pt-2.5">
                <button
                  type="button"
                  className="btn min-h-[38px] flex-1 px-2 text-xs"
                  onClick={() => onOpenFolder(entry.path)}
                >
                  Buka
                </button>
                {canShare && onShareFolder && (
                  <button
                    type="button"
                    className="btn btn-primary min-h-[38px] px-2.5 text-xs"
                    onClick={() => onShareFolder(entry.path)}
                    aria-label={`Bagikan folder ${entry.name}`}
                  >
                    <IconShare size={15} />
                  </button>
                )}
              </div>
            </div>
          );
        }

        const f = entry.file;
        return (
          <div
            key={`g-file:${f.file_id}`}
            className="surface-card flex flex-col justify-between gap-3 p-3.5"
          >
            <button
              type="button"
              onClick={() => onOpenFile(f)}
              className="flex flex-col items-start gap-2.5 text-left"
            >
              <span className="inline-flex h-10 w-10 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--surface-subtle)] text-[var(--text-muted)]">
                <IconFile size={22} />
              </span>
              <span className="w-full break-words text-sm font-medium text-[var(--text)]">
                {entry.name}
              </span>
              <span className="text-xs text-[var(--text-muted)]">{formatBytes(f.size_bytes)}</span>
            </button>
            <div className="flex flex-wrap gap-1 border-t border-[var(--border)] pt-2.5">
              <button
                type="button"
                className="btn btn-ghost min-h-[38px] flex-1 px-2 text-xs"
                onClick={() => onDownload(f)}
                aria-label={`Download ${entry.name}`}
                title="Download"
              >
                <IconDownload size={15} />
              </button>
              {canEdit && onRename && (
                <button
                  type="button"
                  className="btn btn-ghost min-h-[38px] flex-1 px-2 text-xs"
                  onClick={() => onRename(f)}
                  aria-label={`Ubah nama ${entry.name}`}
                  title="Ubah nama"
                >
                  <IconEdit size={15} />
                </button>
              )}
              {canShare && onShareFile && (
                <button
                  type="button"
                  className="btn btn-ghost min-h-[38px] flex-1 px-2 text-xs text-[var(--accent)]"
                  onClick={() => onShareFile(f)}
                  aria-label={`Bagikan ${entry.name}`}
                  title="Bagikan"
                >
                  <IconShare size={15} />
                </button>
              )}
              {canEdit && onDelete && (
                <button
                  type="button"
                  className="btn btn-ghost min-h-[38px] flex-1 px-2 text-xs text-[var(--danger)]"
                  onClick={() => onDelete(f)}
                  aria-label={`Hapus ${entry.name}`}
                  title="Hapus"
                >
                  <IconTrash size={15} />
                </button>
              )}
            </div>
          </div>
        );
      })}
    </div>
  );
}
