import { useEffect, useMemo, useRef, useState } from 'react';
import {
  adminDownloadUrl,
  adminThumbUrl,
  copyFile,
  copyFolder,
  createFile,
  createShare,
  deleteFile,
  deleteFolder,
  downloadSelectedZip,
  extractZipFile,
  fetchAuthenticatedBlobUrl,
  fetchAuthenticatedText,
  fetchDocxPreview,
  fetchMediaStreamUrl,
  fetchStarred,
  moveFolder,
  renameFile,
  renameFolder,
  saveFileContent,
  starFile,
  unstarFile,
} from '../lib/api';
import {
  baseName,
  joinRelPath,
  previewKind,
  SORT_OPTIONS,
  sortEntriesByKey,
  type SortKey,
  type TypeFilter,
} from '../lib/format';
import {
  IconChevronRight,
  IconGrid,
  IconList,
  IconRefresh,
  IconUpload,
} from '../lib/icons';
import type { DirEntry, FileItem, ViewMode } from '../lib/types';
import { BulkActionBar } from '../components/BulkActionBar';
import { ClipboardBar, type ClipboardItem } from '../components/ClipboardBar';
import { CommandPalette } from '../components/CommandPalette';
import { CreateActionMenu } from '../components/CreateActionMenu';
import { CustomSelect } from '../components/CustomSelect';
import { FileGrid } from '../components/FileGrid';
import { FileInfoModal } from '../components/FileInfoModal';
import { StorageInsightsModal } from '../components/StorageInsightsModal';
import { DRAG_ITEM_MIME, FileTable, type DragMovePayload } from '../components/FileTable';
import { ConfirmModal, CreateShareModal, MoveModal, PromptModal } from '../components/Modals';
import { EmptyState, ErrorState, LoadingState } from '../components/StateViews';
import { ViewerModal } from '../components/ViewerModal';

function matchesFilter(f: FileItem, filter: TypeFilter, starredIds: Set<string>): boolean {
  if (filter === 'all' || filter === 'recent') return true;
  if (filter === 'starred') return starredIds.has(f.file_id);
  const k = previewKind(f.rel_path);
  if (filter === 'image') return k === 'image';
  if (filter === 'video') return k === 'video';
  if (filter === 'audio') return k === 'audio';
  return k === 'pdf' || k === 'docx' || k === 'text';
}

function buildEntries(
  files: FileItem[],
  cwd: string,
  query: string,
  sortBy: SortKey,
  typeFilter: TypeFilter,
  starredIds: Set<string>,
): DirEntry[] {
  const cleanFiles = files.filter(
    (f) => baseName(f.rel_path) !== '.keep' && matchesFilter(f, typeFilter, starredIds),
  );
  const q = query.trim().toLowerCase();
  if (typeFilter === 'recent') {
    const recent = [...cleanFiles]
      .filter((f) => !q || f.rel_path.toLowerCase().includes(q))
      .sort((a, b) => (b.updated_at || '').localeCompare(a.updated_at || ''))
      .slice(0, 20)
      .map((f) => ({ kind: 'file' as const, name: f.rel_path, path: f.rel_path, file: f }));
    return recent;
  }
  if (q || typeFilter !== 'all') {
    const matchedFiles: DirEntry[] = cleanFiles
      .filter((f) => !q || f.rel_path.toLowerCase().includes(q))
      .map((f) => ({ kind: 'file' as const, name: f.rel_path, path: f.rel_path, file: f }));

    if (q && typeFilter === 'all') {
      const folderMeta = new Map<string, { count: number; size: number }>();
      for (const f of files) {
        const isKeep = baseName(f.rel_path) === '.keep';
        const parts = f.rel_path.replace(/\\/g, '/').split('/');
        let cur = '';
        for (let i = 0; i < parts.length - 1; i++) {
          cur = cur ? `${cur}/${parts[i]}` : parts[i];
          if (!cur) continue;
          const prev = folderMeta.get(cur) || { count: 0, size: 0 };
          if (!isKeep) {
            prev.count += 1;
            prev.size += f.size_bytes;
          }
          folderMeta.set(cur, prev);
        }
      }
      const matchedFolders: DirEntry[] = Array.from(folderMeta.entries())
        .filter(([fp]) => fp.toLowerCase().includes(q))
        .map(([fp, meta]) => ({
          kind: 'folder' as const,
          name: fp,
          path: fp,
          count: meta.count,
          sizeBytes: meta.size,
        }));
      return sortEntriesByKey([...matchedFolders, ...matchedFiles], sortBy);
    }
    return sortEntriesByKey(matchedFiles, sortBy);
  }

  const prefix = cwd ? `${cwd}/` : '';
  const folderCounts = new Map<string, number>();
  const folderSizes = new Map<string, number>();
  const items: DirEntry[] = [];

  for (const f of files) {
    if (prefix && !f.rel_path.startsWith(prefix)) continue;
    const rest = prefix ? f.rel_path.slice(prefix.length) : f.rel_path;
    const slash = rest.indexOf('/');
    const isKeep = baseName(f.rel_path) === '.keep';
    if (slash >= 0) {
      const dir = rest.slice(0, slash);
      if (!folderCounts.has(dir)) {
        folderCounts.set(dir, 0);
        folderSizes.set(dir, 0);
      }
      if (!isKeep) {
        folderCounts.set(dir, (folderCounts.get(dir) || 0) + 1);
        folderSizes.set(dir, (folderSizes.get(dir) || 0) + f.size_bytes);
      }
    } else if (rest && !isKeep) {
      items.push({ kind: 'file', name: rest, path: f.rel_path, file: f });
    }
  }

  const folders: DirEntry[] = Array.from(folderCounts.entries()).map(([name, count]) => ({
    kind: 'folder' as const,
    name,
    path: joinRelPath(cwd, name),
    count,
    sizeBytes: folderSizes.get(name) || 0,
  }));

  return sortEntriesByKey([...folders, ...items], sortBy);
}

export function DrivePage({
  files,
  loading,
  error,
  viewMode,
  onChangeViewMode,
  onRefresh,
  onCreatedShare,
  onUploadFiles,
}: {
  files: FileItem[];
  loading: boolean;
  error: string;
  viewMode: ViewMode;
  onChangeViewMode: (mode: ViewMode) => void;
  onRefresh: () => Promise<void>;
  onCreatedShare: () => Promise<void>;
  onUploadFiles: (fileList: FileList | File[], baseFolder: string) => void;
}) {
  const [cwd, setCwd] = useState(() => {
    try {
      return sessionStorage.getItem('cd_drive_cwd') || '';
    } catch {
      return '';
    }
  });
  const [query, setQuery] = useState('');
  const [dragActive, setDragActive] = useState(false);
  const dragDepthRef = useRef(0);
  const [viewing, setViewing] = useState<FileItem | null>(null);
  const [infoFile, setInfoFile] = useState<FileItem | null>(null);
  const [insightsOpen, setInsightsOpen] = useState(false);
  const [newFolderOpen, setNewFolderOpen] = useState(false);
  const [newFileOpen, setNewFileOpen] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [searchFocusTick, setSearchFocusTick] = useState(0);
  const [renaming, setRenaming] = useState<FileItem | null>(null);
  const [renamingFolder, setRenamingFolder] = useState<string | null>(null);
  const [deleting, setDeleting] = useState<FileItem | null>(null);
  const [deletingFolder, setDeletingFolder] = useState<string | null>(null);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(() => new Set());
  const [selectedFolders, setSelectedFolders] = useState<Set<string>>(() => new Set());
  const [movingFiles, setMovingFiles] = useState<FileItem[] | null>(null);
  const [movingFolders, setMovingFolders] = useState<string[]>([]);
  const [bulkDeleting, setBulkDeleting] = useState(false);
  const [bulkBusy, setBulkBusy] = useState(false);
  const [clipboard, setClipboard] = useState<ClipboardItem | null>(null);
  const [pasteBusy, setPasteBusy] = useState(false);
  const [pasteError, setPasteError] = useState('');
  const [extractNotice, setExtractNotice] = useState('');
  const [sortBy, setSortBy] = useState<SortKey>('type-asc');
  const [typeFilter, setTypeFilter] = useState<TypeFilter>('all');
  const [starredIds, setStarredIds] = useState<Set<string>>(() => new Set());
  const [sharing, setSharing] = useState<{ label: string; isFolder: boolean; fileId?: string; folderPath?: string } | null>(null);
  const [shareUrlResult, setShareUrlResult] = useState('');
  const [modalBusy, setModalBusy] = useState(false);
  const [modalError, setModalError] = useState('');
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const folderInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    fetchStarred()
      .then((ids) => setStarredIds(new Set(ids)))
      .catch(() => {});
  }, []);

  const toggleStar = async (f: FileItem) => {
    const isStarred = starredIds.has(f.file_id);
    if (isStarred) {
      await unstarFile(f.file_id);
      setStarredIds((prev) => {
        const next = new Set(prev);
        next.delete(f.file_id);
        return next;
      });
    } else {
      await starFile(f.file_id);
      setStarredIds((prev) => {
        const next = new Set(prev);
        next.add(f.file_id);
        return next;
      });
    }
  };

  const entries = useMemo(
    () => buildEntries(files, cwd, query, sortBy, typeFilter, starredIds),
    [files, cwd, query, sortBy, typeFilter, starredIds],
  );
  const crumbs = cwd ? cwd.split('/') : [];
  const allFolders = useMemo(() => {
    const set = new Set<string>();
    for (const f of files) {
      const parts = f.rel_path.replace(/\\/g, '/').split('/');
      let cur = '';
      for (let i = 0; i < parts.length - 1; i++) {
        cur = cur ? `${cur}/${parts[i]}` : parts[i];
        if (cur) set.add(cur);
      }
    }
    return Array.from(set).sort((a, b) => a.localeCompare(b));
  }, [files]);

  const selectedFiles = useMemo(
    () => files.filter((f) => selectedIds.has(f.file_id)),
    [files, selectedIds],
  );
  const selectedFolderList = useMemo(() => Array.from(selectedFolders), [selectedFolders]);
  const totalSelectedCount = selectedFiles.length + selectedFolderList.length;
  const [isScrolled, setIsScrolled] = useState(false);

  useEffect(() => {
    const onScroll = () => setIsScrolled(window.scrollY > 8);
    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  const toggleSelect = (fileId: string) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(fileId)) next.delete(fileId);
      else next.add(fileId);
      return next;
    });
  };

  const selectSingleFile = (fileId: string) => {
    setSelectedIds(new Set([fileId]));
    setSelectedFolders(new Set());
  };

  const selectSingleFolder = (folderPath: string) => {
    setSelectedFolders(new Set([folderPath]));
    setSelectedIds(new Set());
  };

  const toggleSelectFolder = (folderPath: string) => {
    setSelectedFolders((prev) => {
      const next = new Set(prev);
      if (next.has(folderPath)) next.delete(folderPath);
      else next.add(folderPath);
      return next;
    });
  };

  const toggleSelectAll = (ids: string[], folderPaths: string[], checked: boolean) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (checked) ids.forEach((id) => next.add(id));
      else ids.forEach((id) => next.delete(id));
      return next;
    });
    setSelectedFolders((prev) => {
      const next = new Set(prev);
      if (checked) folderPaths.forEach((p) => next.add(p));
      else folderPaths.forEach((p) => next.delete(p));
      return next;
    });
  };

  const clearSelection = () => {
    setSelectedIds(new Set());
    setSelectedFolders(new Set());
  };

  const changeCwd = (next: string, push = true) => {
    setCwd(next);
    setQuery('');
    clearSelection();
    try {
      sessionStorage.setItem('cd_drive_cwd', next);
      if (push) window.history.pushState({ cd_section: 'drive', cd_cwd: next }, '');
    } catch {
      // Ignore history/storage errors.
    }
  };

  useEffect(() => {
    const onPop = (ev: PopStateEvent) => {
      const st = ev.state as { cd_section?: string; cd_cwd?: string } | null;
      const next =
        st && typeof st.cd_cwd === 'string'
          ? st.cd_cwd
          : !st || !st.cd_section || st.cd_section === 'drive'
            ? ''
            : null;
      if (next !== null) {
        setCwd(next);
        setQuery('');
        clearSelection();
        try {
          sessionStorage.setItem('cd_drive_cwd', next);
        } catch {
          // Ignore storage errors.
        }
      }
    };
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, []);

  const handlePaste = async () => {
    if (!clipboard || pasteBusy) return;
    setPasteBusy(true);
    setPasteError('');
    try {
      for (const f of clipboard.files) {
        if (clipboard.mode === 'cut') {
          const target = joinRelPath(cwd, baseName(f.rel_path));
          if (target !== f.rel_path) {
            await renameFile(f.file_id, target, f.version);
          }
        } else {
          await copyFile(f.file_id, cwd);
        }
      }
      for (const fp of clipboard.folders) {
        if (clipboard.mode === 'cut') {
          await moveFolder(fp, cwd);
        } else {
          await copyFolder(fp, cwd);
        }
      }
      if (clipboard.mode === 'cut') setClipboard(null);
      clearSelection();
      await onRefresh();
    } catch (err) {
      setPasteError(err instanceof Error ? err.message : 'Gagal menempel item.');
    } finally {
      setPasteBusy(false);
    }
  };

  const galleryMedia = useMemo(
    () =>
      entries
        .filter((e): e is Extract<DirEntry, { kind: 'file' }> => {
          if (e.kind !== 'file') return false;
          const k = previewKind(e.file.rel_path);
          return k === 'image' || k === 'video';
        })
        .map((e) => e.file),
    [entries],
  );
  const viewingMediaIdx = viewing ? galleryMedia.findIndex((f) => f.file_id === viewing.file_id) : -1;

  const handleDropMove = async (payload: DragMovePayload, destFolder: string) => {
    setPasteError('');
    try {
      if (payload.kind === 'file' && payload.id && payload.version !== undefined) {
        const nextPath = joinRelPath(destFolder, baseName(payload.path));
        if (nextPath === payload.path) return;
        await renameFile(payload.id, nextPath, payload.version);
      } else if (payload.kind === 'folder') {
        if (destFolder === payload.path || destFolder.startsWith(`${payload.path}/`)) {
          setPasteError('Tidak dapat memindahkan folder ke dalam dirinya sendiri.');
          return;
        }
        await moveFolder(payload.path, destFolder);
      }
      await onRefresh();
    } catch (err) {
      setPasteError(err instanceof Error ? err.message : 'Gagal memindahkan item.');
    }
  };

  useEffect(() => {
    const onKey = (ev: KeyboardEvent) => {
      if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === 'k') {
        ev.preventDefault();
        setPaletteOpen(true);
        setSearchFocusTick((t) => t + 1);
        return;
      }
      const tag = (ev.target as HTMLElement | null)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      if (ev.key === 'Escape' && totalSelectedCount > 0) {
        if (ev.defaultPrevented) return;
        if (
          viewing ||
          infoFile ||
          insightsOpen ||
          newFolderOpen ||
          newFileOpen ||
          paletteOpen ||
          renaming ||
          renamingFolder ||
          deleting ||
          deletingFolder ||
          movingFiles ||
          movingFolders.length > 0 ||
          bulkDeleting ||
          sharing
        ) {
          return;
        }
        ev.preventDefault();
        clearSelection();
        return;
      }
      if (!(ev.ctrlKey || ev.metaKey)) return;
      const key = ev.key.toLowerCase();
      if ((key === 'x' || key === 'c') && totalSelectedCount > 0) {
        ev.preventDefault();
        setPasteError('');
        setClipboard({
          mode: key === 'x' ? 'cut' : 'copy',
          files: selectedFiles.map((f) => ({ file_id: f.file_id, rel_path: f.rel_path, version: f.version })),
          folders: selectedFolderList,
        });
      } else if (key === 'v' && clipboard) {
        ev.preventDefault();
        void handlePaste();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });

  useEffect(() => {
    const onPaste = (ev: ClipboardEvent) => {
      const tag = (ev.target as HTMLElement | null)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      if (viewing || newFolderOpen || newFileOpen || renaming || renamingFolder || paletteOpen) return;
      const dt = ev.clipboardData;
      if (!dt || !dt.items) return;
      const pastedImages: File[] = [];
      const ts = new Date().toISOString().replace(/[-:T]/g, '').slice(0, 15);
      let idx = 0;
      for (const item of Array.from(dt.items)) {
        if (item.kind === 'file' && item.type.startsWith('image/')) {
          const blob = item.getAsFile();
          if (blob) {
            idx++;
            const ext = item.type.split('/')[1]?.split('+')[0] || 'png';
            const suffix = idx > 1 ? `-${idx}` : '';
            pastedImages.push(new File([blob], `screenshot-${ts}${suffix}.${ext}`, { type: blob.type }));
          }
        }
      }
      if (pastedImages.length > 0) {
        ev.preventDefault();
        handleUploadFiles(pastedImages);
      }
    };
    window.addEventListener('paste', onPaste);
    return () => window.removeEventListener('paste', onPaste);
  });

  const handleUploadFiles = (fileList: FileList | File[]) => {
    onUploadFiles(fileList, cwd);
  };

  useEffect(() => {
    const isExternalFileDrag = (ev: DragEvent) => {
      const types = Array.from(ev.dataTransfer?.types || []);
      return types.includes('Files') && !types.includes(DRAG_ITEM_MIME);
    };

    const onDragEnter = (ev: DragEvent) => {
      if (!isExternalFileDrag(ev)) return;
      ev.preventDefault();
      dragDepthRef.current += 1;
      setDragActive(true);
    };

    const onDragOver = (ev: DragEvent) => {
      if (!isExternalFileDrag(ev)) return;
      ev.preventDefault();
      if (ev.dataTransfer) ev.dataTransfer.dropEffect = 'copy';
    };

    const onDragLeave = (ev: DragEvent) => {
      if (!isExternalFileDrag(ev)) return;
      dragDepthRef.current = Math.max(0, dragDepthRef.current - 1);
      if (dragDepthRef.current === 0) setDragActive(false);
    };

    const onDrop = (ev: DragEvent) => {
      if (!isExternalFileDrag(ev)) return;
      ev.preventDefault();
      dragDepthRef.current = 0;
      setDragActive(false);
      if (ev.dataTransfer?.files?.length) {
        onUploadFiles(ev.dataTransfer.files, cwd);
      }
    };

    window.addEventListener('dragenter', onDragEnter);
    window.addEventListener('dragover', onDragOver);
    window.addEventListener('dragleave', onDragLeave);
    window.addEventListener('drop', onDrop);
    return () => {
      window.removeEventListener('dragenter', onDragEnter);
      window.removeEventListener('dragover', onDragOver);
      window.removeEventListener('dragleave', onDragLeave);
      window.removeEventListener('drop', onDrop);
    };
  }, [cwd, onUploadFiles]);

  const handleExtractZipShortcut = async (f: FileItem) => {
    setPasteError('');
    setExtractNotice('');
    try {
      const res = await extractZipFile(f.file_id);
      setExtractNotice(`Berhasil mengekstrak ${res.extracted} file dari ${baseName(f.rel_path)}.`);
      setTimeout(() => setExtractNotice(''), 4000);
      await onRefresh();
    } catch (err) {
      setPasteError(err instanceof Error ? err.message : 'Gagal mengekstrak arsip ZIP.');
    }
  };

  const handleDownload = async (file: FileItem) => {
    const url = await fetchAuthenticatedBlobUrl(adminDownloadUrl(file.file_id, false));
    const a = document.createElement('a');
    a.href = url;
    a.download = baseName(file.rel_path);
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  };

  return (
    <div>
      <div
        className={`sticky top-14 z-20 -mx-3 -mt-4 mb-3 flex flex-col gap-0 border-b bg-[var(--bg)]/95 px-3 pt-3 pb-2.5 backdrop-blur-md transition-[border-color,box-shadow] duration-150 sm:-mx-5 sm:-mt-5 sm:gap-2.5 sm:px-5 sm:pt-4 lg:top-0 lg:-mx-7 lg:-mt-6 lg:px-7 lg:pt-5 ${
          isScrolled ? 'border-[var(--border)] shadow-sm' : 'border-transparent'
        }`}
      >
        <div className="flex flex-col gap-0 sm:flex-row sm:items-center sm:justify-between sm:gap-3">
          <div className={cwd ? 'mb-1.5 block sm:mb-0' : 'hidden sm:block'}>
            <h1 className="m-0 hidden text-xl font-semibold tracking-tight sm:block">File saya</h1>
            <nav className="mt-0 flex flex-wrap items-center gap-1 text-sm text-[var(--text-muted)] sm:mt-0.5" aria-label="Breadcrumb folder">
            {cwd && (
              <button
                type="button"
                className="btn btn-ghost mr-1 min-h-[36px] gap-1 px-2 text-xs font-medium text-[var(--text)]"
                onClick={() => {
                  const parent = crumbs.length > 1 ? crumbs.slice(0, -1).join('/') : '';
                  changeCwd(parent);
                }}
                aria-label="Kembali ke folder sebelumnya"
              >
                <IconChevronRight size={14} className="rotate-180" />
                <span>Kembali</span>
              </button>
            )}
            <button
              type="button"
              className="rounded px-1.5 py-0.5 hover:bg-[var(--surface-subtle)] hover:text-[var(--text)]"
              onDragOver={(ev) => {
                if (ev.dataTransfer.types.includes(DRAG_ITEM_MIME)) {
                  ev.preventDefault();
                  ev.stopPropagation();
                }
              }}
              onDrop={(ev) => {
                const raw = ev.dataTransfer.getData(DRAG_ITEM_MIME);
                if (!raw) return;
                ev.preventDefault();
                ev.stopPropagation();
                try {
                  void handleDropMove(JSON.parse(raw) as DragMovePayload, '');
                } catch {
                  // Ignore malformed drag payload.
                }
              }}
              onClick={() => changeCwd('')}
            >
              Root
            </button>
            {crumbs.map((seg, i) => {
              const target = crumbs.slice(0, i + 1).join('/');
              return (
                <span key={target} className="inline-flex items-center gap-1">
                  <IconChevronRight size={14} />
                  <button
                    type="button"
                    className="rounded px-1.5 py-0.5 hover:bg-[var(--surface-subtle)] hover:text-[var(--text)]"
                    onDragOver={(ev) => {
                      if (ev.dataTransfer.types.includes(DRAG_ITEM_MIME)) {
                        ev.preventDefault();
                        ev.stopPropagation();
                      }
                    }}
                    onDrop={(ev) => {
                      const raw = ev.dataTransfer.getData(DRAG_ITEM_MIME);
                      if (!raw) return;
                      ev.preventDefault();
                      ev.stopPropagation();
                      try {
                        void handleDropMove(JSON.parse(raw) as DragMovePayload, target);
                      } catch {
                        // Ignore malformed drag payload.
                      }
                    }}
                    onClick={() => changeCwd(target)}
                  >
                    {seg}
                  </button>
                </span>
              );
            })}
          </nav>
        </div>

        <div className="flex items-center">
          <input
            ref={fileInputRef}
            type="file"
            multiple
            hidden
            onChange={(ev) => {
              if (ev.target.files?.length) handleUploadFiles(ev.target.files);
              ev.currentTarget.value = '';
            }}
          />
          <input
            ref={folderInputRef}
            type="file"
            multiple
            hidden
            {...({ webkitdirectory: '' } as React.InputHTMLAttributes<HTMLInputElement>)}
            onChange={(ev) => {
              if (ev.target.files?.length) handleUploadFiles(ev.target.files);
              ev.currentTarget.value = '';
            }}
          />
          <CreateActionMenu
            hasBottomNav
            onUploadFile={() => fileInputRef.current?.click()}
            onUploadFolder={() => folderInputRef.current?.click()}
            onNewFolder={() => {
              setModalError('');
              setNewFolderOpen(true);
            }}
            onNewFile={() => {
              setModalError('');
              setNewFileOpen(true);
            }}
            selection={
              totalSelectedCount > 0
                ? {
                    count: totalSelectedCount,
                    fileCount: selectedFiles.length,
                    busy: bulkBusy,
                    onClear: clearSelection,
                    onCut: () => {
                      setPasteError('');
                      setClipboard({
                        mode: 'cut',
                        files: selectedFiles.map((f) => ({ file_id: f.file_id, rel_path: f.rel_path, version: f.version })),
                        folders: selectedFolderList,
                      });
                      clearSelection();
                    },
                    onCopy: () => {
                      setPasteError('');
                      setClipboard({
                        mode: 'copy',
                        files: selectedFiles.map((f) => ({ file_id: f.file_id, rel_path: f.rel_path, version: f.version })),
                        folders: selectedFolderList,
                      });
                      clearSelection();
                    },
                    onDownload: async () => {
                      if (selectedFiles.length === 0) return;
                      if (selectedFiles.length === 1) {
                        await handleDownload(selectedFiles[0]);
                        return;
                      }
                      setBulkBusy(true);
                      try {
                        await downloadSelectedZip(selectedFiles.map((f) => f.file_id));
                      } finally {
                        setBulkBusy(false);
                      }
                    },
                    onDelete: () => setBulkDeleting(true),
                  }
                : undefined
            }
            clipboard={
              clipboard && clipboard.files.length + clipboard.folders.length > 0
                ? {
                    mode: clipboard.mode,
                    total: clipboard.files.length + clipboard.folders.length,
                    busy: pasteBusy,
                    onPaste: () => void handlePaste(),
                    onCancel: () => {
                      setClipboard(null);
                      setPasteError('');
                    },
                  }
                : undefined
            }
          />
        </div>
      </div>

      <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
        <CommandPalette
          query={query}
          onQueryChange={setQuery}
          open={paletteOpen}
          onOpenChange={setPaletteOpen}
          focusTick={searchFocusTick}
          files={files}
          folders={allFolders}
          onSelectFolder={(fp) => {
            changeCwd(fp);
            setQuery('');
          }}
          onSelectFile={(f) => setViewing(f)}
        />
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <div className="grid grid-cols-2 gap-2 sm:flex sm:items-center">
            <CustomSelect<TypeFilter>
              compact
              value={typeFilter}
              onChange={setTypeFilter}
              ariaLabel="Filter tipe file"
              options={[
                { value: 'all', label: 'Semua' },
                { value: 'starred', label: 'Favorit' },
                { value: 'image', label: 'Gambar' },
                { value: 'video', label: 'Video' },
                { value: 'doc', label: 'Dokumen' },
              ]}
            />
            <CustomSelect<SortKey>
              compact
              value={sortBy}
              onChange={setSortBy}
              ariaLabel="Urutkan daftar"
              options={SORT_OPTIONS}
            />
          </div>
          <div className="flex items-center justify-between gap-2 sm:justify-start">
            <span className="tabular-nums text-xs text-[var(--text-muted)] sm:hidden">
              {entries.length} item
            </span>
            <div className="flex shrink-0 items-center gap-2">
              <div
                role="group"
                aria-label="Mode tampilan"
                className="inline-flex shrink-0 overflow-hidden rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--surface)]"
              >
                <button
                  type="button"
                  className={`inline-flex min-h-[38px] min-w-[42px] items-center justify-center px-3 transition-colors ${
                    viewMode === 'list'
                      ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                      : 'text-[var(--text-muted)] hover:bg-[var(--surface-subtle)] hover:text-[var(--text)]'
                  }`}
                  onClick={() => onChangeViewMode('list')}
                  aria-pressed={viewMode === 'list'}
                  aria-label="Tampilan daftar"
                  title="Tampilan daftar"
                >
                  <IconList size={17} />
                </button>
                <button
                  type="button"
                  className={`inline-flex min-h-[38px] min-w-[42px] items-center justify-center border-l border-[var(--border)] px-3 transition-colors ${
                    viewMode === 'grid'
                      ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                      : 'text-[var(--text-muted)] hover:bg-[var(--surface-subtle)] hover:text-[var(--text)]'
                  }`}
                  onClick={() => onChangeViewMode('grid')}
                  aria-pressed={viewMode === 'grid'}
                  aria-label="Tampilan grid"
                  title="Tampilan grid"
                >
                  <IconGrid size={17} />
                </button>
              </div>
              <button
                type="button"
                className="btn min-h-[38px] px-3"
                onClick={() => void onRefresh()}
                aria-label="Muat ulang daftar file"
                title="Muat ulang"
              >
                <IconRefresh size={17} />
              </button>
              <button
                type="button"
                className="btn min-h-[38px] px-2.5 text-xs"
                onClick={() => setInsightsOpen(true)}
                aria-label="Analisis penyimpanan"
                title="Analisis penyimpanan & duplikat"
              >
                Analisis
              </button>
            </div>
          </div>
        </div>
      </div>
      </div>

      {dragActive && (
        <div
          aria-hidden="true"
          className="pointer-events-none fixed inset-0 z-[55] flex items-center justify-center bg-[var(--accent-soft)]/75 p-4 backdrop-blur-[2px]"
        >
          <div className="flex h-full w-full flex-col items-center justify-center gap-3 rounded-[var(--radius-lg)] border-4 border-dashed border-[var(--accent)] px-6 text-center">
            <span className="inline-flex h-14 w-14 items-center justify-center rounded-2xl bg-[var(--accent)] text-[var(--accent-text)] shadow-[var(--shadow-overlay)]">
              <IconUpload size={28} />
            </span>
            <div>
              <p className="m-0 text-lg font-semibold text-[var(--text)]">
                Lepas file di mana saja
              </p>
              <p className="mt-1 mb-0 text-sm text-[var(--text-muted)]">
                Akan diunggah ke folder: <strong className="text-[var(--text)]">{cwd || 'Root'}</strong>
              </p>
            </div>
          </div>
        </div>
      )}

      {extractNotice && (
        <p className="mb-3 mt-0 rounded-[var(--radius-sm)] border border-[var(--ok)]/40 bg-[var(--ok-soft)] px-3 py-2 text-xs font-medium text-[var(--ok)]" role="status">
          {extractNotice}
        </p>
      )}
      {pasteError && (
        <p className="mb-3 mt-0 text-xs font-medium text-[var(--danger)]" role="alert">
          {pasteError}
        </p>
      )}

      <div className="pointer-events-none fixed bottom-6 left-1/2 z-40 hidden w-full max-w-[92vw] -translate-x-1/2 flex-col items-center gap-2 sm:flex">
        <ClipboardBar
          clipboard={clipboard}
          currentFolder={cwd}
          busy={pasteBusy}
          onPaste={() => void handlePaste()}
          onCancel={() => {
            setClipboard(null);
            setPasteError('');
          }}
        />
        <BulkActionBar
          count={totalSelectedCount}
          fileCount={selectedFiles.length}
          canEdit
          busy={bulkBusy}
          onClear={clearSelection}
          onCut={() => {
            setPasteError('');
            setClipboard({
              mode: 'cut',
              files: selectedFiles.map((f) => ({ file_id: f.file_id, rel_path: f.rel_path, version: f.version })),
              folders: selectedFolderList,
            });
            clearSelection();
          }}
          onCopy={() => {
            setPasteError('');
            setClipboard({
              mode: 'copy',
              files: selectedFiles.map((f) => ({ file_id: f.file_id, rel_path: f.rel_path, version: f.version })),
              folders: selectedFolderList,
            });
            clearSelection();
          }}
          onDownload={async () => {
            if (selectedFiles.length === 0) return;
            if (selectedFiles.length === 1) {
              await handleDownload(selectedFiles[0]);
              return;
            }
            setBulkBusy(true);
            try {
              await downloadSelectedZip(selectedFiles.map((f) => f.file_id));
            } finally {
              setBulkBusy(false);
            }
          }}
          onDelete={() => setBulkDeleting(true)}
        />
      </div>

      {loading && <LoadingState message="Memuat daftar file..." variant={viewMode} />}
      {!loading && error && <ErrorState message={error} onRetry={() => void onRefresh()} />}
      {!loading && !error && entries.length === 0 && (
        <EmptyState
          title={query ? 'Tidak ada hasil pencarian' : 'Folder ini kosong'}
          description={
            query
              ? `Tidak ditemukan file yang cocok dengan "${query}".`
              : 'Upload file atau buat folder baru untuk mulai menyimpan data di server.'
          }
          action={
            query ? (
              <button type="button" className="btn" onClick={() => setQuery('')}>
                Hapus pencarian
              </button>
            ) : (
              <button
                type="button"
                className="btn btn-primary"
                onClick={() => fileInputRef.current?.click()}
              >
                <IconUpload size={16} />
                <span>Upload file pertama</span>
              </button>
            )
          }
        />
      )}

      {!loading && !error && entries.length > 0 && viewMode === 'list' && (
        <FileTable
          entries={entries}
          canEdit
          canShare
          selectedIds={selectedIds}
          selectedFolders={selectedFolders}
          onToggleSelect={toggleSelect}
          onToggleSelectFolder={toggleSelectFolder}
          onSelectSingleFile={selectSingleFile}
          onSelectSingleFolder={selectSingleFolder}
          onToggleSelectAll={toggleSelectAll}
          onOpenFolder={changeCwd}
          onOpenFile={setViewing}
          onDownload={(f) => void handleDownload(f)}
          onInfoFile={setInfoFile}
          onExtractZip={(f) => void handleExtractZipShortcut(f)}
          onRename={(f) => {
            setModalError('');
            setRenaming(f);
          }}
          onRenameFolder={(p) => {
            setModalError('');
            setRenamingFolder(p);
          }}
          onMove={(f) => {
            setModalError('');
            setMovingFiles([f]);
          }}
          onCutFile={(f) => {
            setPasteError('');
            setClipboard({ mode: 'cut', files: [{ file_id: f.file_id, rel_path: f.rel_path, version: f.version }], folders: [] });
          }}
          onCopyFile={(f) => {
            setPasteError('');
            setClipboard({ mode: 'copy', files: [{ file_id: f.file_id, rel_path: f.rel_path, version: f.version }], folders: [] });
          }}
          onCutFolder={(p) => {
            setPasteError('');
            setClipboard({ mode: 'cut', files: [], folders: [p] });
          }}
          onCopyFolder={(p) => {
            setPasteError('');
            setClipboard({ mode: 'copy', files: [], folders: [p] });
          }}
          starredIds={starredIds}
          onToggleStar={(f) => void toggleStar(f)}
          onShareFile={(f) => {
            setModalError('');
            setShareUrlResult('');
            setSharing({ label: f.rel_path, isFolder: false, fileId: f.file_id });
          }}
          onShareFolder={(p) => {
            setModalError('');
            setShareUrlResult('');
            setSharing({ label: p, isFolder: true, folderPath: p });
          }}
          onDeleteFolder={(p) => {
            setModalError('');
            setDeletingFolder(p);
          }}
          onDelete={setDeleting}
          onDropMove={(payload, dest) => void handleDropMove(payload, dest)}
        />
      )}

      {!loading && !error && entries.length > 0 && viewMode === 'grid' && (
        <FileGrid
          entries={entries}
          canEdit
          canShare
          selectedIds={selectedIds}
          selectedFolders={selectedFolders}
          loadThumbUrl={async (f) => {
            try {
              return await fetchAuthenticatedBlobUrl(adminThumbUrl(f.file_id));
            } catch {
              return fetchAuthenticatedBlobUrl(adminDownloadUrl(f.file_id, true));
            }
          }}
          loadVideoThumbUrl={(f) => fetchMediaStreamUrl(f.file_id)}
          loadTextPreview={(f) => fetchAuthenticatedText(adminDownloadUrl(f.file_id, true))}
          loadDocxPreview={(f) => fetchDocxPreview(f.file_id)}
          onToggleSelect={toggleSelect}
          onToggleSelectFolder={toggleSelectFolder}
          onSelectSingleFile={selectSingleFile}
          onSelectSingleFolder={selectSingleFolder}
          onOpenFolder={changeCwd}
          onOpenFile={setViewing}
          onDownload={(f) => void handleDownload(f)}
          onInfoFile={setInfoFile}
          onExtractZip={(f) => void handleExtractZipShortcut(f)}
          onRename={(f) => {
            setModalError('');
            setRenaming(f);
          }}
          onRenameFolder={(p) => {
            setModalError('');
            setRenamingFolder(p);
          }}
          onMove={(f) => {
            setModalError('');
            setMovingFiles([f]);
          }}
          onCutFile={(f) => {
            setPasteError('');
            setClipboard({ mode: 'cut', files: [{ file_id: f.file_id, rel_path: f.rel_path, version: f.version }], folders: [] });
          }}
          onCopyFile={(f) => {
            setPasteError('');
            setClipboard({ mode: 'copy', files: [{ file_id: f.file_id, rel_path: f.rel_path, version: f.version }], folders: [] });
          }}
          onCutFolder={(p) => {
            setPasteError('');
            setClipboard({ mode: 'cut', files: [], folders: [p] });
          }}
          onCopyFolder={(p) => {
            setPasteError('');
            setClipboard({ mode: 'copy', files: [], folders: [p] });
          }}
          starredIds={starredIds}
          onToggleStar={(f) => void toggleStar(f)}
          onShareFile={(f) => {
            setModalError('');
            setShareUrlResult('');
            setSharing({ label: f.rel_path, isFolder: false, fileId: f.file_id });
          }}
          onShareFolder={(p) => {
            setModalError('');
            setShareUrlResult('');
            setSharing({ label: p, isFolder: true, folderPath: p });
          }}
          onDeleteFolder={(p) => {
            setModalError('');
            setDeletingFolder(p);
          }}
          onDelete={setDeleting}
          onDropMove={(payload, dest) => void handleDropMove(payload, dest)}
        />
      )}

      {viewing && (
        <ViewerModal
          file={viewing}
          canEdit
          galleryLabel={viewingMediaIdx >= 0 ? `${viewingMediaIdx + 1} / ${galleryMedia.length}` : undefined}
          onPrev={viewingMediaIdx > 0 ? () => setViewing(galleryMedia[viewingMediaIdx - 1]) : undefined}
          onNext={
            viewingMediaIdx >= 0 && viewingMediaIdx < galleryMedia.length - 1
              ? () => setViewing(galleryMedia[viewingMediaIdx + 1])
              : undefined
          }
          loadBlobUrl={(f) => {
            const k = previewKind(f.rel_path);
            if (k === 'video' || k === 'audio') return fetchMediaStreamUrl(f.file_id);
            return fetchAuthenticatedBlobUrl(adminDownloadUrl(f.file_id, true));
          }}
          loadText={(f) => fetchAuthenticatedText(adminDownloadUrl(f.file_id, true))}
          loadDocxText={(f) => fetchDocxPreview(f.file_id)}
          onSaveText={async (f, content) => {
            const res = await saveFileContent(f.file_id, content, f.version);
            setViewing({ ...f, size_bytes: res.size_bytes, version: res.version });
            await onRefresh();
          }}
          onExtracted={async () => {
            await onRefresh();
          }}
          onDownload={(f) => void handleDownload(f)}
          onClose={() => setViewing(null)}
        />
      )}

      {newFolderOpen && (
        <PromptModal
          title="Buat folder baru"
          label="Nama folder"
          placeholder="Contoh: Dokumen 2026"
          submitLabel="Buat folder"
          busy={modalBusy}
          error={modalError}
          onClose={() => setNewFolderOpen(false)}
          onSubmit={async (name) => {
            setModalBusy(true);
            setModalError('');
            try {
              const target = joinRelPath(cwd, `${name.replace(/^\/+|\/+$/g, '')}/.keep`);
              await createFile(target, '');
              setNewFolderOpen(false);
              await onRefresh();
            } catch (err) {
              setModalError(err instanceof Error ? err.message : 'Gagal membuat folder.');
            } finally {
              setModalBusy(false);
            }
          }}
        />
      )}

      {newFileOpen && (
        <PromptModal
          title="Buat file teks baru"
          label="Nama file"
          placeholder="Contoh: catatan.md"
          submitLabel="Buat file"
          busy={modalBusy}
          error={modalError}
          onClose={() => setNewFileOpen(false)}
          onSubmit={async (name) => {
            setModalBusy(true);
            setModalError('');
            try {
              const target = joinRelPath(cwd, name);
              await createFile(target, '');
              setNewFileOpen(false);
              await onRefresh();
            } catch (err) {
              setModalError(err instanceof Error ? err.message : 'Gagal membuat file.');
            } finally {
              setModalBusy(false);
            }
          }}
        />
      )}

      {infoFile && (
        <FileInfoModal
          file={infoFile}
          canEdit
          onClose={() => setInfoFile(null)}
        />
      )}

      {insightsOpen && (
        <StorageInsightsModal
          onOpenFile={setViewing}
          onChanged={onRefresh}
          onClose={() => setInsightsOpen(false)}
        />
      )}

      {renaming && (
        <PromptModal
          title="Ubah nama file"
          label="Path atau nama baru"
          initialValue={renaming.rel_path}
          submitLabel="Simpan nama"
          busy={modalBusy}
          error={modalError}
          onClose={() => setRenaming(null)}
          onSubmit={async (newPath) => {
            setModalBusy(true);
            setModalError('');
            try {
              await renameFile(renaming.file_id, newPath, renaming.version);
              setRenaming(null);
              await onRefresh();
            } catch (err) {
              setModalError(err instanceof Error ? err.message : 'Gagal mengubah nama.');
            } finally {
              setModalBusy(false);
            }
          }}
        />
      )}

      {movingFiles && (
        <MoveModal
          count={movingFiles.length + movingFolders.length}
          folders={allFolders}
          currentFolder={cwd}
          busy={modalBusy}
          error={modalError}
          onClose={() => {
            setMovingFiles(null);
            setMovingFolders([]);
          }}
          onSubmit={async (destFolder) => {
            setModalBusy(true);
            setModalError('');
            try {
              for (const f of movingFiles) {
                const target = joinRelPath(destFolder, baseName(f.rel_path));
                if (target === f.rel_path) continue;
                await renameFile(f.file_id, target, f.version);
              }
              for (const fp of movingFolders) {
                await moveFolder(fp, destFolder);
              }
              setMovingFiles(null);
              setMovingFolders([]);
              clearSelection();
              await onRefresh();
            } catch (err) {
              setModalError(err instanceof Error ? err.message : 'Gagal memindahkan item.');
            } finally {
              setModalBusy(false);
            }
          }}
        />
      )}

      {bulkDeleting && (
        <ConfirmModal
          title={`Hapus ${totalSelectedCount} item?`}
          message="Semua file dan isi folder yang dipilih akan dipindahkan ke Sampah dan masih dapat dipulihkan."
          confirmLabel="Hapus semua"
          danger
          busy={modalBusy}
          onClose={() => setBulkDeleting(false)}
          onConfirm={async () => {
            setModalBusy(true);
            try {
              for (const f of selectedFiles) {
                await deleteFile(f.file_id, f.version);
              }
              for (const fp of selectedFolderList) {
                await deleteFolder(fp);
              }
              setBulkDeleting(false);
              clearSelection();
              await onRefresh();
            } finally {
              setModalBusy(false);
            }
          }}
        />
      )}

      {renamingFolder && (
        <PromptModal
          title="Ubah nama folder"
          label="Nama folder baru"
          initialValue={baseName(renamingFolder)}
          submitLabel="Simpan"
          busy={modalBusy}
          error={modalError}
          onClose={() => setRenamingFolder(null)}
          onSubmit={async (name) => {
            setModalBusy(true);
            setModalError('');
            try {
              await renameFolder(renamingFolder, name);
              setRenamingFolder(null);
              await onRefresh();
            } catch (err) {
              setModalError(err instanceof Error ? err.message : 'Gagal mengubah nama folder.');
            } finally {
              setModalBusy(false);
            }
          }}
        />
      )}

      {deletingFolder && (
        <ConfirmModal
          title="Hapus folder?"
          message={`Folder "${baseName(deletingFolder)}" beserta seluruh isinya akan dipindahkan ke folder Sampah dan masih dapat dipulihkan.`}
          confirmLabel="Hapus folder"
          danger
          busy={modalBusy}
          error={modalError}
          onClose={() => setDeletingFolder(null)}
          onConfirm={async () => {
            setModalBusy(true);
            setModalError('');
            try {
              await deleteFolder(deletingFolder);
              setSelectedFolders((prev) => {
                if (!prev.has(deletingFolder)) return prev;
                const next = new Set(prev);
                next.delete(deletingFolder);
                return next;
              });
              setDeletingFolder(null);
              await onRefresh();
            } catch (err) {
              setModalError(err instanceof Error ? err.message : 'Gagal menghapus folder.');
            } finally {
              setModalBusy(false);
            }
          }}
        />
      )}

      {deleting && (
        <ConfirmModal
          title="Pindahkan ke sampah?"
          message={`File "${baseName(deleting.rel_path)}" akan dipindahkan ke folder Sampah dan masih dapat dipulihkan.`}
          confirmLabel="Hapus"
          danger
          busy={modalBusy}
          onClose={() => setDeleting(null)}
          onConfirm={async () => {
            setModalBusy(true);
            try {
              await deleteFile(deleting.file_id, deleting.version);
              setDeleting(null);
              await onRefresh();
            } finally {
              setModalBusy(false);
            }
          }}
        />
      )}

      {sharing && (
        <CreateShareModal
          targetLabel={sharing.label}
          isFolder={sharing.isFolder}
          busy={modalBusy}
          error={modalError}
          createdUrl={shareUrlResult}
          onClose={() => {
            setSharing(null);
            setShareUrlResult('');
          }}
          onSubmit={async (opts) => {
            setModalBusy(true);
            setModalError('');
            try {
              const res = await createShare({
                file_id: sharing.fileId,
                folder_path: sharing.folderPath,
                permission: opts.permission,
                allow_upload: opts.allowUpload,
                password: opts.password || undefined,
                expires_in_hours: opts.expiresInHours,
                max_downloads: opts.maxDownloads,
              });
              setShareUrlResult(res.share_path);
              await onCreatedShare();
            } catch (err) {
              setModalError(err instanceof Error ? err.message : 'Gagal membuat link berbagi.');
            } finally {
              setModalBusy(false);
            }
          }}
        />
      )}
    </div>
  );
}
