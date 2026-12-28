import { useEffect, useRef, useState } from 'react';
import { fileExtension, formatBytes, previewKind } from '../lib/format';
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
import { useLongPressController } from '../lib/useLongPress';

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

const TEXT_PREVIEW_CACHE = new Map<string, string>();
const MAX_TEXT_PREVIEW_BYTES = 256 * 1024;
const MONO_PREVIEW_EXT = new Set([
  'js', 'ts', 'tsx', 'jsx', 'go', 'py', 'php', 'sql', 'json', 'yaml', 'yml',
  'html', 'htm', 'css', 'xml', 'sh', 'ps1', 'bat', 'env', 'ini', 'conf', 'csv',
]);

function TextThumbnail({
  file,
  loader,
}: {
  file: FileItem;
  loader: (file: FileItem) => Promise<string>;
}) {
  const cacheKey = `${file.file_id}:${file.version}`;
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [inView, setInView] = useState(() => TEXT_PREVIEW_CACHE.has(cacheKey));
  const [snippet, setSnippet] = useState<string | null>(() =>
    TEXT_PREVIEW_CACHE.has(cacheKey) ? TEXT_PREVIEW_CACHE.get(cacheKey)! : null,
  );
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    if (TEXT_PREVIEW_CACHE.has(cacheKey)) {
      setSnippet(TEXT_PREVIEW_CACHE.get(cacheKey)!);
      setFailed(false);
      setInView(true);
      return;
    }
    setSnippet(null);
    setFailed(false);
    const el = containerRef.current;
    if (!el || typeof IntersectionObserver === 'undefined') {
      setInView(true);
      return;
    }
    const io = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          setInView(true);
          io.disconnect();
        }
      },
      { rootMargin: '120px' },
    );
    io.observe(el);
    return () => io.disconnect();
  }, [cacheKey]);

  useEffect(() => {
    if (!inView || snippet !== null || failed) return;
    if (file.size_bytes > MAX_TEXT_PREVIEW_BYTES) {
      setFailed(true);
      return;
    }
    let active = true;
    loader(file)
      .then((raw) => {
        if (!active) return;
        const clean = raw.replace(/\r\n/g, '\n').trim().slice(0, 420);
        TEXT_PREVIEW_CACHE.set(cacheKey, clean);
        setSnippet(clean);
      })
      .catch(() => {
        if (active) setFailed(true);
      });
    return () => {
      active = false;
    };
  }, [inView, cacheKey, failed, snippet]);

  const ext = fileExtension(file.rel_path).toUpperCase();
  const isMono = MONO_PREVIEW_EXT.has(fileExtension(file.rel_path));

  if (failed) {
    return (
      <div className="flex aspect-[16/10] w-full items-center justify-center rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--surface-subtle)]">
        <FileTypeIcon fileName={file.rel_path} variant="tile" />
      </div>
    );
  }

  return (
    <div
      ref={containerRef}
      className="relative aspect-[16/10] w-full overflow-hidden rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--surface)] p-2 text-left"
    >
      {snippet === null ? (
        <div className="flex h-full flex-col justify-center gap-1.5" aria-hidden="true">
          <div className="h-2 w-4/5 rounded bg-[var(--surface-subtle)]" />
          <div className="h-2 w-full rounded bg-[var(--surface-subtle)]" />
          <div className="h-2 w-3/5 rounded bg-[var(--surface-subtle)]" />
        </div>
      ) : snippet.length === 0 ? (
        <div className="flex h-full items-center justify-center text-[11px] text-[var(--text-muted)]">
          File kosong
        </div>
      ) : (
        <pre
          className={`m-0 line-clamp-6 whitespace-pre-wrap break-words text-[10px] leading-[1.35] text-[var(--text-muted)] ${
            isMono ? 'font-mono' : 'font-sans'
          }`}
        >
          {snippet}
        </pre>
      )}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-x-0 bottom-0 h-6 bg-gradient-to-t from-[var(--surface)] to-transparent"
      />
      {ext && (
        <span className="pointer-events-none absolute right-1.5 bottom-1.5 rounded bg-[var(--surface-subtle)] px-1.5 py-0.5 text-[9px] font-semibold tracking-wide text-[var(--text-muted)] border border-[var(--border)]">
          {ext}
        </span>
      )}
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
  loadTextPreview,
  loadDocxPreview,
  onToggleSelect,
  onToggleSelectFolder,
  onSelectSingleFile,
  onSelectSingleFolder,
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
  loadThumbUrl?: (file: FileItem) => Promise<string>;
  loadVideoThumbUrl?: (file: FileItem) => Promise<string>;
  loadTextPreview?: (file: FileItem) => Promise<string>;
  loadDocxPreview?: (file: FileItem) => Promise<string>;
  onToggleSelect?: (fileId: string) => void;
  onToggleSelectFolder?: (folderPath: string) => void;
  onSelectSingleFile?: (fileId: string) => void;
  onSelectSingleFolder?: (folderPath: string) => void;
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
  const showCheckboxes = Boolean(selectedIds && onToggleSelect);
  const selectionMode = showCheckboxes && ((selectedIds?.size ?? 0) + (selectedFolders?.size ?? 0) > 0);
  const renderCheckbox = showCheckboxes && (isDesktop || selectionMode);
  const isDesktopPointer = () => isDesktop;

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

  const folderEntries = entries.filter((e): e is Extract<DirEntry, { kind: 'folder' }> => e.kind === 'folder');
  const fileEntries = entries.filter((e): e is Extract<DirEntry, { kind: 'file' }> => e.kind === 'file');

  return (
    <div className="flex flex-col gap-4">
      {folderEntries.length > 0 && (
        <section aria-label="Daftar folder">
          <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-[repeat(auto-fill,minmax(220px,1fr))] sm:gap-2.5">
            {folderEntries.map((entry, idx) => {
              const isFolderSelected = Boolean(selectedFolders?.has(entry.path));
              const isOddLastMobile = folderEntries.length % 2 === 1 && idx === folderEntries.length - 1;
              return (
                <div
                  key={`g-dir:${entry.path}`}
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
                  {...(showCheckboxes && onToggleSelectFolder && !selectionMode
                    ? longPress.bind(() => onToggleSelectFolder(entry.path), !isDesktopPointer(), `d:${entry.path}`)
                    : {})}
                  onClick={(ev) => {
                    if (longPress.consumeFired(`d:${entry.path}`)) return;
                    if (!showCheckboxes) {
                      onOpenFolder(entry.path);
                      return;
                    }
                    if (ev.ctrlKey || ev.metaKey) {
                      onToggleSelectFolder?.(entry.path);
                    } else if (isDesktopPointer() && onSelectSingleFolder) {
                      onSelectSingleFolder(entry.path);
                    } else if (selectionMode) {
                      onToggleSelectFolder?.(entry.path);
                    } else {
                      onOpenFolder(entry.path);
                    }
                  }}
                  onDoubleClick={() => {
                    if (isDesktopPointer()) onOpenFolder(entry.path);
                  }}
                  className={`surface-card relative flex cursor-pointer touch-manipulation select-none gap-2 sm:min-h-[52px] sm:flex-row sm:items-center sm:gap-2 sm:py-2 sm:pl-3 sm:pr-1.5 ${
                    isOddLastMobile
                      ? 'col-span-2 min-h-[52px] flex-row items-center py-2 pl-3 pr-1.5 sm:col-span-1'
                      : 'flex-col p-2.5'
                  } ${
                    dropTarget === entry.path
                      ? 'border-[var(--accent)] bg-[var(--accent-soft)] ring-2 ring-[var(--accent)]'
                      : isFolderSelected
                        ? 'border-[var(--accent)]/80 bg-[var(--accent-soft)]'
                        : ''
                  }`}
                >
                  {/* Mobile header / Desktop inline row */}
                  <div className="flex min-w-0 flex-1 items-center gap-2">
                    {renderCheckbox && isDesktop && onToggleSelectFolder && (
                      <input
                        type="checkbox"
                        className="h-4 w-4 shrink-0 rounded accent-[var(--accent)]"
                        checked={isFolderSelected}
                        aria-label={`Pilih folder ${entry.name}`}
                        onClick={(ev) => ev.stopPropagation()}
                        onChange={() => onToggleSelectFolder(entry.path)}
                      />
                    )}
                    <div className="flex min-w-0 flex-1 items-center gap-2 text-left">
                      <IconFolder
                        size={19}
                        className={`shrink-0 text-[var(--accent)] ${
                          isOddLastMobile ? '' : 'hidden sm:block'
                        }`}
                        fill="currentColor"
                        fillOpacity={0.22}
                      />
                      <span className="truncate text-[13px] font-semibold text-[var(--text)] sm:text-sm">
                        {entry.name}
                      </span>
                    </div>
                    <div
                      className={`-mr-0.5 shrink-0 transition-opacity duration-150 ${
                        selectionMode ? 'pointer-events-none opacity-0' : 'opacity-100'
                      }`}
                    >
                      <ActionMenu compact label={`Aksi folder ${entry.name}`} items={folderMenu(entry.path)} />
                    </div>
                  </div>

                  {/* Mobile absolute checkbox so toggling selectionMode never shifts folder height or title */}
                  {renderCheckbox && !isDesktop && onToggleSelectFolder && (
                    <span
                      className={`absolute z-10 inline-flex rounded-[6px] bg-[var(--surface)]/90 p-0.5 shadow-sm ring-1 ring-black/10 backdrop-blur-[2px] ${
                        isOddLastMobile ? 'right-2 top-1/2 -translate-y-1/2' : 'right-2 top-2'
                      }`}
                      onClick={(ev) => ev.stopPropagation()}
                    >
                      <input
                        type="checkbox"
                        className="h-5 w-5 rounded accent-[var(--accent)]"
                        checked={isFolderSelected}
                        aria-label={`Pilih folder ${entry.name}`}
                        onChange={() => onToggleSelectFolder(entry.path)}
                      />
                    </span>
                  )}

                  {/* Mobile large centered folder icon (hidden when odd last folder spans full width) */}
                  {!isOddLastMobile && (
                    <div
                      aria-hidden="true"
                      className="flex aspect-[16/10] w-full items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent-soft)]/45 text-[var(--accent)] sm:hidden"
                    >
                      <IconFolder size={68} fill="currentColor" fillOpacity={0.34} />
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        </section>
      )}

      {fileEntries.length > 0 && (
        <section aria-label="Daftar file">
          <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-[repeat(auto-fill,minmax(210px,1fr))] sm:gap-3">
            {fileEntries.map((entry) => {
              const f = entry.file;
              const isSelected = Boolean(selectedIds?.has(f.file_id));
              const isStar = Boolean(starredIds?.has(f.file_id));
              const kind = previewKind(f.rel_path);
              const isImage = Boolean(loadThumbUrl) && kind === 'image';
              const isVideo = Boolean(loadVideoThumbUrl) && kind === 'video';
              const isTextPreview = Boolean(loadTextPreview) && kind === 'text';
              const isDocxPreview = Boolean(loadDocxPreview) && kind === 'docx';
              return (
                <div
                  key={`g-file:${f.file_id}`}
                  draggable={isDesktop && Boolean(canEdit && onDropMove)}
                  onDragStart={(ev) => {
                    if (!onDropMove) return;
                    const payload: DragMovePayload = { kind: 'file', id: f.file_id, path: f.rel_path, version: f.version };
                    ev.dataTransfer.setData(DRAG_ITEM_MIME, JSON.stringify(payload));
                    ev.dataTransfer.effectAllowed = 'move';
                  }}
                  {...(showCheckboxes && !selectionMode
                    ? longPress.bind(() => onToggleSelect?.(f.file_id), !isDesktopPointer(), `f:${f.file_id}`)
                    : {})}
                  onClick={(ev) => {
                    if (longPress.consumeFired(`f:${f.file_id}`)) return;
                    if (!showCheckboxes) {
                      onOpenFile(f);
                      return;
                    }
                    if (ev.ctrlKey || ev.metaKey) {
                      onToggleSelect?.(f.file_id);
                    } else if (isDesktopPointer() && onSelectSingleFile) {
                      onSelectSingleFile(f.file_id);
                    } else if (selectionMode) {
                      onToggleSelect?.(f.file_id);
                    } else {
                      onOpenFile(f);
                    }
                  }}
                  onDoubleClick={() => {
                    if (isDesktopPointer()) onOpenFile(f);
                  }}
                  className={`surface-card relative flex cursor-pointer touch-manipulation select-none flex-col gap-2 p-2.5 sm:p-3 ${
                    isSelected
                      ? 'border-[var(--accent)]/80 bg-[var(--accent-soft)]'
                      : isStar
                        ? 'border-[var(--warn)]/50 bg-[var(--warn-soft)]/45'
                        : ''
                  }`}
                >
                  <div className="flex min-w-0 flex-1 flex-col items-start gap-2 text-left">
                    <div className="relative w-full">
                      {isImage && loadThumbUrl ? (
                        <ImageThumbnail file={f} loadThumbUrl={loadThumbUrl} />
                      ) : isVideo && loadVideoThumbUrl ? (
                        <VideoThumbnail file={f} loadVideoThumbUrl={loadVideoThumbUrl} />
                      ) : isTextPreview && loadTextPreview ? (
                        <TextThumbnail file={f} loader={loadTextPreview} />
                      ) : isDocxPreview && loadDocxPreview ? (
                        <TextThumbnail file={f} loader={loadDocxPreview} />
                      ) : (
                        <div className="flex aspect-[16/10] w-full items-center justify-center rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--surface-subtle)]">
                          <FileTypeIcon fileName={entry.name} variant="tile" />
                        </div>
                      )}
                      {renderCheckbox && (
                        <span
                          className={`absolute top-1.5 z-10 inline-flex rounded-[6px] bg-[var(--surface)]/90 p-0.5 shadow-sm ring-1 ring-black/10 backdrop-blur-[2px] ${
                            isDesktop ? 'left-1.5' : 'right-1.5'
                          }`}
                          onClick={(ev) => ev.stopPropagation()}
                        >
                          <input
                            type="checkbox"
                            className={`rounded accent-[var(--accent)] ${
                              isDesktop ? 'h-4 w-4' : 'h-5 w-5'
                            }`}
                            checked={isSelected}
                            aria-label={`Pilih ${entry.name}`}
                            onChange={() => onToggleSelect?.(f.file_id)}
                          />
                        </span>
                      )}
                    </div>
                    <div className="flex min-h-[38px] w-full items-start justify-between gap-1">
                      <div className="min-w-0 flex-1">
                        <span className="line-clamp-2 block w-full break-words text-[13px] font-medium leading-snug text-[var(--text)] sm:text-sm">
                          {entry.name}
                        </span>
                        <span className="mt-0.5 flex items-center gap-1 tabular-nums text-[11px] text-[var(--text-muted)] sm:text-xs">
                          <span>{formatBytes(f.size_bytes)}</span>
                          {starredIds?.has(f.file_id) && (
                            <IconStar size={12} filled className="shrink-0 text-[var(--warn)]" />
                          )}
                        </span>
                      </div>
                      <div
                        className={`-mr-1 shrink-0 transition-opacity duration-150 ${
                          selectionMode ? 'pointer-events-none opacity-0' : 'opacity-100'
                        }`}
                      >
                        <ActionMenu compact label={`Aksi ${entry.name}`} items={fileMenu(f)} />
                      </div>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        </section>
      )}
    </div>
  );
}
