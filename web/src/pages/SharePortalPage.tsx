import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  ApiError,
  claimShare,
  fetchShareData,
  getToken,
  loginAdmin,
  shareCreateFile,
  shareDeleteFile,
  shareDeleteFolder,
  shareFetchDocxPreview,
  shareRenameFile,
  shareRenameFolder,
  shareSaveContent,
  shareUrl,
  uploadWithProgress,
} from '../lib/api';
import {
  baseName,
  formatDate,
  joinRelPath,
  previewKind,
  SHARE_FILTER_OPTIONS,
  SORT_OPTIONS,
  sortEntriesByKey,
  type SortKey,
  type TypeFilter,
} from '../lib/format';
import {
  IconChevronRight,
  IconClose,
  IconCloud,
  IconDownload,
  IconGrid,
  IconList,
  IconMoon,
  IconSearch,
  IconSun,
} from '../lib/icons';
import type {
  DirEntry,
  FileItem,
  ShareBootstrap,
  ThemeMode,
  UploadProgressItem,
  ViewMode,
} from '../lib/types';
import { BulkActionBar } from '../components/BulkActionBar';
import { CreateActionMenu } from '../components/CreateActionMenu';
import { CustomSelect } from '../components/CustomSelect';
import { FileGrid } from '../components/FileGrid';
import { FileTable } from '../components/FileTable';
import { ConfirmModal, ModalFrame, PromptModal } from '../components/Modals';
import { EmptyState, ErrorState, LoadingState } from '../components/StateViews';
import { UploadBanner } from '../components/UploadBanner';
import { ViewerModal } from '../components/ViewerModal';

function buildShareEntries(
  files: FileItem[],
  knownFolders: string[],
  cwd: string,
  query: string,
  sortBy: SortKey,
  typeFilter: TypeFilter,
): DirEntry[] {
  const q = query.trim().toLowerCase();
  const clean = files.filter((f) => {
    if (baseName(f.rel_path) === '.keep') return false;
    if (q && !f.rel_path.toLowerCase().includes(q)) return false;
    if (typeFilter === 'all' || typeFilter === 'recent') return true;
    const k = previewKind(f.rel_path);
    if (typeFilter === 'image') return k === 'image';
    if (typeFilter === 'video') return k === 'video';
    if (typeFilter === 'audio') return k === 'audio';
    return k === 'pdf' || k === 'docx' || k === 'text';
  });
  if (q || typeFilter !== 'all') {
    const matchedFiles = clean.map((f) => ({ kind: 'file' as const, name: f.rel_path, path: f.rel_path, file: f }));
    if (q && typeFilter === 'all') {
      const folderSet = new Set<string>();
      for (const fp of knownFolders) {
        if (fp.toLowerCase().includes(q)) folderSet.add(fp);
      }
      const matchedFolders: DirEntry[] = Array.from(folderSet).map((fp) => ({
        kind: 'folder' as const,
        name: fp,
        path: fp,
        count: 0,
        sizeBytes: 0,
      }));
      return sortEntriesByKey([...matchedFolders, ...matchedFiles], sortBy);
    }
    return sortEntriesByKey(matchedFiles, sortBy);
  }
  const prefix = cwd ? `${cwd}/` : '';
  const folderCounts = new Map<string, number>();
  const folderSizes = new Map<string, number>();
  const items: DirEntry[] = [];

  // Register empty folders returned from the server (.keep markers hidden).
  for (const fp of knownFolders) {
    if (prefix && !fp.startsWith(prefix)) continue;
    const rest = prefix ? fp.slice(prefix.length) : fp;
    if (!rest) continue;
    const slash = rest.indexOf('/');
    const dir = slash >= 0 ? rest.slice(0, slash) : rest;
    if (dir && !folderCounts.has(dir)) {
      folderCounts.set(dir, 0);
      folderSizes.set(dir, 0);
    }
  }

  for (const f of clean) {
    if (prefix && !f.rel_path.startsWith(prefix)) continue;
    const rest = prefix ? f.rel_path.slice(prefix.length) : f.rel_path;
    const slash = rest.indexOf('/');
    if (slash >= 0) {
      const dir = rest.slice(0, slash);
      folderCounts.set(dir, (folderCounts.get(dir) || 0) + 1);
      folderSizes.set(dir, (folderSizes.get(dir) || 0) + f.size_bytes);
    } else if (rest) {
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

export function SharePortalPage({
  cfg,
  theme,
  onToggleTheme,
}: {
  cfg: ShareBootstrap;
  theme: ThemeMode;
  onToggleTheme: () => void;
}) {
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [isFolder, setIsFolder] = useState(cfg.isFolder);
  const [permission, setPermission] = useState<'viewer' | 'editor'>(cfg.permission);
  const [folderName, setFolderName] = useState(cfg.name);
  const [ownerUsername, setOwnerUsername] = useState('');
  const [updatedBy, setUpdatedBy] = useState('');
  const [updatedAt, setUpdatedAt] = useState('');
  const [knownFolders, setKnownFolders] = useState<string[]>([]);
  const [singleFile, setSingleFile] = useState<FileItem | null>(null);
  const [files, setFiles] = useState<FileItem[]>([]);
  const shareCwdKey = `cd_share_cwd:${cfg.token}`;
  const [cwd, setCwd] = useState(() => {
    try {
      return sessionStorage.getItem(shareCwdKey) || '';
    } catch {
      return '';
    }
  });
  const [sortBy, setSortBy] = useState<SortKey>('type-asc');
  const [typeFilter, setTypeFilter] = useState<TypeFilter>('all');
  const [query, setQuery] = useState('');
  const [viewMode, setViewMode] = useState<ViewMode>('list');
  const [uploads, setUploads] = useState<UploadProgressItem[]>([]);
  const [viewing, setViewing] = useState<FileItem | null>(null);
  const [newFolderOpen, setNewFolderOpen] = useState(false);
  const [newFileOpen, setNewFileOpen] = useState(false);
  const [renaming, setRenaming] = useState<FileItem | null>(null);
  const [deleting, setDeleting] = useState<FileItem | null>(null);
  const [renamingFolder, setRenamingFolder] = useState<string | null>(null);
  const [deletingFolder, setDeletingFolder] = useState<string | null>(null);
  const [modalBusy, setModalBusy] = useState(false);
  const [modalError, setModalError] = useState('');
  const [selectedIds, setSelectedIds] = useState<Set<string>>(() => new Set());
  const [selectedFolders, setSelectedFolders] = useState<Set<string>>(() => new Set());
  const [bulkDeleting, setBulkDeleting] = useState(false);
  const [bulkBusy, setBulkBusy] = useState(false);
  const [hasToken, setHasToken] = useState(() => Boolean(getToken()));
  const [savedNotice, setSavedNotice] = useState(false);
  const [loginOpen, setLoginOpen] = useState(false);
  const [loginUser, setLoginUser] = useState('');
  const [loginPass, setLoginPass] = useState('');
  const [loginTotp, setLoginTotp] = useState('');
  const [needTotp, setNeedTotp] = useState(false);
  const [loginErr, setLoginErr] = useState('');
  const [loginBusy, setLoginBusy] = useState(false);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const canEdit = permission === 'editor';

  const changeCwd = useCallback((next: string, push = true) => {
    setSelectedIds(new Set());
    setSelectedFolders(new Set());
    setCwd(next);
    try {
      sessionStorage.setItem(shareCwdKey, next);
      if (push) window.history.pushState({ cd_share_cwd: next }, '');
    } catch {
      // Ignore history/storage errors.
    }
  }, [shareCwdKey]);

  useEffect(() => {
    const onPop = (ev: PopStateEvent) => {
      const st = ev.state as { cd_share_cwd?: string } | null;
      const next = typeof st?.cd_share_cwd === 'string' ? st.cd_share_cwd : '';
      setCwd(next);
      try {
        sessionStorage.setItem(shareCwdKey, next);
      } catch {
        // Ignore storage errors.
      }
    };
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, [shareCwdKey]);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const data = await fetchShareData(cfg);
      setIsFolder(data.is_folder);
      setPermission(data.permission);
      setOwnerUsername(data.owner_username || '');
      setUpdatedBy(data.updated_by || '');
      setUpdatedAt(data.updated_at || '');
      if (data.is_folder) {
        setFolderName(data.name || cfg.name);
        setKnownFolders(Array.isArray(data.folders) ? data.folders : []);
        setFiles(Array.isArray(data.files) ? data.files : []);
      } else if (data.file) {
        setSingleFile(data.file);
        setViewing(data.file);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Gagal memuat data berbagi.');
    } finally {
      setLoading(false);
    }
  }, [cfg]);

  useEffect(() => {
    void load();
  }, [load]);

  // Auto-save share link into "Dibagikan ke saya" if visitor is signed in on this browser.
  useEffect(() => {
    if (!getToken()) return;
    claimShare(cfg)
      .then((res) => {
        if (res.saved) setSavedNotice(true);
      })
      .catch(() => {});
  }, [cfg]);

  const entries = useMemo(
    () => buildShareEntries(files, knownFolders, cwd, query, sortBy, typeFilter),
    [files, knownFolders, cwd, query, sortBy, typeFilter],
  );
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
  const crumbs = cwd ? cwd.split('/') : [];

  const selectedFiles = useMemo(
    () => files.filter((f) => selectedIds.has(f.file_id)),
    [files, selectedIds],
  );
  const selectedFolderList = useMemo(() => Array.from(selectedFolders), [selectedFolders]);
  const totalSelectedCount = selectedFiles.length + selectedFolderList.length;

  const clearSelection = () => {
    setSelectedIds(new Set());
    setSelectedFolders(new Set());
  };

  useEffect(() => {
    if (totalSelectedCount === 0) return;
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key !== 'Escape' || ev.defaultPrevented) return;
      const tag = (ev.target as HTMLElement | null)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      if (
        viewing ||
        newFolderOpen ||
        newFileOpen ||
        renaming ||
        deleting ||
        renamingFolder ||
        deletingFolder ||
        bulkDeleting ||
        loginOpen
      ) {
        return;
      }
      ev.preventDefault();
      clearSelection();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [
    totalSelectedCount,
    viewing,
    newFolderOpen,
    newFileOpen,
    renaming,
    deleting,
    renamingFolder,
    deletingFolder,
    bulkDeleting,
    loginOpen,
  ]);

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

  const selectSingleFile = (fileId: string) => {
    setSelectedIds(new Set([fileId]));
    setSelectedFolders(new Set());
  };

  const selectSingleFolder = (folderPath: string) => {
    setSelectedFolders(new Set([folderPath]));
    setSelectedIds(new Set());
  };

  const toggleSelectAll = (fileIds: string[], folderPaths: string[], checked: boolean) => {
    if (!checked) {
      clearSelection();
      return;
    }
    setSelectedIds(new Set(fileIds));
    setSelectedFolders(new Set(folderPaths));
  };

  const handleBulkDownload = async () => {
    if (selectedFiles.length === 0) return;
    if (selectedFiles.length === 1) {
      downloadFile(selectedFiles[0]);
      return;
    }
    for (const f of selectedFiles) {
      const a = document.createElement('a');
      a.href = shareUrl(cfg, '/download', { file_id: f.file_id });
      a.download = baseName(f.rel_path);
      document.body.appendChild(a);
      a.click();
      a.remove();
      await new Promise((r) => setTimeout(r, 250));
    }
  };

  const downloadFile = (file?: FileItem) => {
    const href = isFolder && file
      ? shareUrl(cfg, '/download', { file_id: file.file_id })
      : shareUrl(cfg, '/download');
    window.location.href = href;
  };

  const handleUpload = (fileList: FileList | File[]) => {
    Array.from(fileList).forEach((file) => {
      const id = `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
      const fd = new FormData();
      fd.append('sub', cwd);
      fd.append('file', file);
      const { promise, abort } = uploadWithProgress(shareUrl(cfg, '/upload'), fd, {
        auth: false,
        onProgress: (loaded, total) => {
          const percent = total > 0 ? Math.round((loaded / total) * 100) : 0;
          setUploads((prev) =>
            prev.map((u) => (u.id === id ? { ...u, loaded, total, percent } : u)),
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
          await load();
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

  return (
    <div className="flex min-h-dvh flex-col bg-[var(--bg)] text-[var(--text)]">
      <header className="fixed inset-x-0 top-0 z-30 border-b border-[var(--border)] bg-[var(--surface)]/95 backdrop-blur-md">
        <div className="flex h-14 w-full items-center justify-between gap-2 px-3 sm:px-5 lg:px-7">
          <div className="flex min-w-0 items-center gap-2">
            <a
              href="/"
              className="btn btn-ghost min-h-[40px] shrink-0 gap-1 px-2 text-xs font-medium text-[var(--text)]"
              aria-label="Kembali ke CloudDrive"
              title="Kembali ke CloudDrive"
            >
              <IconChevronRight size={16} className="rotate-180" />
              <span className="hidden sm:inline">Kembali</span>
            </a>
            <span className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent)] text-[var(--accent-text)]">
              <IconCloud size={18} />
            </span>
            <span className="truncate text-sm font-semibold">CloudDrive Share</span>
            <span className="hidden rounded border border-[var(--border)] bg-[var(--accent-soft)] px-2 py-0.5 text-xs font-medium text-[var(--accent)] sm:inline-flex">
              {canEdit ? 'Editor' : 'Viewer'}
            </span>
          </div>
          <div className="flex items-center gap-2">
            {savedNotice ? (
              <span className="hidden rounded border border-[var(--border)] bg-[var(--ok-soft)] px-2.5 py-1 text-xs font-medium text-[var(--ok)] sm:inline-flex">
                Tersimpan di Dibagikan ke saya
              </span>
            ) : !hasToken ? (
              <button
                type="button"
                className="btn min-h-[34px] px-3 text-xs"
                onClick={() => {
                  setLoginErr('');
                  setLoginOpen(true);
                }}
              >
                Simpan ke akun saya
              </button>
            ) : null}
            <button
              type="button"
              className="btn btn-ghost tap-target px-2"
              onClick={onToggleTheme}
              aria-label={theme === 'dark' ? 'Aktifkan mode terang' : 'Aktifkan mode gelap'}
            >
              {theme === 'dark' ? <IconSun size={18} /> : <IconMoon size={18} />}
            </button>
          </div>
        </div>
      </header>

      <main className="w-full flex-1 px-3 pt-[72px] pb-24 sm:px-5 sm:pt-[76px] lg:px-7">
        {loading && <LoadingState message="Memuat konten bersama..." variant={viewMode} />}
        {!loading && error && <ErrorState message={error} onRetry={() => void load()} />}

        {!loading && !error && !isFolder && singleFile && (
          <div className="surface-card mx-auto max-w-xl p-6 text-center">
            <h1 className="m-0 break-words text-lg font-semibold">{baseName(singleFile.rel_path)}</h1>
            <p className="mt-1.5 mb-5 text-sm text-[var(--text-muted)]">
              {ownerUsername ? `Dibagikan oleh ${ownerUsername} · ` : ''}
              Akses {canEdit ? 'Editor' : 'Lihat saja'}
              {updatedBy ? ` · Terakhir diubah oleh ${updatedBy}` : ''}
              {updatedAt ? ` (${formatDate(updatedAt)})` : ''}
            </p>
            <div className="flex flex-wrap justify-center gap-2">
              <button type="button" className="btn btn-primary" onClick={() => setViewing(singleFile)}>
                Buka preview
              </button>
              <button type="button" className="btn" onClick={() => downloadFile(singleFile)}>
                <IconDownload size={16} />
                <span>Download</span>
              </button>
            </div>
          </div>
        )}

        {!loading && !error && isFolder && (
          <>
            <div className="surface-card mb-4 flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between">
              <div className="min-w-0">
                <h1 className="m-0 break-words text-xl font-semibold tracking-tight">{folderName}</h1>
                <p className="mt-1 mb-0 text-xs text-[var(--text-muted)]">
                  {ownerUsername ? (
                    <>
                      Dibagikan oleh <strong className="text-[var(--text)]">{ownerUsername}</strong>
                    </>
                  ) : (
                    'Folder bersama'
                  )}
                  {updatedBy && (
                    <>
                      {' · '}Terakhir diubah oleh <strong className="text-[var(--text)]">{updatedBy}</strong>
                      {updatedAt ? ` (${formatDate(updatedAt)})` : ''}
                    </>
                  )}
                </p>
                <nav className="mt-2 flex flex-wrap items-center gap-1 text-sm text-[var(--text-muted)]" aria-label="Breadcrumb folder bersama">
                  <button
                    type="button"
                    className="rounded px-1.5 py-0.5 hover:bg-[var(--surface-subtle)] hover:text-[var(--text)]"
                    onClick={() => changeCwd('')}
                  >
                    {folderName}
                  </button>
                  {crumbs.map((seg, i) => {
                    const target = crumbs.slice(0, i + 1).join('/');
                    return (
                      <span key={target} className="inline-flex items-center gap-1">
                        <IconChevronRight size={14} />
                        <button
                          type="button"
                          className="rounded px-1.5 py-0.5 hover:bg-[var(--surface-subtle)] hover:text-[var(--text)]"
                          onClick={() => changeCwd(target)}
                        >
                          {seg}
                        </button>
                      </span>
                    );
                  })}
                </nav>
              </div>

              <div className="flex flex-col gap-2 sm:items-end">
                {canEdit && (
                  <div className="flex flex-wrap items-center gap-2">
                    <input
                      ref={fileInputRef}
                      type="file"
                      multiple
                      hidden
                      onChange={(ev) => {
                        if (ev.target.files?.length) handleUpload(ev.target.files);
                        ev.currentTarget.value = '';
                      }}
                    />
                    <CreateActionMenu
                      onUploadFile={() => fileInputRef.current?.click()}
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
                              onDownload: () => void handleBulkDownload(),
                              onDelete: canEdit ? () => setBulkDeleting(true) : undefined,
                            }
                          : undefined
                      }
                    />
                  </div>
                )}

                <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
                  <div className="relative sm:w-52">
                    <IconSearch
                      size={15}
                      className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-[var(--text-muted)]"
                    />
                    <input
                      type="search"
                      value={query}
                      onChange={(ev) => setQuery(ev.target.value)}
                      placeholder="Cari file atau folder"
                      aria-label="Cari file atau folder bersama"
                      autoComplete="off"
                      className="input min-h-[38px] py-1.5 pr-8 pl-9 text-xs"
                    />
                    {query && (
                      <button
                        type="button"
                        onClick={() => setQuery('')}
                        aria-label="Hapus pencarian"
                        className="absolute top-1/2 right-1.5 inline-flex h-6 w-6 -translate-y-1/2 items-center justify-center rounded text-[var(--text-muted)] hover:bg-[var(--surface-subtle)] hover:text-[var(--text)]"
                      >
                        <IconClose size={13} />
                      </button>
                    )}
                  </div>
                  <div className="grid grid-cols-2 gap-2 sm:flex sm:items-center">
                    <CustomSelect<TypeFilter>
                      compact
                      value={typeFilter}
                      onChange={setTypeFilter}
                      ariaLabel="Filter tipe file"
                      options={SHARE_FILTER_OPTIONS}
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
                        onClick={() => setViewMode('list')}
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
                        onClick={() => setViewMode('grid')}
                        aria-pressed={viewMode === 'grid'}
                        aria-label="Tampilan grid"
                        title="Tampilan grid"
                      >
                        <IconGrid size={17} />
                      </button>
                    </div>
                  </div>
                </div>
              </div>
            </div>

            <UploadBanner
              items={uploads}
              onDismiss={(id) => setUploads((prev) => prev.filter((u) => u.id !== id))}
            />

            <div className="pointer-events-none fixed bottom-6 left-1/2 z-40 hidden w-full max-w-[92vw] -translate-x-1/2 flex-col items-center gap-2 sm:flex">
              <BulkActionBar
                count={totalSelectedCount}
                fileCount={selectedFiles.length}
                canEdit={canEdit}
                busy={bulkBusy}
                onClear={clearSelection}
                onDownload={() => void handleBulkDownload()}
                onDelete={canEdit ? () => setBulkDeleting(true) : undefined}
              />
            </div>

            {!canEdit && totalSelectedCount > 0 && (
              <div className="safe-pb fixed inset-x-3 bottom-4 z-40 flex items-center justify-between gap-2 rounded-2xl border border-[var(--accent)]/40 bg-[var(--surface)] px-4 py-2.5 shadow-[var(--shadow-overlay)] sm:hidden">
                <span className="text-sm font-semibold text-[var(--accent)]">
                  {totalSelectedCount} dipilih
                </span>
                <div className="flex items-center gap-2">
                  {selectedFiles.length > 0 && (
                    <button
                      type="button"
                      className="btn btn-primary min-h-[40px] px-3 text-xs"
                      onClick={() => void handleBulkDownload()}
                    >
                      <IconDownload size={15} />
                      <span>Download</span>
                    </button>
                  )}
                  <button
                    type="button"
                    className="btn min-h-[40px] px-3 text-xs"
                    onClick={clearSelection}
                  >
                    Batal
                  </button>
                </div>
              </div>
            )}

            {entries.length === 0 ? (
              <EmptyState
                title="Folder ini kosong"
                description={
                  canEdit
                    ? 'Upload file atau buat folder baru di link bersama ini.'
                    : 'Belum ada file di dalam folder yang dibagikan.'
                }
              />
            ) : viewMode === 'list' ? (
              <FileTable
                entries={entries}
                canEdit={canEdit}
                canShare={false}
                selectedIds={selectedIds}
                selectedFolders={selectedFolders}
                onToggleSelect={toggleSelect}
                onToggleSelectFolder={toggleSelectFolder}
                onSelectSingleFile={selectSingleFile}
                onSelectSingleFolder={selectSingleFolder}
                onToggleSelectAll={toggleSelectAll}
                onOpenFolder={(fp) => changeCwd(fp)}
                onOpenFile={setViewing}
                onDownload={downloadFile}
                onRename={canEdit ? (f) => { setModalError(''); setRenaming(f); } : undefined}
                onDelete={canEdit ? setDeleting : undefined}
                onRenameFolder={canEdit ? (fp) => { setModalError(''); setRenamingFolder(fp); } : undefined}
                onDeleteFolder={canEdit ? (fp) => { setModalError(''); setDeletingFolder(fp); } : undefined}
              />
            ) : (
              <FileGrid
                entries={entries}
                canEdit={canEdit}
                canShare={false}
                selectedIds={selectedIds}
                selectedFolders={selectedFolders}
                onToggleSelect={toggleSelect}
                onToggleSelectFolder={toggleSelectFolder}
                onSelectSingleFile={selectSingleFile}
                onSelectSingleFolder={selectSingleFolder}
                loadThumbUrl={async (f) =>
                  isFolder
                    ? shareUrl(cfg, '/download', { file_id: f.file_id, inline: '1' })
                    : shareUrl(cfg, '/download', { inline: '1' })
                }
                loadVideoThumbUrl={async (f) =>
                  isFolder
                    ? shareUrl(cfg, '/download', { file_id: f.file_id, inline: '1' })
                    : shareUrl(cfg, '/download', { inline: '1' })
                }
                loadTextPreview={async (f) => {
                  const url = isFolder
                    ? shareUrl(cfg, '/download', { file_id: f.file_id, inline: '1' })
                    : shareUrl(cfg, '/download', { inline: '1' });
                  const resp = await fetch(url, { cache: 'no-store' });
                  if (!resp.ok) throw new Error('Gagal memuat preview');
                  return resp.text();
                }}
                loadDocxPreview={(f) => shareFetchDocxPreview(cfg, isFolder ? f.file_id : undefined)}
                onOpenFolder={(fp) => changeCwd(fp)}
                onOpenFile={setViewing}
                onDownload={downloadFile}
                onRename={canEdit ? (f) => { setModalError(''); setRenaming(f); } : undefined}
                onDelete={canEdit ? setDeleting : undefined}
                onRenameFolder={canEdit ? (fp) => { setModalError(''); setRenamingFolder(fp); } : undefined}
                onDeleteFolder={canEdit ? (fp) => { setModalError(''); setDeletingFolder(fp); } : undefined}
              />
            )}
          </>
        )}
      </main>

      {viewing && (
        <ViewerModal
          file={viewing}
          canEdit={canEdit}
          galleryLabel={viewingMediaIdx >= 0 ? `${viewingMediaIdx + 1} / ${galleryMedia.length}` : undefined}
          onPrev={viewingMediaIdx > 0 ? () => setViewing(galleryMedia[viewingMediaIdx - 1]) : undefined}
          onNext={
            viewingMediaIdx >= 0 && viewingMediaIdx < galleryMedia.length - 1
              ? () => setViewing(galleryMedia[viewingMediaIdx + 1])
              : undefined
          }
          loadBlobUrl={async (f) =>
            isFolder
              ? shareUrl(cfg, '/download', { file_id: f.file_id, inline: '1' })
              : shareUrl(cfg, '/download', { inline: '1' })
          }
          loadText={async (f) => {
            const res = await fetch(
              isFolder
                ? shareUrl(cfg, '/download', { file_id: f.file_id, inline: '1' })
                : shareUrl(cfg, '/download', { inline: '1' }),
              { cache: 'no-store' },
            );
            if (!res.ok) throw new Error('Gagal membuka isi file.');
            return res.text();
          }}
          loadDocxText={(f) => shareFetchDocxPreview(cfg, isFolder ? f.file_id : undefined)}
          onSaveText={
            canEdit
              ? async (f, content) => {
                  const res = await shareSaveContent(cfg, f.file_id, content, f.version);
                  setViewing({ ...f, size_bytes: res.size_bytes, version: res.version });
                  await load();
                }
              : undefined
          }
          onDownload={downloadFile}
          onClose={() => setViewing(null)}
        />
      )}

      {newFolderOpen && (
        <PromptModal
          title="Buat folder baru"
          label="Nama folder"
          submitLabel="Buat folder"
          busy={modalBusy}
          error={modalError}
          onClose={() => setNewFolderOpen(false)}
          onSubmit={async (name) => {
            setModalBusy(true);
            setModalError('');
            try {
              const cleanName = name.replace(/^\/+|\/+$/g, '');
              await shareCreateFile(cfg, joinRelPath(cwd, `${cleanName}/.keep`), '');
              setNewFolderOpen(false);
              await load();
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
          submitLabel="Buat file"
          busy={modalBusy}
          error={modalError}
          onClose={() => setNewFileOpen(false)}
          onSubmit={async (name) => {
            setModalBusy(true);
            setModalError('');
            try {
              await shareCreateFile(cfg, joinRelPath(cwd, name), '');
              setNewFileOpen(false);
              await load();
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
          label="Nama baru"
          initialValue={renaming.rel_path}
          submitLabel="Simpan nama"
          busy={modalBusy}
          error={modalError}
          onClose={() => setRenaming(null)}
          onSubmit={async (newPath) => {
            setModalBusy(true);
            setModalError('');
            try {
              await shareRenameFile(cfg, renaming.file_id, newPath, renaming.version);
              setRenaming(null);
              await load();
            } catch (err) {
              setModalError(err instanceof Error ? err.message : 'Gagal mengubah nama.');
            } finally {
              setModalBusy(false);
            }
          }}
        />
      )}

      {loginOpen && (
        <ModalFrame title="Masuk untuk menyimpan ke akun" onClose={() => setLoginOpen(false)}>
          <form
            className="flex flex-col gap-3.5"
            onSubmit={async (ev) => {
              ev.preventDefault();
              setLoginBusy(true);
              setLoginErr('');
              try {
                await loginAdmin(loginUser.trim(), loginPass, needTotp ? loginTotp : undefined);
                setHasToken(true);
                const res = await claimShare(cfg);
                if (res.saved) setSavedNotice(true);
                setLoginOpen(false);
              } catch (err) {
                if (err instanceof ApiError && err.code === 'TOTP_REQUIRED') {
                  setNeedTotp(true);
                  setLoginErr('Masukkan kode 2FA 6 digit.');
                } else {
                  setLoginErr(err instanceof Error ? err.message : 'Gagal masuk.');
                }
              } finally {
                setLoginBusy(false);
              }
            }}
          >
            <p className="m-0 text-xs text-[var(--text-muted)]">
              Item ini akan otomatis masuk ke menu <strong>Dibagikan ke saya</strong> pada akun Anda.
            </p>
            <div>
              <label htmlFor="sh-login-u" className="mb-1 block text-sm font-medium">
                Username
              </label>
              <input
                id="sh-login-u"
                className="input"
                autoComplete="username"
                autoCapitalize="none"
                autoCorrect="off"
                spellCheck={false}
                value={loginUser}
                onChange={(ev) => setLoginUser(ev.target.value)}
                required
                autoFocus
              />
            </div>
            <div>
              <label htmlFor="sh-login-p" className="mb-1 block text-sm font-medium">
                Password
              </label>
              <input
                id="sh-login-p"
                type="password"
                className="input"
                autoComplete="current-password"
                value={loginPass}
                onChange={(ev) => setLoginPass(ev.target.value)}
                required
              />
            </div>
            {needTotp && (
              <div>
                <label htmlFor="sh-login-t" className="mb-1 block text-sm font-medium">
                  Kode 2FA (6 digit)
                </label>
                <input
                  id="sh-login-t"
                  className="input mono"
                  inputMode="numeric"
                  maxLength={6}
                  value={loginTotp}
                  onChange={(ev) => setLoginTotp(ev.target.value)}
                  required
                />
              </div>
            )}
            {loginErr && <p className="m-0 text-xs text-[var(--danger)]">{loginErr}</p>}
            <div className="mt-2 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
              <button type="button" className="btn" onClick={() => setLoginOpen(false)} disabled={loginBusy}>
                Batal
              </button>
              <button type="submit" className="btn btn-primary" disabled={loginBusy}>
                {loginBusy ? 'Memproses...' : 'Masuk & Simpan'}
              </button>
            </div>
          </form>
        </ModalFrame>
      )}

      {renamingFolder && (
        <PromptModal
          title="Ubah nama folder"
          label="Nama folder baru"
          initialValue={baseName(renamingFolder)}
          submitLabel="Simpan nama"
          busy={modalBusy}
          error={modalError}
          onClose={() => setRenamingFolder(null)}
          onSubmit={async (newName) => {
            setModalBusy(true);
            setModalError('');
            try {
              await shareRenameFolder(cfg, renamingFolder, newName);
              setRenamingFolder(null);
              await load();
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
          message={`Folder "${baseName(deletingFolder)}" beserta seluruh isinya akan dipindahkan ke Sampah.`}
          confirmLabel="Hapus folder"
          danger
          busy={modalBusy}
          error={modalError}
          onClose={() => setDeletingFolder(null)}
          onConfirm={async () => {
            setModalBusy(true);
            setModalError('');
            try {
              await shareDeleteFolder(cfg, deletingFolder);
              setDeletingFolder(null);
              await load();
            } catch (err) {
              setModalError(err instanceof Error ? err.message : 'Gagal menghapus folder.');
            } finally {
              setModalBusy(false);
            }
          }}
        />
      )}

      {bulkDeleting && (
        <ConfirmModal
          title={`Hapus ${totalSelectedCount} item terpilih?`}
          message="Semua file dan isi folder yang dipilih akan dihapus dari folder bersama ini."
          confirmLabel="Hapus"
          danger
          busy={bulkBusy}
          error={modalError}
          onClose={() => setBulkDeleting(false)}
          onConfirm={async () => {
            setBulkBusy(true);
            setModalError('');
            try {
              for (const f of selectedFiles) {
                await shareDeleteFile(cfg, f.file_id);
              }
              for (const fp of selectedFolderList) {
                await shareDeleteFolder(cfg, fp);
              }
              setBulkDeleting(false);
              clearSelection();
              await load();
            } catch (err) {
              setModalError(err instanceof Error ? err.message : 'Gagal menghapus item terpilih.');
            } finally {
              setBulkBusy(false);
            }
          }}
        />
      )}

      {deleting && (
        <ConfirmModal
          title="Hapus file?"
          message={`File "${baseName(deleting.rel_path)}" akan dipindahkan ke sampah.`}
          confirmLabel="Hapus"
          danger
          busy={modalBusy}
          onClose={() => setDeleting(null)}
          onConfirm={async () => {
            setModalBusy(true);
            try {
              await shareDeleteFile(cfg, deleting.file_id);
              setDeleting(null);
              await load();
            } finally {
              setModalBusy(false);
            }
          }}
        />
      )}
    </div>
  );
}
