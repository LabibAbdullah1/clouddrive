import { useEffect, useRef, useState, type ReactNode } from 'react';
import {
  IconActivity,
  IconClose,
  IconCloud,
  IconDownload,
  IconFolder,
  IconKey,
  IconLogout,
  IconMenu,
  IconMoon,
  IconPanelCollapse,
  IconShare,
  IconShield,
  IconSun,
  IconTrash,
  IconUsers,
} from '../lib/icons';
import type { NavSection, ShareLinkItem, StorageQuota, ThemeMode, TrashItem, UserProfile } from '../lib/types';
import { useBodyScrollLock } from '../lib/useBodyScrollLock';
import { NotificationsPopover } from './NotificationsPopover';
import { QuotaBar } from './QuotaBar';

const BASE_NAV_ITEMS: { id: NavSection; label: string; icon: typeof IconFolder; adminOnly?: boolean }[] = [
  { id: 'drive', label: 'File saya', icon: IconFolder },
  { id: 'shared-with-me', label: 'Dibagikan ke saya', icon: IconUsers },
  { id: 'shares', label: 'Link bersama', icon: IconShare },
  { id: 'trash', label: 'Sampah', icon: IconTrash },
  { id: 'security', label: 'Keamanan', icon: IconShield },
  { id: 'users', label: 'Pengguna', icon: IconUsers, adminOnly: true },
  { id: 'audit', label: 'Aktivitas', icon: IconActivity, adminOnly: true },
];

export function AppShell({
  active,
  onNavigate,
  me,
  quota,
  quotaLoading,
  theme,
  onToggleTheme,
  onOpenPassword,
  onOpenDesktopApp,
  onLogout,
  trashCount,
  shares = [],
  trash = [],
  children,
}: {
  active: NavSection;
  onNavigate: (next: NavSection) => void;
  me: UserProfile | null;
  quota: StorageQuota | null;
  quotaLoading: boolean;
  theme: ThemeMode;
  onToggleTheme: () => void;
  onOpenPassword: () => void;
  onOpenDesktopApp?: () => void;
  onLogout: () => void;
  trashCount: number;
  shares?: ShareLinkItem[];
  trash?: TrashItem[];
  children: ReactNode;
}) {
  const isSuperAdmin = me?.role === 'superadmin';
  const navItems = BASE_NAV_ITEMS.filter((it) => !it.adminOnly || isSuperAdmin);
  const quotaLabel = isSuperAdmin && (!me || me.quota_bytes === 0) ? 'Penyimpanan server' : 'Kuota CloudDrive';
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [drawerMounted, setDrawerMounted] = useState(false);
  const [drawerVisible, setDrawerVisible] = useState(false);
  const [collapsed, setCollapsed] = useState(false);
  const menuBtnRef = useRef<HTMLButtonElement | null>(null);
  useBodyScrollLock(drawerOpen);

  useEffect(() => {
    if (drawerOpen) {
      setDrawerMounted(true);
      const raf = window.requestAnimationFrame(() => {
        window.requestAnimationFrame(() => setDrawerVisible(true));
      });
      return () => window.cancelAnimationFrame(raf);
    }
    setDrawerVisible(false);
    const timer = window.setTimeout(() => setDrawerMounted(false), 220);
    return () => window.clearTimeout(timer);
  }, [drawerOpen]);

  useEffect(() => {
    if (!drawerOpen) return;
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') {
        setDrawerOpen(false);
        menuBtnRef.current?.focus();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [drawerOpen]);

  const handleSelect = (id: NavSection) => {
    onNavigate(id);
    setDrawerOpen(false);
  };

  return (
    <div className="flex min-h-dvh flex-col bg-[var(--bg)] text-[var(--text)] lg:flex-row">
      {/* Desktop sidebar */}
      <aside
        className={`fixed inset-y-0 left-0 z-20 hidden h-dvh shrink-0 flex-col overflow-y-auto overscroll-contain border-r border-[var(--border)] bg-[var(--surface)] transition-[width] duration-200 ease-[cubic-bezier(0.2,0.8,0.2,1)] lg:flex ${
          collapsed ? 'w-[72px]' : 'w-[248px]'
        }`}
        aria-label="Navigasi utama"
      >
        <div
          className={`flex h-16 items-center border-b border-[var(--border)] ${
            collapsed ? 'justify-center px-2' : 'justify-between px-3.5'
          }`}
        >
          {!collapsed && (
            <div className="flex min-w-0 items-center gap-2.5">
              <span className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent)] text-[var(--accent-text)]">
                <IconCloud size={18} />
              </span>
              <span className="truncate text-[15px] font-semibold tracking-tight">CloudDrive</span>
            </div>
          )}
          <div className="flex items-center gap-1">
            {!collapsed && (
              <NotificationsPopover
                quota={quota}
                shares={shares}
                trash={trash}
                onNavigate={onNavigate}
              />
            )}
            <button
              type="button"
              className="btn btn-ghost min-h-[38px] min-w-[38px] px-2"
              onClick={() => setCollapsed((v) => !v)}
              aria-expanded={!collapsed}
              aria-label={collapsed ? 'Perluas sidebar' : 'Ciutkan sidebar'}
              title={collapsed ? 'Perluas sidebar' : 'Ciutkan sidebar'}
            >
              <IconPanelCollapse size={18} />
            </button>
          </div>
        </div>

        <nav className="flex flex-1 flex-col gap-1 p-3" aria-label="Menu CloudDrive">
          {!collapsed && (
            <p className="mt-0 mb-1.5 px-2.5 text-xs font-medium text-[var(--text-muted)]">
              Ruang kerja
            </p>
          )}
          {navItems.map(({ id, label, icon: Icon }) => {
            const isActive = active === id;
            return (
              <button
                key={id}
                type="button"
                onClick={() => handleSelect(id)}
                aria-current={isActive ? 'page' : undefined}
                aria-label={collapsed ? label : undefined}
                title={collapsed ? label : undefined}
                className={`relative flex min-h-[42px] w-full items-center gap-3 rounded-[var(--radius-sm)] px-3 text-left text-sm transition-colors ${
                  collapsed ? 'justify-center px-0' : ''
                } ${
                  isActive
                    ? 'bg-[var(--accent-soft)] font-semibold text-[var(--accent)]'
                    : 'font-medium text-[var(--text-muted)] hover:bg-[var(--surface-subtle)] hover:text-[var(--text)]'
                }`}
              >
                <Icon size={18} />
                {!collapsed && <span className="flex-1 truncate">{label}</span>}
                {!collapsed && id === 'trash' && trashCount > 0 && (
                  <span className="rounded bg-[var(--surface)] px-1.5 py-0.5 text-xs font-medium text-[var(--text-muted)] border border-[var(--border)]">
                    {trashCount}
                  </span>
                )}
              </button>
            );
          })}
        </nav>

        <div className="flex flex-col gap-2 border-t border-[var(--border)] p-3">
          <QuotaBar quota={quota} loading={quotaLoading} collapsed={collapsed} label={quotaLabel} />
          {me && (
            <div
              className={`flex items-center gap-2.5 rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--surface-subtle)] ${
                collapsed ? 'justify-center p-1.5' : 'px-2.5 py-2'
              }`}
              title={`Masuk sebagai ${me.username} (${isSuperAdmin ? 'Admin' : 'Pengguna'})`}
            >
              <span
                aria-hidden="true"
                className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-[var(--accent-soft)] text-xs font-semibold uppercase text-[var(--accent)]"
              >
                {me.username.slice(0, 1)}
              </span>
              {!collapsed && (
                <div className="min-w-0 flex-1">
                  <p className="m-0 truncate text-xs font-semibold text-[var(--text)]">
                    {me.username}
                  </p>
                  <p className="m-0 truncate text-[11px] text-[var(--text-muted)]">
                    Masuk sebagai · {isSuperAdmin ? 'Admin' : 'Pengguna'}
                  </p>
                </div>
              )}
            </div>
          )}
          {!collapsed && me && onOpenDesktopApp && (
            <button
              type="button"
              className="btn btn-ghost w-full justify-start px-2.5 text-xs text-[var(--text-muted)]"
              onClick={onOpenDesktopApp}
            >
              <IconDownload size={15} />
              <span className="truncate">Aplikasi Desktop</span>
            </button>
          )}
          {!collapsed && me && (
            <button
              type="button"
              className="btn btn-ghost w-full justify-start px-2.5 text-xs text-[var(--text-muted)]"
              onClick={onOpenPassword}
            >
              <IconKey size={15} />
              <span className="truncate">Ganti password</span>
            </button>
          )}
          <div className={`flex gap-1.5 ${collapsed ? 'flex-col' : ''}`}>
            <button
              type="button"
              className={`btn btn-ghost flex-1 text-sm ${collapsed ? 'px-0' : ''}`}
              onClick={onToggleTheme}
              aria-label={theme === 'dark' ? 'Aktifkan mode terang' : 'Aktifkan mode gelap'}
              title={theme === 'dark' ? 'Mode terang' : 'Mode gelap'}
            >
              {theme === 'dark' ? <IconSun size={17} /> : <IconMoon size={17} />}
              {!collapsed && <span>{theme === 'dark' ? 'Terang' : 'Gelap'}</span>}
            </button>
            <button
              type="button"
              className={`btn btn-ghost flex-1 text-sm ${collapsed ? 'px-0' : ''}`}
              onClick={onLogout}
              aria-label="Keluar"
              title="Keluar"
            >
              <IconLogout size={17} />
              {!collapsed && <span>Keluar</span>}
            </button>
          </div>
        </div>
      </aside>

      {/* Mobile & tablet compact fixed header (always accessible while scrolling) */}
      <header className="fixed inset-x-0 top-0 z-30 flex h-14 items-center justify-between border-b border-[var(--border)] bg-[var(--surface)]/95 px-3 backdrop-blur-md lg:hidden">
        <button
          ref={menuBtnRef}
          type="button"
          className="btn btn-ghost gap-2 px-2.5 text-sm font-medium text-[var(--text)]"
          onClick={() => setDrawerOpen(true)}
          aria-expanded={drawerOpen}
          aria-controls="mobile-nav-drawer"
        >
          <IconMenu size={19} />
          <span>Menu</span>
        </button>

        <div className="flex items-center gap-2">
          <span className="inline-flex h-7 w-7 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent)] text-[var(--accent-text)]">
            <IconCloud size={16} />
          </span>
          <span className="text-sm font-semibold">CloudDrive</span>
        </div>

        <div className="flex items-center gap-0.5">
          <NotificationsPopover
            quota={quota}
            shares={shares}
            trash={trash}
            onNavigate={onNavigate}
          />
          <button
            type="button"
            className="btn btn-ghost tap-target px-2"
            onClick={onToggleTheme}
            aria-label={theme === 'dark' ? 'Aktifkan mode terang' : 'Aktifkan mode gelap'}
          >
            {theme === 'dark' ? <IconSun size={18} /> : <IconMoon size={18} />}
          </button>
        </div>
      </header>

      {/* Mobile slide-out drawer */}
      {drawerMounted && (
        <div
          className="fixed inset-0 z-50 flex lg:hidden"
          role="dialog"
          aria-modal="true"
          id="mobile-nav-drawer"
          aria-label="Menu navigasi"
        >
          <div
            className={`overlay-backdrop fixed inset-0 touch-none overscroll-contain transition-opacity duration-200 ease-out ${
              drawerVisible ? 'opacity-100' : 'opacity-0'
            }`}
            aria-hidden="true"
            onClick={() => {
              setDrawerOpen(false);
              menuBtnRef.current?.focus();
            }}
          />
          <div
            className={`safe-pb relative z-10 flex h-full w-[min(300px,84vw)] flex-col overflow-hidden overscroll-contain border-r border-[var(--border)] bg-[var(--surface)] shadow-[var(--shadow-overlay)] transition-transform duration-200 ease-[cubic-bezier(0.2,0.8,0.2,1)] ${
              drawerVisible ? 'translate-x-0' : '-translate-x-full'
            }`}
          >
            <div className="flex h-14 items-center justify-between border-b border-[var(--border)] px-4">
              <div className="flex items-center gap-2">
                <span className="inline-flex h-7 w-7 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent)] text-[var(--accent-text)]">
                  <IconCloud size={16} />
                </span>
                <span className="text-sm font-semibold">CloudDrive</span>
              </div>
              <button
                type="button"
                className="btn btn-ghost tap-target px-2"
                onClick={() => {
                  setDrawerOpen(false);
                  menuBtnRef.current?.focus();
                }}
                aria-label="Tutup menu"
              >
                <IconClose size={19} />
              </button>
            </div>

            <nav className="flex flex-1 flex-col gap-1 overflow-y-auto overscroll-contain p-3">
              {navItems.map(({ id, label, icon: Icon }) => {
                const isActive = active === id;
                return (
                  <button
                    key={id}
                    type="button"
                    onClick={() => handleSelect(id)}
                    aria-current={isActive ? 'page' : undefined}
                    className={`flex min-h-[44px] w-full items-center gap-3 rounded-[var(--radius-sm)] px-3 text-left text-sm ${
                      isActive
                        ? 'bg-[var(--accent-soft)] font-semibold text-[var(--accent)]'
                        : 'font-medium text-[var(--text)] hover:bg-[var(--surface-subtle)]'
                    }`}
                  >
                    <Icon size={18} />
                    <span className="flex-1">{label}</span>
                    {id === 'trash' && trashCount > 0 && (
                      <span className="rounded border border-[var(--border)] bg-[var(--surface)] px-1.5 py-0.5 text-xs text-[var(--text-muted)]">
                        {trashCount}
                      </span>
                    )}
                  </button>
                );
              })}
            </nav>

            <div className="flex flex-col gap-2.5 border-t border-[var(--border)] p-3">
              {me && (
                <div className="flex items-center gap-2.5 rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--surface-subtle)] px-3 py-2">
                  <span
                    aria-hidden="true"
                    className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-[var(--accent-soft)] text-xs font-semibold uppercase text-[var(--accent)]"
                  >
                    {me.username.slice(0, 1)}
                  </span>
                  <div className="min-w-0 flex-1">
                    <p className="m-0 truncate text-sm font-semibold text-[var(--text)]">
                      {me.username}
                    </p>
                    <p className="m-0 truncate text-xs text-[var(--text-muted)]">
                      Masuk sebagai · {isSuperAdmin ? 'Admin' : 'Pengguna'}
                    </p>
                  </div>
                </div>
              )}
              <QuotaBar quota={quota} loading={quotaLoading} label={quotaLabel} />
              {onOpenDesktopApp && (
                <button
                  type="button"
                  className="btn w-full justify-center"
                  onClick={() => {
                    setDrawerOpen(false);
                    onOpenDesktopApp();
                  }}
                >
                  <IconDownload size={17} />
                  <span>Aplikasi Desktop</span>
                </button>
              )}
              <button
                type="button"
                className="btn w-full justify-center"
                onClick={() => {
                  setDrawerOpen(false);
                  onOpenPassword();
                }}
              >
                <IconKey size={17} />
                <span>Ganti password</span>
              </button>
              <button
                type="button"
                className="btn w-full justify-center"
                onClick={onLogout}
              >
                <IconLogout size={17} />
                <span>Keluar</span>
              </button>
            </div>
          </div>
        </div>
      )}

      <main
        className={`min-w-0 flex-1 px-3 pt-[72px] pb-28 transition-[margin] duration-200 ease-[cubic-bezier(0.2,0.8,0.2,1)] sm:px-5 sm:pt-[76px] lg:px-7 lg:py-6 ${
          collapsed ? 'lg:ml-[72px]' : 'lg:ml-[248px]'
        }`}
      >
        <div className="w-full">{children}</div>
      </main>

      {/* Mobile bottom navigation bar for primary destinations */}
      <nav
        aria-label="Navigasi utama mobile"
        className="safe-pb fixed inset-x-0 bottom-0 z-30 grid grid-cols-4 border-t border-[var(--border)] bg-[var(--surface)]/95 backdrop-blur-md lg:hidden"
      >
        {[
          { id: 'drive' as NavSection, label: 'File', icon: IconFolder },
          { id: 'shared-with-me' as NavSection, label: 'Dibagikan', icon: IconUsers },
          { id: 'shares' as NavSection, label: 'Link', icon: IconShare },
          { id: 'trash' as NavSection, label: 'Sampah', icon: IconTrash },
        ].map((item) => {
          const Icon = item.icon;
          const isActive = active === item.id;
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => handleSelect(item.id)}
              aria-current={isActive ? 'page' : undefined}
              className={`relative flex min-h-[56px] flex-col items-center justify-center gap-0.5 px-1 pt-2 pb-1 text-[11px] font-medium transition-colors ${
                isActive ? 'text-[var(--accent)]' : 'text-[var(--text-muted)] active:text-[var(--text)]'
              }`}
            >
              {isActive && (
                <span
                  aria-hidden="true"
                  className="absolute top-0 left-1/2 h-[2px] w-8 -translate-x-1/2 rounded-b bg-[var(--accent)]"
                />
              )}
              <span className="relative inline-flex">
                <Icon size={20} />
                {item.id === 'trash' && trashCount > 0 && (
                  <span className="absolute -top-1.5 -right-2.5 min-w-[16px] rounded-full bg-[var(--danger)] px-1 text-center text-[10px] font-semibold leading-4 text-white tabular-nums">
                    {trashCount > 99 ? '99+' : trashCount}
                  </span>
                )}
              </span>
              <span className="truncate">{item.label}</span>
            </button>
          );
        })}
      </nav>
    </div>
  );
}
