import { fileExtension, formatBytes, formatDate } from '../lib/format';
import {
  IconCopy,
  IconDownload,
  IconEdit,
  IconFile,
  IconFolder,
  IconFolderMove,
  IconInfo,
  IconShare,
  IconStar,
  IconTrash,
} from '../lib/icons';
import type { DirEntry, FileItem } from '../lib/types';
import { useEffect, useState } from 'react';
import { ActionMenu, type ActionMenuItem } from './ActionMenu';
import { FileTypeIcon, FolderTypeIcon } from './FileTypeIcon';
import { useLongPressController } from '../lib/useLongPress';

export const DRAG_ITEM_MIME = 'application/x-clouddrive-item';

export interface DragMovePayload {
  kind: 'file' | 'folder';
  id?: string;
  path: string;
  version?: number;
}

export function FileTable({
  entries,
  canEdit,
  canShare,
  selectedIds,
  selectedFolders,
  starredIds,
  onToggleStar,
  onToggleSelect,
  onToggleSelectFolder,
  onSelectSingleFile,
  onSelectSingleFolder,
  onToggleSelectAll,
  onOpenFolder,
  onOpenFile,
  onDownload,
  onInfoFile,
  onExtractZip,
  onRename,
  onMove,
  onCutFile,
  onCopyFile,
  onCutFolder,
  onCopyFolder,
  onRenameFolder,
  onDeleteFolder,
  onShareFile,
  onShareFolder,
  onDelete,
  onDropMove,
}: {
  entries: DirEntry[];
  canEdit: boolean;
  canShare: boolean;
  selectedIds?: Set<string>;
  selectedFolders?: Set<string>;
  starredIds?: Set<string>;
  onToggleStar?: (file: FileItem) => void;
  onToggleSelect?: (fileId: string) => void;
  onToggleSelectFolder?: (folderPath: string) => void;
  onSelectSingleFile?: (fileId: string) => void;
  onSelectSingleFolder?: (folderPath: string) => void;
  onToggleSelectAll?: (fileIds: string[], folderPaths: string[], checked: boolean) => void;
  onOpenFolder: (path: string) => void;
  onOpenFile: (file: FileItem) => void;
  onDownload: (file: FileItem) => void;
  onInfoFile?: (file: FileItem) => void;
  onExtractZip?: (file: FileItem) => void;
  onRename?: (file: FileItem) => void;
  onMove?: (file: FileItem) => void;
  onCutFile?: (file: FileItem) => void;
  onCopyFile?: (file: FileItem) => void;
  onCutFolder?: (path: string) => void;
  onCopyFolder?: (path: string) => void;
  onRenameFolder?: (path: string) => void;
  onDeleteFolder?: (path: string) => void;
  onShareFile?: (file: FileItem) => void;
  onShareFolder?: (path: string) => void;
  onDelete?: (file: FileItem) => void;
  onDropMove?: (payload: DragMovePayload, destFolder: string) => void;
}) {
  const [dropTarget, setDropTarget] = useState<string | null>(null);
  const [isDesktop, setIsDesktop] = useState(() =>
    typeof window !== 'undefined' ? window.matchMedia('(min-width: 640px)').matches : true,
  );
  useEffect(() => {
    if (typeof window === 'undefined') return;
    const mq = window.matchMedia('(min-width: 640px)');
    const onChange = (ev: MediaQueryListEvent) => setIsDesktop(ev.matches);
    setIsDesktop(mq.matches);
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);
  const longPress = useLongPressController();
  const selectableFiles = entries.filter((e): e is Extract<DirEntry, { kind: 'file' }> => e.kind === 'file');
  const selectableFolderEntries = entries.filter((e): e is Extract<DirEntry, { kind: 'folder' }> => e.kind === 'folder');
  const selectableIds = selectableFiles.map((e) => e.file.file_id);
  const selectableFolderPaths = selectableFolderEntries.map((e) => e.path);
  const showCheckboxes = Boolean(selectedIds && onToggleSelect);
  const selectionMode = showCheckboxes && ((selectedIds?.size ?? 0) + (selectedFolders?.size ?? 0) > 0);
  const totalSelectable = selectableIds.length + (onToggleSelectFolder ? selectableFolderPaths.length : 0);
  const allChecked =
    showCheckboxes &&
    totalSelectable > 0 &&
    selectableIds.every((id) => selectedIds!.has(id)) &&
    (!onToggleSelectFolder || selectableFolderPaths.every((p) => selectedFolders?.has(p)));

  const folderMenu = (path: string): ActionMenuItem[] => {
    const items: ActionMenuItem[] = [
      { label: 'Buka folder', icon: <IconFolder size={15} />, onSelect: () => onOpenFolder(path) },
    ];
    if (canEdit && onRenameFolder) {
      items.push({ label: 'Ubah nama', icon: <IconEdit size={15} />, onSelect: () => onRenameFolder(path) });
    }
    if (canEdit && onCutFolder) {
      items.push({ label: 'Potong (Pindahkan)', icon: <IconFolderMove size={15} />, onSelect: () => onCutFolder(path) });
    }
    if (canEdit && onCopyFolder) {
      items.push({ label: 'Salin folder', icon: <IconCopy size={15} />, onSelect: () => onCopyFolder(path) });
    }
    if (canShare && onShareFolder) {
      items.push({ label: 'Bagikan', icon: <IconShare size={15} />, onSelect: () => onShareFolder(path) });
    }
    if (canEdit && onDeleteFolder) {
      items.push({ label: 'Hapus folder', icon: <IconTrash size={15} />, danger: true, onSelect: () => onDeleteFolder(path) });
    }
    return items;
  };

  const fileMenu = (f: FileItem): ActionMenuItem[] => {
    const items: ActionMenuItem[] = [
      { label: 'Buka', icon: <IconFile size={15} />, onSelect: () => onOpenFile(f) },
      { label: 'Download', icon: <IconDownload size={15} />, onSelect: () => onDownload(f) },
    ];
    if (onInfoFile) {
      items.push({ label: 'Info file', icon: <IconInfo size={15} />, onSelect: () => onInfoFile(f) });
    }
    if (canEdit && onExtractZip && fileExtension(f.rel_path) === 'zip') {
      items.push({ label: 'Ekstrak ZIP di sini', icon: <IconFolder size={15} />, onSelect: () => onExtractZip(f) });
    }
    if (onToggleStar) {
      const isStar = Boolean(starredIds?.has(f.file_id));
      items.push({
        label: isStar ? 'Hapus favorit' : 'Favoritkan',
        icon: <IconStar size={15} filled={isStar} className={isStar ? 'text-[var(--warn)]' : ''} />,
        onSelect: () => onToggleStar(f),
      });
    }
    if (canEdit && onRename) {
      items.push({ label: 'Ubah nama', icon: <IconEdit size={15} />, onSelect: () => onRename(f) });
    }
    if (canEdit && onCutFile) {
      items.push({ label: 'Potong (Pindahkan)', icon: <IconFolderMove size={15} />, onSelect: () => onCutFile(f) });
    } else if (canEdit && onMove) {
      items.push({ label: 'Pindahkan', icon: <IconFolderMove size={15} />, onSelect: () => onMove(f) });
    }
    if (canEdit && onCopyFile) {
      items.push({ label: 'Salin', icon: <IconCopy size={15} />, onSelect: () => onCopyFile(f) });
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
    <div className="overflow-visible sm:rounded-[var(--radius-md)] sm:border sm:border-[var(--border)] sm:bg-[var(--surface)] sm:shadow-[var(--shadow-card)]">
      <div className="hidden sm:block">
        <table className="w-full border-collapse text-left text-sm">
          <thead>
            <tr className="border-b border-[var(--border)] bg-[var(--surface-subtle)] text-xs font-medium text-[var(--text-muted)]">
              {showCheckboxes && (
                <th className="w-10 rounded-tl-[var(--radius-md)] py-2.5 pl-4 pr-1">
                  <input
                    type="checkbox"
                    aria-label="Pilih semua item di halaman ini"
                    checked={allChecked}
                    disabled={totalSelectable === 0}
                    onChange={(ev) => onToggleSelectAll?.(selectableIds, selectableFolderPaths, ev.target.checked)}
                  />
                </th>
              )}
              <th className={`px-3 py-2.5 ${showCheckboxes ? '' : 'rounded-tl-[var(--radius-md)]'}`}>Nama</th>
              <th className="w-24 px-3 py-2.5 text-right">Ukuran</th>
              <th className="hidden w-40 px-3 py-2.5 md:table-cell">Diperbarui</th>
              <th className="w-14 rounded-tr-[var(--radius-md)] py-2.5 pr-3 text-right">
                <span className="sr-only">Aksi</span>
              </th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border)]">
            {entries.map((entry) => {
              if (entry.kind === 'folder') {
                const isFolderSelected = Boolean(selectedFolders?.has(entry.path));
                return (
                  <tr
                    key={`dir:${entry.path}`}
                    draggable={isDesktop && Boolean(canEdit && onDropMove)}
                    onDragStart={(ev) => {
                      if (!onDropMove) return;
                      const payload: DragMovePayload = { kind: 'folder', path: entry.path };
                      ev.dataTransfer.setData(DRAG_ITEM_MIME, JSON.stringify(payload));
                      ev.dataTransfer.effectAllowed = 'move';
                    }}
                    onDragOver={(ev) => {
                      if (!onDropMove || !ev.dataTransfer.types.includes(DRAG_ITEM_MIME)) return;
                      ev.preventDefault();
                      ev.stopPropagation();
                      ev.dataTransfer.dropEffect = 'move';
                      setDropTarget(entry.path);
                    }}
                    onDragLeave={() => {
                      setDropTarget((cur) => (cur === entry.path ? null : cur));
                    }}
                    onDrop={(ev) => {
                      const raw = ev.dataTransfer.getData(DRAG_ITEM_MIME);
                      if (!raw || !onDropMove) return;
                      ev.preventDefault();
                      ev.stopPropagation();
                      setDropTarget(null);
                      try {
                        onDropMove(JSON.parse(raw) as DragMovePayload, entry.path);
                      } catch {
                        // Ignore malformed drag payload.
                      }
                    }}
                    onClick={(ev) => {
                      if (!showCheckboxes) {
                        onOpenFolder(entry.path);
                        return;
                      }
                      if (ev.ctrlKey || ev.metaKey) onToggleSelectFolder?.(entry.path);
                      else if (onSelectSingleFolder) onSelectSingleFolder(entry.path);
                      else onOpenFolder(entry.path);
                    }}
                    onDoubleClick={() => onOpenFolder(entry.path)}
                    className={`cursor-pointer select-none transition-colors ${
                      dropTarget === entry.path
                        ? 'bg-[var(--accent-soft)] ring-2 ring-inset ring-[var(--accent)]'
                        : isFolderSelected
                          ? 'bg-[var(--accent-soft)] shadow-[inset_2px_0_0_0_var(--accent)]'
                          : 'hover:bg-[var(--surface-subtle)]'
                    }`}
                  >
                    {showCheckboxes && (
                      <td className="py-2.5 pl-4 pr-1">
                        {onToggleSelectFolder && (
                          <input
                            type="checkbox"
                            className="h-4 w-4 rounded accent-[var(--accent)]"
                            checked={isFolderSelected}
                            aria-label={`Pilih folder ${entry.name}`}
                            onClick={(ev) => ev.stopPropagation()}
                            onChange={() => onToggleSelectFolder(entry.path)}
                          />
                        )}
                      </td>
                    )}
                    <td className="min-w-0 px-3 py-2.5">
                      <div className="flex w-full min-w-0 items-center gap-2.5 text-left font-medium text-[var(--text)]">
                        <FolderTypeIcon variant="inline" />
                        <span className="truncate">{entry.name}</span>
                      </div>
                    </td>
                    <td className="whitespace-nowrap px-3 py-2.5 text-right text-xs text-[var(--text-muted)]">
                      {formatBytes(entry.sizeBytes)}
                    </td>
                    <td className="hidden whitespace-nowrap px-3 py-2.5 text-xs text-[var(--text-muted)] md:table-cell">
                      Folder · {entry.count} item
                    </td>
                    <td className="py-2 pr-3 text-right">
                      {!selectionMode && (
                        <ActionMenu label={`Aksi folder ${entry.name}`} items={folderMenu(entry.path)} />
                      )}
                    </td>
                  </tr>
                );
              }

              const f = entry.file;
              const isSelected = Boolean(selectedIds?.has(f.file_id));
              const isStar = Boolean(starredIds?.has(f.file_id));
              return (
                <tr
                  key={`file:${f.file_id}`}
                  draggable={isDesktop && Boolean(canEdit && onDropMove)}
                  onDragStart={(ev) => {
                    if (!onDropMove) return;
                    const payload: DragMovePayload = { kind: 'file', id: f.file_id, path: f.rel_path, version: f.version };
                    ev.dataTransfer.setData(DRAG_ITEM_MIME, JSON.stringify(payload));
                    ev.dataTransfer.effectAllowed = 'move';
                  }}
                  onClick={(ev) => {
                    if (!showCheckboxes) {
                      onOpenFile(f);
                      return;
                    }
                    if (ev.ctrlKey || ev.metaKey) onToggleSelect?.(f.file_id);
                    else if (onSelectSingleFile) onSelectSingleFile(f.file_id);
                    else onOpenFile(f);
                  }}
                  onDoubleClick={() => onOpenFile(f)}
                  className={`cursor-pointer select-none transition-colors ${
                    isSelected
                      ? 'bg-[var(--accent-soft)] shadow-[inset_2px_0_0_0_var(--accent)]'
                      : isStar
                        ? 'bg-[var(--warn-soft)]/55 hover:bg-[var(--warn-soft)]'
                        : 'hover:bg-[var(--surface-subtle)]'
                  }`}
                >
                  {showCheckboxes && (
                    <td className="py-2.5 pl-4 pr-1">
                      <input
                        type="checkbox"
                        className="h-4 w-4 rounded accent-[var(--accent)]"
                        checked={isSelected}
                        aria-label={`Pilih ${entry.name}`}
                        onClick={(ev) => ev.stopPropagation()}
                        onChange={() => onToggleSelect?.(f.file_id)}
                      />
                    </td>
                  )}
                  <td className="min-w-0 px-3 py-2.5">
                    <div className="flex w-full min-w-0 items-center gap-2.5 text-left font-medium text-[var(--text)]">
                      <FileTypeIcon fileName={entry.name} variant="inline" />
                      <span className="truncate">{entry.name}</span>
                      {starredIds?.has(f.file_id) && (
                        <IconStar size={14} filled className="shrink-0 text-[var(--warn)]" />
                      )}
                    </div>
                  </td>
                  <td className="whitespace-nowrap px-3 py-2.5 text-right text-xs text-[var(--text-muted)]">
                    {formatBytes(f.size_bytes)}
                  </td>
                  <td className="hidden whitespace-nowrap px-3 py-2.5 text-xs text-[var(--text-muted)] md:table-cell">
                    {formatDate(f.updated_at)}
                  </td>
                  <td className="py-2 pr-3 text-right">
                    {!selectionMode && (
                      <ActionMenu label={`Aksi ${entry.name}`} items={fileMenu(f)} />
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>

      {/* Mobile stacked rows */}
      <ul className="m-0 flex list-none flex-col gap-1 p-0 sm:hidden">
        {entries.map((entry) => {
          if (entry.kind === 'folder') {
            const isFolderSelected = Boolean(selectedFolders?.has(entry.path));
            return (
              <li
                key={`m-dir:${entry.path}`}
                {...(showCheckboxes && onToggleSelectFolder && !selectionMode
                  ? longPress.bind(() => onToggleSelectFolder(entry.path), true, `d:${entry.path}`)
                  : {})}
                onClick={() => {
                  if (longPress.consumeFired(`d:${entry.path}`)) return;
                  if (selectionMode) onToggleSelectFolder?.(entry.path);
                  else onOpenFolder(entry.path);
                }}
                className={`flex cursor-pointer touch-manipulation select-none items-center gap-2 rounded-[var(--radius-sm)] px-3 py-3 ${
                  isFolderSelected ? 'bg-[var(--accent-soft)]' : 'bg-[var(--surface)]'
                }`}
              >
                <div className="flex min-w-0 flex-1 items-center gap-3 text-left">
                  <FolderTypeIcon variant="inline" />
                  <div className="min-w-0 flex-1">
                    <p className="m-0 truncate text-[15px] font-medium text-[var(--text)]">
                      {entry.name}
                    </p>
                    <p className="mt-0.5 mb-0 text-xs text-[var(--text-muted)]">
                      {entry.count} item · {formatBytes(entry.sizeBytes)}
                    </p>
                  </div>
                </div>
                {selectionMode && showCheckboxes && onToggleSelectFolder ? (
                  <span className="inline-flex min-h-[44px] min-w-[44px] shrink-0 items-center justify-center">
                    <input
                      type="checkbox"
                      className="h-5 w-5 rounded accent-[var(--accent)]"
                      checked={isFolderSelected}
                      aria-label={`Pilih folder ${entry.name}`}
                      onClick={(ev) => ev.stopPropagation()}
                      onChange={() => onToggleSelectFolder(entry.path)}
                    />
                  </span>
                ) : (
                  <ActionMenu label={`Aksi folder ${entry.name}`} items={folderMenu(entry.path)} />
                )}
              </li>
            );
          }

          const f = entry.file;
          const isSelected = Boolean(selectedIds?.has(f.file_id));
          const isStar = Boolean(starredIds?.has(f.file_id));
          return (
            <li
              key={`m-file:${f.file_id}`}
              {...(showCheckboxes && !selectionMode
                ? longPress.bind(() => onToggleSelect?.(f.file_id), true, `f:${f.file_id}`)
                : {})}
              onClick={() => {
                if (longPress.consumeFired(`f:${f.file_id}`)) return;
                if (selectionMode) onToggleSelect?.(f.file_id);
                else onOpenFile(f);
              }}
              className={`flex cursor-pointer touch-manipulation select-none items-center gap-2 rounded-[var(--radius-sm)] px-3 py-3 ${
                isSelected ? 'bg-[var(--accent-soft)]' : isStar ? 'bg-[var(--warn-soft)]/60' : 'bg-[var(--surface)]'
              }`}
            >
              <div className="flex min-w-0 flex-1 items-center gap-2.5 text-left">
                <FileTypeIcon fileName={entry.name} variant="inline" />
                <div className="min-w-0 flex-1">
                  <p className="m-0 flex items-center gap-1.5 truncate text-[15px] font-medium text-[var(--text)]">
                    <span className="truncate">{entry.name}</span>
                    {starredIds?.has(f.file_id) && (
                      <IconStar size={14} filled className="shrink-0 text-[var(--warn)]" />
                    )}
                  </p>
                  <p className="mt-0.5 mb-0 text-xs text-[var(--text-muted)]">
                    {formatBytes(f.size_bytes)}
                  </p>
                </div>
              </div>
              {selectionMode && showCheckboxes ? (
                <span className="inline-flex min-h-[44px] min-w-[44px] shrink-0 items-center justify-center">
                  <input
                    type="checkbox"
                    className="h-5 w-5 rounded accent-[var(--accent)]"
                    checked={isSelected}
                    aria-label={`Pilih ${entry.name}`}
                    onClick={(ev) => ev.stopPropagation()}
                    onChange={() => onToggleSelect?.(f.file_id)}
                  />
                </span>
              ) : (
                <ActionMenu label={`Aksi ${entry.name}`} items={fileMenu(f)} />
              )}
            </li>
          );
        })}
      </ul>
    </div>
  );
}
