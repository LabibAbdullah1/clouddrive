import { useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { formatBytes } from '../lib/format';
import { IconBell } from '../lib/icons';
import type { NavSection, ShareLinkItem, StorageQuota, TrashItem } from '../lib/types';

interface NoticeItem {
  id: string;
  level: 'warn' | 'danger' | 'info';
  title: string;
  detail: string;
  target?: NavSection;
}

export function NotificationsPopover({
  quota,
  shares,
  trash,
  onNavigate,
}: {
  quota: StorageQuota | null;
  shares: ShareLinkItem[];
  trash: TrashItem[];
  onNavigate: (next: NavSection) => void;
}) {
  const [open, setOpen] = useState(false);
  const [pos, setPos] = useState<{ top: number; left: number; isMobile: boolean }>({
    top: 60,
    left: 12,
    isMobile: true,
  });
  const btnRef = useRef<HTMLButtonElement | null>(null);
  const panelRef = useRef<HTMLDivElement | null>(null);

  const updatePos = () => {
    const isMobile = window.innerWidth < 1024;
    if (isMobile) {
      setPos({ top: 62, left: 12, isMobile: true });
      return;
    }
    const rect = btnRef.current?.getBoundingClientRect();
    if (!rect) return;
    const panelW = 320;
    const left = Math.min(Math.max(12, rect.left), window.innerWidth - panelW - 12);
    const top = Math.min(rect.bottom + 8, window.innerHeight - 160);
    setPos({ top, left, isMobile: false });
  };

  useEffect(() => {
    if (!open) return;
    updatePos();
    const onPointer = (ev: MouseEvent) => {
      const target = ev.target as Node;
      if (btnRef.current?.contains(target)) return;
      if (panelRef.current?.contains(target)) return;
      setOpen(false);
    };
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') {
        setOpen(false);
        btnRef.current?.focus();
      }
    };
    const onResize = () => updatePos();
    document.addEventListener('mousedown', onPointer);
    window.addEventListener('keydown', onKey);
    window.addEventListener('resize', onResize);
    return () => {
      document.removeEventListener('mousedown', onPointer);
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('resize', onResize);
    };
  }, [open]);

  const notices = useMemo<NoticeItem[]>(() => {
    const out: NoticeItem[] = [];
    if (quota && quota.total_bytes > 0) {
      const pct = Math.round((quota.used_bytes / quota.total_bytes) * 100);
      if (pct >= 95) {
        out.push({
          id: 'quota-crit',
          level: 'danger',
          title: `Penyimpanan hampir penuh (${pct}%)`,
          detail: `Sisa ${formatBytes(quota.free_bytes)} dari ${formatBytes(quota.total_bytes)}. Hapus file tidak terpakai.`,
          target: 'drive',
        });
      } else if (pct >= 85) {
        out.push({
          id: 'quota-warn',
          level: 'warn',
          title: `Penggunaan penyimpanan ${pct}%`,
          detail: `Tersisa ${formatBytes(quota.free_bytes)} dari ${formatBytes(quota.total_bytes)}.`,
          target: 'drive',
        });
      }
    }

    const now = Date.now();
    const soonShares = shares.filter((sh) => {
      if (!sh.expires_at) return false;
      const ms = new Date(sh.expires_at).getTime() - now;
      return ms > 0 && ms <= 24 * 60 * 60 * 1000;
    });
    if (soonShares.length > 0) {
      out.push({
        id: 'shares-expiring',
        level: 'warn',
        title: `${soonShares.length} link segera kedaluwarsa`,
        detail: 'Akan berakhir dalam waktu kurang dari 24 jam.',
        target: 'shares',
      });
    }

    const soonPurge = trash.filter((t) => {
      if (!t.purge_after) return false;
      const ms = new Date(t.purge_after).getTime() - now;
      return ms <= 3 * 24 * 60 * 60 * 1000;
    });
    if (soonPurge.length > 0) {
      out.push({
        id: 'trash-purge',
        level: 'info',
        title: `${soonPurge.length} file di Sampah segera dihapus`,
        detail: 'Akan dibersihkan permanen dalam 3 hari atau kurang.',
        target: 'trash',
      });
    }
    return out;
  }, [quota, shares, trash]);

  const hasDanger = notices.some((n) => n.level === 'danger');

  return (
    <div className="relative inline-block">
      <button
        ref={btnRef}
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={notices.length > 0 ? `Notifikasi (${notices.length})` : 'Notifikasi'}
        title="Notifikasi"
        className="btn btn-ghost relative min-h-[38px] min-w-[38px] px-2"
      >
        <IconBell size={18} />
        {notices.length > 0 && (
          <span
            className={`absolute top-1.5 right-1.5 inline-flex h-4 min-w-[16px] items-center justify-center rounded-full px-1 text-[10px] font-bold text-white ${
              hasDanger ? 'bg-[var(--danger)]' : 'bg-[var(--accent)]'
            }`}
          >
            {notices.length}
          </span>
        )}
      </button>

      {open &&
        typeof document !== 'undefined' &&
        createPortal(
          <>
            {pos.isMobile && (
              <div
                aria-hidden="true"
                onClick={() => setOpen(false)}
                className="fixed inset-0 z-[60] bg-black/20 touch-none overscroll-contain lg:hidden"
              />
            )}
            <div
              ref={panelRef}
              role="menu"
              aria-label="Daftar notifikasi"
              style={
                pos.isMobile
                  ? { top: `${pos.top}px`, left: '12px', right: '12px' }
                  : { top: `${pos.top}px`, left: `${pos.left}px`, width: '320px' }
              }
              className="fixed z-[65] max-h-[70dvh] overflow-y-auto overscroll-contain rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface)] shadow-[var(--shadow-overlay)]"
            >
              <div className="border-b border-[var(--border)] bg-[var(--surface-subtle)] px-3.5 py-2.5 text-xs font-semibold text-[var(--text)]">
                Notifikasi
              </div>
              {notices.length === 0 ? (
                <p className="m-0 px-3.5 py-5 text-center text-xs text-[var(--text-muted)]">
                  Tidak ada peringatan baru. Semua aman!
                </p>
              ) : (
                <div className="divide-y divide-[var(--border)]">
                  {notices.map((n) => (
                    <button
                      key={n.id}
                      type="button"
                      role="menuitem"
                      onClick={() => {
                        setOpen(false);
                        if (n.target) onNavigate(n.target);
                      }}
                      className="flex w-full flex-col gap-0.5 px-3.5 py-3 text-left transition-colors hover:bg-[var(--surface-subtle)]"
                    >
                      <span
                        className={`text-xs font-semibold ${
                          n.level === 'danger'
                            ? 'text-[var(--danger)]'
                            : n.level === 'warn'
                              ? 'text-[var(--warn)]'
                              : 'text-[var(--text)]'
                        }`}
                      >
                        {n.title}
                      </span>
                      <span className="text-[11px] leading-relaxed text-[var(--text-muted)]">
                        {n.detail}
                      </span>
                    </button>
                  ))}
                </div>
              )}
            </div>
          </>,
          document.body,
        )}
    </div>
  );
}
