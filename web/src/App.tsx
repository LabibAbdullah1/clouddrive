import { useCallback, useEffect, useState } from 'react';
import {
  ApiError,
  changeOwnPassword,
  fetchAdminUsers,
  fetchFiles,
  fetchMe,
  fetchQuota,
  fetchShares,
  fetchTrash,
  getToken,
  logoutAdmin,
  setToken,
} from './lib/api';
import type {
  FileItem,
  ManagedUser,
  NavSection,
  ShareLinkItem,
  StorageQuota,
  ThemeMode,
  TrashItem,
  UserProfile,
  ViewMode,
} from './lib/types';
import { AppShell } from './components/AppShell';
import { DesktopAppModal } from './components/DesktopAppModal';
import { GlobalUploadWidget } from './components/GlobalUploadWidget';
import { ModalFrame } from './components/Modals';
import { useUploadManager } from './lib/useUploadManager';
import { AuditPage } from './pages/AuditPage';
import { DrivePage } from './pages/DrivePage';
import { LoginPage } from './pages/LoginPage';
import { SecurityPage } from './pages/SecurityPage';
import { SharedWithMePage } from './pages/SharedWithMePage';
import { SharePortalPage } from './pages/SharePortalPage';
import { SharesPage } from './pages/SharesPage';
import { TrashPage } from './pages/TrashPage';
import { UsersPage } from './pages/UsersPage';

function initialTheme(): ThemeMode {
  try {
    return localStorage.getItem('cd_theme') === 'dark' ? 'dark' : 'light';
  } catch {
    return 'light';
  }
}

function initialViewMode(): ViewMode {
  try {
    return localStorage.getItem('cd_view') === 'grid' ? 'grid' : 'list';
  } catch {
    return 'list';
  }
}

const VALID_SECTIONS: NavSection[] = ['drive', 'shared-with-me', 'shares', 'trash', 'security', 'users', 'audit'];
const NAV_SESSION_KEY = 'cd_nav_section';
const DRIVE_CWD_SESSION_KEY = 'cd_drive_cwd';

function initialSection(): NavSection {
  try {
    const saved = sessionStorage.getItem(NAV_SESSION_KEY) as NavSection | null;
    if (saved && VALID_SECTIONS.includes(saved)) return saved;
  } catch {
    // Ignore storage errors.
  }
  return 'drive';
}

export function App() {
  const [theme, setTheme] = useState<ThemeMode>(initialTheme);
  const [viewMode, setViewMode] = useState<ViewMode>(initialViewMode);
  const [authed, setAuthed] = useState<boolean>(() => Boolean(getToken()));
  const [section, setSection] = useState<NavSection>(initialSection);

  const [me, setMe] = useState<UserProfile | null>(null);
  const [users, setUsers] = useState<ManagedUser[]>([]);
  const [usersLoading, setUsersLoading] = useState(false);
  const [usersError, setUsersError] = useState('');

  const [pwOpen, setPwOpen] = useState(false);
  const [desktopAppOpen, setDesktopAppOpen] = useState(false);
  const [pwCur, setPwCur] = useState('');
  const [pwNew, setPwNew] = useState('');
  const [pwBusy, setPwBusy] = useState(false);
  const [pwError, setPwError] = useState('');
  const [pwDone, setPwDone] = useState('');

  const [quota, setQuota] = useState<StorageQuota | null>(null);
  const [quotaLoading, setQuotaLoading] = useState(false);

  const [files, setFiles] = useState<FileItem[]>([]);
  const [filesLoading, setFilesLoading] = useState(false);
  const [filesError, setFilesError] = useState('');

  const [shares, setShares] = useState<ShareLinkItem[]>([]);
  const [sharesLoading, setSharesLoading] = useState(false);
  const [sharesError, setSharesError] = useState('');

  const [trash, setTrash] = useState<TrashItem[]>([]);
  const [trashLoading, setTrashLoading] = useState(false);
  const [trashError, setTrashError] = useState('');

  useEffect(() => {
    const isDark = theme === 'dark';
    document.documentElement.classList.toggle('dark', isDark);
    const meta = document.getElementById('cd-theme-color');
    if (meta) meta.setAttribute('content', isDark ? '#171b22' : '#ffffff');
    try {
      localStorage.setItem('cd_theme', theme);
    } catch {
      // Ignore storage errors.
    }
  }, [theme]);

  const toggleTheme = () => setTheme((prev) => (prev === 'dark' ? 'light' : 'dark'));

  const navigateSection = useCallback((next: NavSection) => {
    setSection(next);
    try {
      sessionStorage.setItem(NAV_SESSION_KEY, next);
      window.history.pushState({ cd_section: next, cd_cwd: '' }, '');
    } catch {
      // Ignore history/storage errors.
    }
  }, []);

  useEffect(() => {
    const onPop = (ev: PopStateEvent) => {
      const st = ev.state as { cd_section?: NavSection } | null;
      const next: NavSection = st?.cd_section && VALID_SECTIONS.includes(st.cd_section) ? st.cd_section : 'drive';
      setSection(next);
      try {
        sessionStorage.setItem(NAV_SESSION_KEY, next);
      } catch {
        // Ignore storage errors.
      }
    };
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, []);

  useEffect(() => {
    if (me && me.role !== 'superadmin' && (section === 'users' || section === 'audit')) {
      setSection('drive');
      try {
        sessionStorage.setItem(NAV_SESSION_KEY, 'drive');
      } catch {
        // Ignore storage errors.
      }
    }
  }, [me, section]);

  const handleViewMode = (mode: ViewMode) => {
    setViewMode(mode);
    try {
      localStorage.setItem('cd_view', mode);
    } catch {
      // Ignore storage errors.
    }
  };

  const handleAuthError = (err: unknown) => {
    if (err instanceof ApiError && err.status === 401) {
      setToken('');
      setAuthed(false);
      return true;
    }
    return false;
  };

  const refreshQuota = useCallback(async () => {
    setQuotaLoading(true);
    try {
      setQuota(await fetchQuota());
    } catch (err) {
      handleAuthError(err);
    } finally {
      setQuotaLoading(false);
    }
  }, []);

  const refreshFiles = useCallback(async () => {
    setFilesLoading(true);
    setFilesError('');
    try {
      setFiles(await fetchFiles());
      void refreshQuota();
    } catch (err) {
      if (!handleAuthError(err)) {
        setFilesError(err instanceof Error ? err.message : 'Gagal memuat daftar file.');
      }
    } finally {
      setFilesLoading(false);
    }
  }, [refreshQuota]);

  const refreshShares = useCallback(async () => {
    setSharesLoading(true);
    setSharesError('');
    try {
      setShares(await fetchShares());
    } catch (err) {
      if (!handleAuthError(err)) {
        setSharesError(err instanceof Error ? err.message : 'Gagal memuat daftar link.');
      }
    } finally {
      setSharesLoading(false);
    }
  }, []);

  const refreshTrash = useCallback(async () => {
    setTrashLoading(true);
    setTrashError('');
    try {
      setTrash(await fetchTrash());
    } catch (err) {
      if (!handleAuthError(err)) {
        setTrashError(err instanceof Error ? err.message : 'Gagal memuat daftar sampah.');
      }
    } finally {
      setTrashLoading(false);
    }
  }, []);

  const refreshUsers = useCallback(async () => {
    setUsersLoading(true);
    setUsersError('');
    try {
      setUsers(await fetchAdminUsers());
    } catch (err) {
      if (!handleAuthError(err)) {
        setUsersError(err instanceof Error ? err.message : 'Gagal memuat daftar pengguna.');
      }
    } finally {
      setUsersLoading(false);
    }
  }, []);

  const uploadManager = useUploadManager(async () => {
    await Promise.all([refreshFiles(), refreshTrash()]);
  });

  useEffect(() => {
    if (window.__CLOUDDRIVE_SHARE__) return;
    if (!authed) return;
    fetchMe()
      .then((profile) => {
        setMe(profile);
        if (profile.role === 'superadmin') void refreshUsers();
      })
      .catch(handleAuthError);
    void refreshFiles();
    void refreshShares();
    void refreshTrash();
  }, [authed, refreshFiles, refreshShares, refreshTrash, refreshUsers]);

  if (window.__CLOUDDRIVE_SHARE__) {
    return (
      <SharePortalPage
        cfg={window.__CLOUDDRIVE_SHARE__}
        theme={theme}
        onToggleTheme={toggleTheme}
      />
    );
  }

  if (!authed) {
    return (
      <LoginPage
        theme={theme}
        onToggleTheme={toggleTheme}
        onSuccess={() => setAuthed(true)}
      />
    );
  }

  return (
    <AppShell
      active={section}
      onNavigate={navigateSection}
      me={me}
      quota={quota}
      quotaLoading={quotaLoading}
      theme={theme}
      onToggleTheme={toggleTheme}
      onOpenPassword={() => {
        setPwCur('');
        setPwNew('');
        setPwError('');
        setPwDone('');
        setPwOpen(true);
      }}
      onOpenDesktopApp={() => setDesktopAppOpen(true)}
      trashCount={trash.length}
      shares={shares}
      trash={trash}
      onLogout={async () => {
        await logoutAdmin();
        setAuthed(false);
        setMe(null);
        setUsers([]);
        setFiles([]);
        setShares([]);
        setTrash([]);
        setQuota(null);
        setSection('drive');
        try {
          sessionStorage.removeItem(NAV_SESSION_KEY);
          sessionStorage.removeItem(DRIVE_CWD_SESSION_KEY);
        } catch {
          // Ignore storage errors.
        }
      }}
    >
      <div key={section} className="page-enter">
        {section === 'drive' && (
          <DrivePage
            files={files}
            loading={filesLoading}
            error={filesError}
            viewMode={viewMode}
            onChangeViewMode={handleViewMode}
            onRefresh={async () => {
              await Promise.all([refreshFiles(), refreshTrash()]);
            }}
            onCreatedShare={refreshShares}
            onUploadFiles={uploadManager.enqueueUploads}
          />
        )}
        {section === 'shared-with-me' && <SharedWithMePage />}
        {section === 'shares' && (
          <SharesPage
            shares={shares}
            loading={sharesLoading}
            error={sharesError}
            onRefresh={refreshShares}
          />
        )}
        {section === 'trash' && (
          <TrashPage
            items={trash}
            loading={trashLoading}
            error={trashError}
            onRefresh={async () => {
              await Promise.all([refreshTrash(), refreshFiles()]);
            }}
          />
        )}
        {section === 'security' && <SecurityPage />}
        {section === 'users' && me?.role === 'superadmin' && (
          <UsersPage
            me={me}
            users={users}
            loading={usersLoading}
            error={usersError}
            onRefresh={refreshUsers}
          />
        )}
        {section === 'audit' && me?.role === 'superadmin' && <AuditPage />}
      </div>
      <GlobalUploadWidget
        items={uploadManager.uploads}
        onDismiss={uploadManager.dismissUpload}
        onClearFinished={uploadManager.clearFinished}
      />
      {pwOpen && (
        <ModalFrame title="Ganti password" onClose={() => setPwOpen(false)}>
          <form
            className="flex flex-col gap-3.5"
            onSubmit={async (ev) => {
              ev.preventDefault();
              setPwBusy(true);
              setPwError('');
              setPwDone('');
              try {
                await changeOwnPassword(pwCur, pwNew);
                setPwDone('Password berhasil diperbarui. Perangkat lain telah dikeluarkan.');
                setPwCur('');
                setPwNew('');
              } catch (err) {
                setPwError(err instanceof Error ? err.message : 'Gagal mengganti password.');
              } finally {
                setPwBusy(false);
              }
            }}
          >
            <div>
              <label htmlFor="self-pw-cur" className="mb-1.5 block text-sm font-medium">
                Password saat ini
              </label>
              <input
                id="self-pw-cur"
                type="password"
                className="input"
                autoComplete="current-password"
                value={pwCur}
                onChange={(ev) => setPwCur(ev.target.value)}
                required
                autoFocus
              />
            </div>
            <div>
              <label htmlFor="self-pw-new" className="mb-1.5 block text-sm font-medium">
                Password baru (minimal 8 karakter)
              </label>
              <input
                id="self-pw-new"
                type="password"
                className="input"
                autoComplete="new-password"
                value={pwNew}
                onChange={(ev) => setPwNew(ev.target.value)}
                required
                minLength={8}
              />
            </div>
            {pwError && <p className="m-0 text-xs text-[var(--danger)]">{pwError}</p>}
            {pwDone && <p className="m-0 text-xs font-medium text-[var(--ok)]">{pwDone}</p>}
            <div className="mt-2 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
              <button type="button" className="btn" onClick={() => setPwOpen(false)} disabled={pwBusy}>
                Tutup
              </button>
              <button type="submit" className="btn btn-primary" disabled={pwBusy}>
                {pwBusy ? 'Menyimpan...' : 'Simpan password'}
              </button>
            </div>
          </form>
        </ModalFrame>
      )}
      {desktopAppOpen && (
        <DesktopAppModal
          username={me?.username}
          onClose={() => setDesktopAppOpen(false)}
        />
      )}
    </AppShell>
  );
}
