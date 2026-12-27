import { useEffect, useMemo, useRef, useState } from 'react';
import {
  adminDownloadUrl,
  copyFile,
  copyFolder,
  createFile,
  createShare,
  deleteFile,
  deleteFolder,
  downloadSelectedZip,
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
  uploadFileResumable,
  uploadWithProgress,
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
  IconPlus,
  IconRefresh,
  IconUpload,
  IconFolder,
} from '../lib/icons';
import type { DirEntry, FileItem, UploadProgressItem, ViewMode } from '../lib/types';
import { BulkActionBar } from '../components/BulkActionBar';
import { ClipboardBar, type ClipboardItem } from '../components/ClipboardBar';
import { CommandPalette } from '../components/CommandPalette';
import { CustomSelect } from '../components/CustomSelect';
import { FileGrid } from '../components/FileGrid';
import { DRAG_ITEM_MIME, FileTable, type DragMovePayload } from '../components/FileTable';
import { ConfirmModal, CreateShareModal, MoveModal, PromptModal } from '../components/Modals';
import { EmptyState, ErrorState, LoadingState } from '../components/StateViews';
import { UploadBanner } from '../components/UploadBanner';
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
}: {
  files: FileItem[];
  loading: boolean;
  error: string;
  viewMode: ViewMode;
  onChangeViewMode: (mode: ViewMode) => void;
  onRefresh: () => Promise<void>;
  onCreatedShare: () => Promise<void>;
}) {
  const [cwd, setCwd] = useState('');
  const [query, setQuery] = useState('');
  const [dragActive, setDragActive] = useState(false);
  const [uploads, setUploads] = useState<UploadProgressItem[]>([]);
  const [viewing, setViewing] = useState<FileItem | null>(null);
  const [newFolderOpen, setNewFolderOpen] = useState(false);
  const [newFileOpen, setNewFileOpen] = useState(false);
  const [uploadMenuOpen, setUploadMenuOpen] = useState(false);
  const [fabOpen, setFabOpen] = useState(false);
  const uploadMenuRef = useRef<HTMLDivElement | null>(null);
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

  const toggleSelect = (fileId: string) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(fileId)) next.delete(fileId);
      else next.add(fileId);
      return next;
    });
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
    if (push) {
      try {
        window.history.pushState({ cd_section: 'drive', cd_cwd: next }, '');
      } catch {
        // Ignore history errors.
      }
    }
  };

  useEffect(() => {
    const onPop = (ev: PopStateEvent) => {
      const st = ev.state as { cd_section?: string; cd_cwd?: string } | null;
      if (st && typeof st.cd_cwd === 'string') {
        setCwd(st.cd_cwd);
        setQuery('');
        clearSelection();
      } else if (!st || !st.cd_section || st.cd_section === 'drive') {
        setCwd('');
        setQuery('');
        clearSelection();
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

  const galleryImages = useMemo(
    () =>
      entries
        .filter((e): e is Extract<DirEntry, { kind: 'file' }> => e.kind === 'file' && previewKind(e.file.rel_path) === 'image')
        .map((e) => e.file),
    [entries],
  );
  const viewingImgIdx = viewing ? galleryImages.findIndex((f) => f.file_id === viewing.file_id) : -1;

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

  useEffect(() => {
    if (!uploadMenuOpen) return;
    const onPointer = (ev: MouseEvent) => {
      if (uploadMenuRef.current && !uploadMenuRef.current.contains(ev.target as Node)) {
        setUploadMenuOpen(false);
      }
    };
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') setUploadMenuOpen(false);
    };
    document.addEventListener('mousedown', onPointer);
    window.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onPointer);
      window.removeEventListener('keydown', onKey);
    };
  }, [uploadMenuOpen]);

  useEffect(() => {
    if (!fabOpen) return;
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') setFabOpen(false);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [fabOpen]);

  useEffect(() => {
    const hasUploading = uploads.some((u) => u.status === 'uploading');
    if (!hasUploading) return;
    const onBeforeUnload = (ev: BeforeUnloadEvent) => {
      ev.preventDefault();
      ev.returnValue = '';
    };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [uploads]);

  const handleUploadFiles = (fileList: FileList | File[]) => {
    const arr = Array.from(fileList);
    if (arr.length === 0) return;

    const RESUMABLE_THRESHOLD = 8 * 1024 * 1024; // 8 MB

    arr.forEach((file) => {
      const id = `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
      const rel = (file as File & { webkitRelativePath?: string }).webkitRelativePath || '';
      const subDir = rel.includes('/') ? rel.slice(0, rel.lastIndexOf('/')) : '';
      const targetFolder = joinRelPath(cwd, subDir);

      if (file.size > RESUMABLE_THRESHOLD) {
        const { promise, abort } = uploadFileResumable(file, targetFolder, {
          onProgress: (info) => {
            setUploads((prev) =>
              prev.map((u) =>
                u.id === id
                  ? {
                      ...u,
                      loaded: info.loaded,
                      total: info.total,
                      percent: info.percent,
                      speedBps: info.speedBps,
                      etaSeconds: info.etaSeconds,
                      resumed: info.resumed,
                    }
                  : u,
              ),
            );
          },
        });
        setUploads((prev) => [
          { id, name: file.name, loaded: 0, total: file.size, percent: 0, status: 'uploading', abort },
          ...prev,
        ]);
        promise
          .then(async () => {
            setUploads((prev) =>
              prev.map((u) =>
                u.id === id
                  ? { ...u, status: 'done', percent: 100, speedBps: 0, etaSeconds: 0, abort: undefined }
                  : u,
              ),
            );
            await onRefresh();
          })
          .catch((err) => {
            setUploads((prev) =>
              prev.map((u) =>
                u.id === id
                  ? {
                      ...u,
                      status: 'error',
                      error: err instanceof Error ? err.message : 'Upload gagal.',
                      abort: undefined,
                    }
                  : u,
              ),
            );
          });
        return;
      }

      const fd = new FormData();
      fd.append('folder', targetFolder);
      fd.append('file', file);
      const startedAt = Date.now();

      const { promise, abort } = uploadWithProgress('/api/v1/files/upload', fd, {
        auth: true,
        onProgress: (loaded, total) => {
          const percent = total > 0 ? Math.round((loaded / total) * 100) : 0;
          const elapsedSec = Math.max(0.25, (Date.now() - startedAt) / 1000);
          const speedBps = loaded / elapsedSec;
          const etaSeconds = speedBps > 0 ? Math.ceil(Math.max(0, total - loaded) / speedBps) : 0;
          setUploads((prev) =>
            prev.map((u) =>
              u.id === id ? { ...u, loaded, total, percent, speedBps, etaSeconds } : u,
            ),
          );
        },
      });

      setUploads((prev) => [
        { id, name: file.name, loaded: 0, total: file.size, percent: 0, status: 'uploading', abort },
        ...prev,
      ]);

      promise
        .then(async () => {
          setUploads((prev) =>
            prev.map((u) =>
              u.id === id ? { ...u, status: 'done', percent: 100, abort: undefined } : u,
            ),
          );
          await onRefresh();
        })
        .catch((err) => {
          setUploads((prev) =>
            prev.map((u) =>
              u.id === id
                ? {
                    ...u,
                    status: 'error',
                    error: err instanceof Error ? err.message : 'Upload gagal.',
                    abort: undefined,
                  }
                : u,
            ),
          );
        });
    });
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
    <div
      onDragOver={(ev) => {
        ev.preventDefault();
        setDragActive(true);
      }}
      onDragLeave={(ev) => {
        if (ev.currentTarget === ev.target) setDragActive(false);
      }}
      onDrop={(ev) => {
        ev.preventDefault();
        setDragActive(false);
        if (ev.dataTransfer.files?.length) handleUploadFiles(ev.dataTransfer.files);
      }}
    >
      <div className="mb-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="m-0 text-xl font-semibold tracking-tight">File saya</h1>
          <nav className="mt-1 flex flex-wrap items-center gap-1 text-sm text-[var(--text-muted)]" aria-label="Breadcrumb folder">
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

        <div className="grid grid-cols-2 gap-2 sm:flex sm:flex-wrap sm:items-center">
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
          <div ref={uploadMenuRef} className="relative hidden sm:block">
            <button
              type="button"
              className="btn btn-primary"
              aria-haspopup="menu"
              aria-expanded={uploadMenuOpen}
              onClick={() => setUploadMenuOpen((v) => !v)}
            >
              <IconUpload size={16} />
              <span>Upload</span>
            </button>
            {uploadMenuOpen && (
              <div
                role="menu"
                className="absolute right-0 top-full z-40 mt-1.5 min-w-[180px] rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface)] p-1 shadow-[var(--shadow-overlay)]"
              >
                <button
                  type="button"
                  role="menuitem"
                  className="flex min-h-[38px] w-full items-center gap-2.5 rounded-[var(--radius-sm)] px-3 py-2 text-left text-sm text-[var(--text)] transition-colors hover:bg-[var(--surface-subtle)]"
                  onClick={() => {
                    setUploadMenuOpen(false);
                    fileInputRef.current?.click();
                  }}
                >
                  <IconUpload size={16} className="text-[var(--accent)]" />
                  <span>Upload file</span>
                </button>
                <button
                  type="button"
                  role="menuitem"
                  className="flex min-h-[38px] w-full items-center gap-2.5 rounded-[var(--radius-sm)] px-3 py-2 text-left text-sm text-[var(--text)] transition-colors hover:bg-[var(--surface-subtle)]"
                  onClick={() => {
                    setUploadMenuOpen(false);
                    folderInputRef.current?.click();
                  }}
                >
                  <IconFolder size={16} className="text-[var(--accent)]" />
                  <span>Upload folder</span>
                </button>
              </div>
            )}
          </div>
          <button
            type="button"
            className="btn"
            onClick={() => {
              setModalError('');
              setNewFolderOpen(true);
            }}
          >
            <IconPlus size={16} />
            <span>Folder</span>
          </button>
          <button
            type="button"
            className="btn"
            onClick={() => {
              setModalError('');
              setNewFileOpen(true);
            }}
          >
            <IconPlus size={16} />
            <span>File</span>
          </button>
        </div>
      </div>

      <div className="mb-4 flex flex-col gap-2 sm:flex-row sm:items-center">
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
        <div className="flex flex-wrap items-center gap-2">
          <CustomSelect<TypeFilter>
            compact
            value={typeFilter}
            onChange={setTypeFilter}
            ariaLabel="Filter tipe file"
            options={[
              { value: 'all', label: 'Semua tipe' },
              { value: 'starred', label: 'Favorit' },
              { value: 'recent', label: 'Terbaru (20)' },
              { value: 'image', label: 'Gambar' },
              { value: 'doc', label: 'Dokumen' },
              { value: 'video', label: 'Video' },
              { value: 'audio', label: 'Audio' },
            ]}
          />
          <CustomSelect<SortKey>
            compact
            value={sortBy}
            onChange={setSortBy}
            ariaLabel="Urutkan daftar"
            options={SORT_OPTIONS}
          />
          <button
            type="button"
            className={`btn px-3 ${viewMode === 'list' ? 'bg-[var(--accent-soft)] border-[var(--accent)] text-[var(--accent)]' : ''}`}
            onClick={() => onChangeViewMode('list')}
            aria-pressed={viewMode === 'list'}
            aria-label="Tampilan daftar"
          >
            <IconList size={17} />
          </button>
          <button
            type="button"
            className={`btn px-3 ${viewMode === 'grid' ? 'bg-[var(--accent-soft)] border-[var(--accent)] text-[var(--accent)]' : ''}`}
            onClick={() => onChangeViewMode('grid')}
            aria-pressed={viewMode === 'grid'}
            aria-label="Tampilan grid"
          >
            <IconGrid size={17} />
          </button>
          <button
            type="button"
            className="btn px-3"
            onClick={() => void onRefresh()}
            aria-label="Muat ulang daftar file"
            title="Muat ulang"
          >
            <IconRefresh size={17} />
          </button>
        </div>
      </div>

      {dragActive && (
        <div className="mb-4 rounded-[var(--radius-md)] border-2 border-dashed border-[var(--accent)] bg-[var(--accent-soft)] px-4 py-6 text-center text-sm font-medium text-[var(--accent)]">
          Lepas file di sini untuk mengunggah ke {cwd || 'Root'}
        </div>
      )}

      <UploadBanner
        items={uploads}
        onDismiss={(id) => setUploads((prev) => prev.filter((u) => u.id !== id))}
      />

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
      {pasteError && (
        <p className="mb-3 mt-0 text-xs font-medium text-[var(--danger)]" role="alert">
          {pasteError}
        </p>
      )}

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

      {loading && <LoadingState message="Memuat daftar file..." />}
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
          onToggleSelectAll={toggleSelectAll}
          onOpenFolder={changeCwd}
          onOpenFile={setViewing}
          onDownload={(f) => void handleDownload(f)}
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
          loadThumbUrl={(f) => fetchAuthenticatedBlobUrl(adminDownloadUrl(f.file_id, true))}
          onToggleSelect={toggleSelect}
          onToggleSelectFolder={toggleSelectFolder}
          onOpenFolder={changeCwd}
          onOpenFile={setViewing}
          onDownload={(f) => void handleDownload(f)}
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
          enableVersions
          galleryLabel={viewingImgIdx >= 0 ? `${viewingImgIdx + 1} / ${galleryImages.length}` : undefined}
          onPrev={viewingImgIdx > 0 ? () => setViewing(galleryImages[viewingImgIdx - 1]) : undefined}
          onNext={
            viewingImgIdx >= 0 && viewingImgIdx < galleryImages.length - 1
              ? () => setViewing(galleryImages[viewingImgIdx + 1])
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
          onRestored={async (updated) => {
            setViewing((prev) => (prev ? { ...prev, size_bytes: updated.size_bytes, version: updated.version } : prev));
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

      {/* Mobile hero floating upload button with 2-option speed dial */}
      <div className="sm:hidden">
        {fabOpen && (
          <div
            className="overlay-backdrop fixed inset-0 z-30"
            aria-hidden="true"
            onClick={() => setFabOpen(false)}
          />
        )}
        <div className="fixed right-4 bottom-[calc(72px+env(safe-area-inset-bottom))] z-40 flex flex-col items-end gap-2.5">
          {fabOpen && (
            <div role="menu" aria-label="Pilihan upload" className="flex flex-col items-end gap-2">
              <button
                type="button"
                role="menuitem"
                className="fab-pop flex min-h-[46px] items-center gap-3 rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--surface)] px-4 text-sm font-medium text-[var(--text)] shadow-[var(--shadow-overlay)] active:scale-[0.98]"
                onClick={() => {
                  setFabOpen(false);
                  folderInputRef.current?.click();
                }}
              >
                <span className="inline-flex h-7 w-7 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent-soft)] text-[var(--accent)]">
                  <IconFolder size={16} />
                </span>
                <span>Upload folder</span>
              </button>
              <button
                type="button"
                role="menuitem"
                className="fab-pop flex min-h-[46px] items-center gap-3 rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--surface)] px-4 text-sm font-medium text-[var(--text)] shadow-[var(--shadow-overlay)] active:scale-[0.98]"
                style={{ animationDelay: '35ms' }}
                onClick={() => {
                  setFabOpen(false);
                  fileInputRef.current?.click();
                }}
              >
                <span className="inline-flex h-7 w-7 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent-soft)] text-[var(--accent)]">
                  <IconUpload size={16} />
                </span>
                <span>Upload file</span>
              </button>
            </div>
          )}

          <button
            type="button"
            aria-label={fabOpen ? 'Tutup menu upload' : 'Upload file atau folder'}
            aria-expanded={fabOpen}
            aria-haspopup="menu"
            onClick={() => setFabOpen((v) => !v)}
            className="inline-flex h-14 min-w-[56px] items-center justify-center gap-2 rounded-2xl bg-[var(--accent)] px-4 text-sm font-semibold text-[var(--accent-text)] shadow-[var(--shadow-overlay)] transition-transform duration-150 active:scale-95"
          >
            <IconPlus
              size={22}
              className={`transition-transform duration-200 ${fabOpen ? 'rotate-45' : ''}`}
            />
            {!fabOpen && <span>Upload</span>}
          </button>
        </div>
      </div>
    </div>
  );
}
