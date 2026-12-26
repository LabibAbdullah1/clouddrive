import { formatBytes } from '../lib/format';
import {
  IconDownload,
  IconEdit,
  IconFile,
  IconFolder,
  IconFolderMove,
  IconShare,
  IconTrash,
} from '../lib/icons';
import type { DirEntry, FileItem } from '../lib/types';
import { ActionMenu, type ActionMenuItem } from './ActionMenu';

export function FileGrid({
  entries,
  canEdit,
  canShare,
  selectedIds,
  onToggleSelect,
  onOpenFolder,
  onOpenFile,
  onDownload,
  onRename,
  onMove,
  onShareFile,
  onShareFolder,
  onDelete,
}: {
  entries: DirEntry[];
  canEdit: boolean;
  canShare: boolean;
  selectedIds?: Set<string>;
  onToggleSelect?: (fileId: string) => void;
  onOpenFolder: (path: string) => void;
  onOpenFile: (file: FileItem) => void;
  onDownload: (file: FileItem) => void;
  onRename?: (file: FileItem) => void;
  onMove?: (file: FileItem) => void;
  onShareFile?: (file: FileItem) => void;
  onShareFolder?: (path: string) => void;
  onDelete?: (file: FileItem) => void;
}) {
  const showCheckboxes = Boolean(selectedIds && onToggleSelect);

  const folderMenu = (path: string): ActionMenuItem[] => {
    const items: ActionMenuItem[] = [
      { label: 'Buka folder', icon: <IconFolder size={15} />, onSelect: () => onOpenFolder(path) },
    ];
    if (canShare && onShareFolder) {
      items.push({ label: 'Bagikan', icon: <IconShare size={15} />, onSelect: () => onShareFolder(path) });
    }
    return items;
  };

  const fileMenu = (f: FileItem): ActionMenuItem[] => {
    const items: ActionMenuItem[] = [
      { label: 'Buka', icon: <IconFile size={15} />, onSelect: () => onOpenFile(f) },
      { label: 'Download', icon: <IconDownload size={15} />, onSelect: () => onDownload(f) },
    ];
    if (canEdit && onRename) {
      items.push({ label: 'Ubah nama', icon: <IconEdit size={15} />, onSelect: () => onRename(f) });
    }
    if (canEdit && onMove) {
      items.push({ label: 'Pindahkan', icon: <IconFolderMove size={15} />, onSelect: () => onMove(f) });
    }
    if (canShare && onShareFile) {
      items.push({ label: 'Bagikan', icon: <IconShare size={15} />, onSelect: () => onShareFile(f) });
    }
    if (canEdit && onDelete) {
      items.push({ label: 'Hapus', icon: <IconTrash size={15} />, danger: true, onSelect: () => onDelete(f) });
    }
    return items;
  };

  return (
    <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,185px),1fr))] gap-3 sm:grid-cols-[repeat(auto-fill,minmax(210px,1fr))]">
      {entries.map((entry) => {
        if (entry.kind === 'folder') {
          return (
            <div
              key={`g-dir:${entry.path}`}
              className="surface-card flex flex-col gap-2.5 p-3"
            >
              <div className="flex items-start justify-between gap-2">
                <span className="inline-flex h-10 w-10 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent-soft)] text-[var(--accent)]">
                  <IconFolder size={22} />
                </span>
                <ActionMenu label={`Aksi folder ${entry.name}`} items={folderMenu(entry.path)} />
              </div>
              <button
                type="button"
                onClick={() => onOpenFolder(entry.path)}
                className="flex min-w-0 flex-1 flex-col items-start gap-0.5 text-left"
              >
                <span className="line-clamp-2 w-full break-words text-sm font-semibold text-[var(--text)]">
                  {entry.name}
                </span>
                <span className="text-xs text-[var(--text-muted)]">{entry.count} item</span>
              </button>
            </div>
          );
        }

        const f = entry.file;
        const isSelected = Boolean(selectedIds?.has(f.file_id));
        return (
          <div
            key={`g-file:${f.file_id}`}
            className={`surface-card flex flex-col gap-2.5 p-3 transition-colors ${
              isSelected ? 'border-[var(--accent)] bg-[var(--accent-soft)]/50' : ''
            }`}
          >
            <div className="flex items-start justify-between gap-2">
              <div className="flex items-center gap-2">
                {showCheckboxes && (
                  <input
                    type="checkbox"
                    className="h-4 w-4 rounded"
                    checked={isSelected}
                    aria-label={`Pilih ${entry.name}`}
                    onChange={() => onToggleSelect?.(f.file_id)}
                  />
                )}
                <span className="inline-flex h-10 w-10 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--surface-subtle)] text-[var(--text-muted)]">
                  <IconFile size={22} />
                </span>
              </div>
              <ActionMenu label={`Aksi ${entry.name}`} items={fileMenu(f)} />
            </div>
            <button
              type="button"
              onClick={() => onOpenFile(f)}
              className="flex min-w-0 flex-1 flex-col items-start gap-0.5 text-left"
            >
              <span className="line-clamp-2 w-full break-words text-sm font-medium text-[var(--text)]">
                {entry.name}
              </span>
              <span className="text-xs text-[var(--text-muted)]">{formatBytes(f.size_bytes)}</span>
            </button>
          </div>
        );
      })}
    </div>
  );
}
