import { useCallback, useEffect, useState } from 'react';
import {
  ApiError,
  fetchFiles,
  fetchQuota,
  fetchShares,
  fetchTrash,
  getToken,
  logoutAdmin,
  setToken,
} from './lib/api';
import type {
  FileItem,
  NavSection,
  ShareLinkItem,
  StorageQuota,
  ThemeMode,
  TrashItem,
  ViewMode,
} from './lib/types';
import { AppShell } from './components/AppShell';
import { DrivePage } from './pages/DrivePage';
import { LoginPage } from './pages/LoginPage';
import { SharePortalPage } from './pages/SharePortalPage';
import { SharesPage } from './pages/SharesPage';
import { TrashPage } from './pages/TrashPage';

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

export function App() {
  const [theme, setTheme] = useState<ThemeMode>(initialTheme);
  const [viewMode, setViewMode] = useState<ViewMode>(initialViewMode);
  const [authed, setAuthed] = useState<boolean>(() => Boolean(getToken()));
  const [section, setSection] = useState<NavSection>('drive');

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
    document.documentElement.classList.toggle('dark', theme === 'dark');
    try {
      localStorage.setItem('cd_theme', theme);
    } catch {
      // Ignore storage errors.
    }
  }, [theme]);

  const toggleTheme = () => setTheme((prev) => (prev === 'dark' ? 'light' : 'dark'));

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

  useEffect(() => {
    if (window.__CLOUDDRIVE_SHARE__) return;
    if (!authed) return;
    void refreshFiles();
    void refreshShares();
    void refreshTrash();
  }, [authed, refreshFiles, refreshShares, refreshTrash]);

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
      onNavigate={setSection}
      quota={quota}
      quotaLoading={quotaLoading}
      theme={theme}
      onToggleTheme={toggleTheme}
      trashCount={trash.length}
      onLogout={async () => {
        await logoutAdmin();
        setAuthed(false);
        setFiles([]);
        setShares([]);
        setTrash([]);
        setQuota(null);
      }}
    >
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
        />
      )}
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
    </AppShell>
  );
}
