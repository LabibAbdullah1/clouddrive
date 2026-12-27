import { useEffect, useState } from 'react';
import { formatBytes, previewKind } from '../lib/format';
import {
  IconCopy,
  IconDownload,
  IconEdit,
  IconFile,
  IconFolder,
  IconFolderMove,
  IconImage,
  IconInfo,
  IconPlay,
  IconShare,
  IconStar,
  IconTrash,
} from '../lib/icons';
import type { DirEntry, FileItem } from '../lib/types';
import { ActionMenu, type ActionMenuItem } from './ActionMenu';
import { FileTypeIcon } from './FileTypeIcon';
import { DRAG_ITEM_MIME, type DragMovePayload } from './FileTable';

function ImageThumbnail({
  file,
  loadThumbUrl,
}: {
  file: FileItem;
  loadThumbUrl: (file: FileItem) => Promise<string>;
}) {
  const [src, setSrc] = useState('');
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let active = true;
    let blobUrl = '';
    loadThumbUrl(file)
      .then((url) => {
        if (!active) {
          if (url.startsWith('blob:')) URL.revokeObjectURL(url);
          return;
        }
        if (url.startsWith('blob:')) blobUrl = url;
        setSrc(url);
      })
      .catch(() => {
        if (active) setFailed(true);
      });
    return () => {
      active = false;
      if (blobUrl) URL.revokeObjectURL(blobUrl);
    };
  }, [file.file_id, file.version]);

  if (failed || !src) {
    return (
      <div className="flex aspect-[16/10] w-full items-center justify-center rounded-[var(--radius-sm)] bg-[var(--surface-subtle)] text-[var(--accent)]">
        <IconImage size={26} />
      </div>
    );
  }

  return (
    <div className="aspect-[16/10] w-full overflow-hidden rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--surface-subtle)]">
      <img
        src={src}
        alt=""
        loading="lazy"
        onError={() => setFailed(true)}
        className="h-full w-full object-cover"
      />
    </div>
  );
}

function VideoThumbnail({
  file,
  loadVideoThumbUrl,
}: {
  file: FileItem;
  loadVideoThumbUrl: (file: FileItem) => Promise<string>;
}) {
  const [src, setSrc] = useState('');
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let active = true;
    setFailed(false);
    setSrc('');
    loadVideoThumbUrl(file)
      .then((url) => {
        if (!active) return;
        const withSeek = url.includes('#') ? url : `${url}#t=0.5`;
        setSrc(withSeek);
      })
      .catch(() => {
        if (active) setFailed(true);
      });
    return () => {
      active = false;
    };
  }, [file.file_id, file.version]);

  if (failed || !src) {
    return (
      <div className="relative flex aspect-[16/10] w-full items-center justify-center rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--surface-subtle)]">
        <FileTypeIcon fileName={file.rel_path} variant="tile" />
      </div>
    );
  }

  return (
    <div className="relative aspect-[16/10] w-full overflow-hidden rounded-[var(--radius-sm)] border border-[var(--border)] bg-black/90">
      <video
        src={src}
        muted
        playsInline
        preload="metadata"
        onError={() => setFailed(true)}
        className="h-full w-full object-cover"
      />
      <span
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 flex items-center justify-center bg-black/20"
      >
        <span className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-black/60 text-white backdrop-blur-[2px]">
          <IconPlay size={15} className="translate-x-[1px]" />
        </span>
      </span>
    </div>
  );
}

export function FileGrid({
  entries,
  canEdit,
  canShare,
  selectedIds,
  selectedFolders,
  starredIds,
  onToggleStar,
  loadThumbUrl,
  loadVideoThumbUrl,
  onToggleSelect,
  onToggleSelectFolder,
  onOpenFolder,
  onOpenFile,
  onDownload,
  onInfoFile,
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
  loadThumbUrl?: (file: FileItem) => Promise<string>;
  loadVideoThumbUrl?: (file: FileItem) => Promise<string>;
  onToggleSelect?: (fileId: string) => void;
  onToggleSelectFolder?: (folderPath: string) => void;
  onOpenFolder: (path: string) => void;
  onOpenFile: (file: FileItem) => void;
  onDownload: (file: FileItem) => void;
  onInfoFile?: (file: FileItem) => void;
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
  const showCheckboxes = Boolean(selectedIds && onToggleSelect);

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
    <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-[repeat(auto-fill,minmax(210px,1fr))] sm:gap-3">
      {entries.map((entry) => {
        if (entry.kind === 'folder') {
          const isFolderSelected = Boolean(selectedFolders?.has(entry.path));
          return (
            <div
              key={`g-dir:${entry.path}`}
              draggable={Boolean(canEdit && onDropMove)}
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
              className={`surface-card flex flex-col gap-2 p-2.5 transition-colors sm:p-3 ${
                dropTarget === entry.path
                  ? 'border-[var(--accent)] bg-[var(--accent-soft)] ring-2 ring-[var(--accent)]'
                  : isFolderSelected
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)]/50'
                    : ''
              }`}
            >
              <div className="flex min-h-[28px] items-center justify-between gap-1">
                <div className="flex items-center gap-2">
                  {showCheckboxes && onToggleSelectFolder && (
                    <input
                      type="checkbox"
                      className="h-4 w-4 rounded"
                      checked={isFolderSelected}
                      aria-label={`Pilih folder ${entry.name}`}
                      onChange={() => onToggleSelectFolder(entry.path)}
                    />
                  )}
                </div>
                <ActionMenu label={`Aksi folder ${entry.name}`} items={folderMenu(entry.path)} />
              </div>
              <button
                type="button"
                onClick={() => onOpenFolder(entry.path)}
                className="flex min-w-0 flex-1 flex-col items-start gap-2 text-left"
              >
                <div className="flex aspect-[16/10] w-full items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent-soft)]/60 text-[var(--accent)]">
                  <IconFolder size={30} />
                </div>
                <div className="min-w-0 w-full">
                  <span className="line-clamp-2 block w-full break-words text-[13px] font-semibold text-[var(--text)] sm:text-sm">
                    {entry.name}
                  </span>
                  <span className="tabular-nums text-[11px] text-[var(--text-muted)] sm:text-xs">
                    {entry.count} item · {formatBytes(entry.sizeBytes)}
                  </span>
                </div>
              </button>
            </div>
          );
        }

        const f = entry.file;
        const isSelected = Boolean(selectedIds?.has(f.file_id));
        const isStar = Boolean(starredIds?.has(f.file_id));
        const kind = previewKind(f.rel_path);
        const isImage = Boolean(loadThumbUrl) && kind === 'image';
        const isVideo = Boolean(loadVideoThumbUrl) && kind === 'video';
        return (
          <div
            key={`g-file:${f.file_id}`}
            draggable={Boolean(canEdit && onDropMove)}
            onDragStart={(ev) => {
              if (!onDropMove) return;
              const payload: DragMovePayload = { kind: 'file', id: f.file_id, path: f.rel_path, version: f.version };
              ev.dataTransfer.setData(DRAG_ITEM_MIME, JSON.stringify(payload));
              ev.dataTransfer.effectAllowed = 'move';
            }}
            className={`surface-card flex flex-col gap-2 p-2.5 transition-colors sm:p-3 ${
              isSelected
                ? 'border-[var(--accent)] bg-[var(--accent-soft)]/50'
                : isStar
                  ? 'border-[var(--warn)]/50 bg-[var(--warn-soft)]/45'
                  : ''
            }`}
          >
            <div className="flex min-h-[28px] items-center justify-between gap-1">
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
              </div>
              <ActionMenu label={`Aksi ${entry.name}`} items={fileMenu(f)} />
            </div>
            <button
              type="button"
              onClick={() => onOpenFile(f)}
              className="flex min-w-0 flex-1 flex-col items-start gap-2 text-left"
            >
              {isImage && loadThumbUrl ? (
                <ImageThumbnail file={f} loadThumbUrl={loadThumbUrl} />
              ) : isVideo && loadVideoThumbUrl ? (
                <VideoThumbnail file={f} loadVideoThumbUrl={loadVideoThumbUrl} />
              ) : (
                <div className="flex aspect-[16/10] w-full items-center justify-center rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--surface-subtle)]">
                  <FileTypeIcon fileName={entry.name} variant="tile" />
                </div>
              )}
              <div className="min-w-0 w-full">
                <span className="line-clamp-2 block w-full break-words text-[13px] font-medium text-[var(--text)] sm:text-sm">
                  {entry.name}
                </span>
                <span className="flex items-center gap-1 tabular-nums text-[11px] text-[var(--text-muted)] sm:text-xs">
                  <span>{formatBytes(f.size_bytes)}</span>
                  {starredIds?.has(f.file_id) && (
                    <IconStar size={12} filled className="shrink-0 text-[var(--warn)]" />
                  )}
                </span>
              </div>
            </button>
          </div>
        );
      })}
    </div>
  );
}
