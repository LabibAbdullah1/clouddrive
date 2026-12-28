import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import {
  IconClose,
  IconCopy,
  IconDownload,
  IconFile,
  IconFolder,
  IconFolderMove,
  IconPlus,
  IconTrash,
  IconUpload,
} from '../lib/icons';

export interface FabSelectionActions {
  count: number;
  fileCount: number;
  busy?: boolean;
  onDownload: () => void;
  onCut?: () => void;
  onCopy?: () => void;
  onDelete?: () => void;
  onClear: () => void;
}

export interface FabClipboardActions {
  mode: 'cut' | 'copy';
  total: number;
  busy?: boolean;
  onPaste: () => void;
  onCancel: () => void;
}

export function CreateActionMenu({
  onUploadFile,
  onUploadFolder: _onUploadFolder,
  onNewFolder,
  onNewFile,
  hasBottomNav = false,
  selection,
  clipboard,
}: {
  onUploadFile: () => void;
  onUploadFolder?: () => void;
  onNewFolder: () => void;
  onNewFile: () => void;
  hasBottomNav?: boolean;
  selection?: FabSelectionActions;
  clipboard?: FabClipboardActions;
}) {
  const [menuOpen, setMenuOpen] = useState(false);
  const [fabOpen, setFabOpen] = useState(false);
  const [fabHidden, setFabHidden] = useState(false);
  const menuRef = useRef<HTMLDivElement | null>(null);
  const lastScrollYRef = useRef(0);

  const selectionActive = Boolean(selection && selection.count > 0);
  const clipboardActive = Boolean(!selectionActive && clipboard && clipboard.total > 0);

  useEffect(() => {
    if (!menuOpen) return;
    const onPointer = (ev: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(ev.target as Node)) {
        setMenuOpen(false);
      }
    };
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') setMenuOpen(false);
    };
    document.addEventListener('mousedown', onPointer);
    window.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onPointer);
      window.removeEventListener('keydown', onKey);
    };
  }, [menuOpen]);

  useEffect(() => {
    if (!fabOpen) return;
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') setFabOpen(false);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [fabOpen]);

  // Close speed dial whenever mode switches (e.g. entering clipboard or clearing selection).
  useEffect(() => {
    setFabOpen(false);
  }, [selectionActive, clipboardActive]);

  // Auto-hide "+ Baru" FAB on scroll down only in normal mode.
  // Keep visible during selectionMode ("{n} dipilih") and clipboardActive ("Tempel").
  useEffect(() => {
    if (fabOpen || selectionActive || clipboardActive) {
      setFabHidden(false);
      return;
    }
    lastScrollYRef.current = window.scrollY;
    let ticking = false;
    const onScroll = () => {
      if (ticking) return;
      ticking = true;
      window.requestAnimationFrame(() => {
        const y = window.scrollY;
        const delta = y - lastScrollYRef.current;
        if (y < 48 || delta < -6) {
          setFabHidden(false);
        } else if (y > 60 && delta > 8) {
          setFabHidden(true);
        }
        lastScrollYRef.current = y;
        ticking = false;
      });
    };
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, [fabOpen, selectionActive, clipboardActive]);

  const createActions = [
    { key: 'upload-file', label: 'Upload', icon: IconUpload, group: 'upload', danger: false, run: onUploadFile },
    { key: 'new-folder', label: 'Folder baru', icon: IconFolder, group: 'create', danger: false, run: onNewFolder },
    { key: 'new-file', label: 'File baru', icon: IconFile, group: 'create', danger: false, run: onNewFile },
  ];

  const selectionActions = selection
    ? [
        ...(selection.fileCount > 0
          ? [{
              key: 'download',
              label: selection.fileCount > 1 ? 'Download' : 'Download',
              icon: IconDownload,
              danger: false,
              run: selection.onDownload,
            }]
          : []),
        ...(selection.onCut
          ? [{ key: 'cut', label: 'Potong (Pindahkan)', icon: IconFolderMove, danger: false, run: selection.onCut }]
          : []),
        ...(selection.onCopy
          ? [{ key: 'copy', label: 'Salin', icon: IconCopy, danger: false, run: selection.onCopy }]
          : []),
        ...(selection.onDelete
          ? [{ key: 'delete', label: 'Hapus', icon: IconTrash, danger: true, run: selection.onDelete }]
          : []),
        { key: 'clear', label: 'Batal pilih', icon: IconClose, danger: false, run: selection.onClear },
      ]
    : [];

  const fabBottom = hasBottomNav
    ? 'bottom-[calc(var(--bottom-nav-h)+16px)]'
    : 'bottom-[calc(16px+env(safe-area-inset-bottom))]';

  const activeFabActions = selectionActive ? selectionActions : createActions;

  return (
    <>
      {/* Desktop single "+ Baru" popover button */}
      <div ref={menuRef} className="relative hidden sm:block">
        <button
          type="button"
          className="btn btn-primary"
          aria-haspopup="menu"
          aria-expanded={menuOpen}
          onClick={() => setMenuOpen((v) => !v)}
        >
          <IconPlus size={16} />
          <span>Baru</span>
        </button>
        {menuOpen && (
          <div
            role="menu"
            aria-label="Buat atau upload item"
            className="menu-pop absolute right-0 top-full z-40 mt-1.5 min-w-[192px] origin-top-right rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface)] p-1 shadow-[var(--shadow-overlay)]"
          >
            {createActions.map((act, idx) => {
              const Icon = act.icon;
              const prev = createActions[idx - 1];
              const showDivider = prev && prev.group !== act.group;
              return (
                <div key={act.key}>
                  {showDivider && <div className="my-1 border-t border-[var(--border)]" />}
                  <button
                    type="button"
                    role="menuitem"
                    className="flex min-h-[38px] w-full items-center gap-2.5 rounded-[var(--radius-sm)] px-3 py-2 text-left text-sm text-[var(--text)] transition-colors hover:bg-[var(--surface-subtle)]"
                    onClick={() => {
                      setMenuOpen(false);
                      act.run();
                    }}
                  >
                    <Icon size={16} className="text-[var(--accent)]" />
                    <span>{act.label}</span>
                  </button>
                </div>
              );
            })}
          </div>
        )}
      </div>

      {/* Mobile contextual hero FAB portaled to document.body so parent backdrop-filter/transform never traps position: fixed. */}
      {typeof document !== 'undefined' &&
        createPortal(
          <div className="sm:hidden">
        {fabOpen && !clipboardActive && (
          <div
            className="backdrop-fade overlay-backdrop fixed inset-0 z-30"
            aria-hidden="true"
            onClick={() => setFabOpen(false)}
          />
        )}
        <div
          className={`fixed right-4 ${fabBottom} z-40 flex flex-col items-end gap-2.5 transition-[opacity,transform] duration-200 ease-out ${
            fabHidden && !fabOpen && !selectionActive && !clipboardActive
              ? 'pointer-events-none scale-95 opacity-0'
              : 'scale-100 opacity-100'
          }`}
        >
          {fabOpen && !clipboardActive && (
            <div
              role="menu"
              aria-label={selectionActive ? 'Aksi item terpilih' : 'Buat atau upload item'}
              className="flex flex-col items-end gap-2"
            >
              {[...activeFabActions].reverse().map((act, idx) => {
                const Icon = act.icon;
                return (
                  <button
                    key={act.key}
                    type="button"
                    role="menuitem"
                    disabled={selectionActive && selection?.busy}
                    className={`fab-pop flex min-h-[46px] items-center gap-3 rounded-[var(--radius-lg)] border bg-[var(--surface)] px-4 text-sm font-medium shadow-[var(--shadow-overlay)] active:scale-[0.98] disabled:opacity-50 ${
                      act.danger
                        ? 'border-[var(--danger)]/40 text-[var(--danger)]'
                        : 'border-[var(--border)] text-[var(--text)]'
                    }`}
                    style={{ animationDelay: `${(activeFabActions.length - 1 - idx) * 30}ms` }}
                    onClick={() => {
                      setFabOpen(false);
                      act.run();
                    }}
                  >
                    <span
                      className={`inline-flex h-7 w-7 items-center justify-center rounded-[var(--radius-sm)] ${
                        act.danger
                          ? 'bg-[var(--danger-soft)] text-[var(--danger)]'
                          : 'bg-[var(--accent-soft)] text-[var(--accent)]'
                      }`}
                    >
                      <Icon size={16} />
                    </span>
                    <span>{act.label}</span>
                  </button>
                );
              })}
            </div>
          )}

          {clipboardActive && clipboard ? (
            <div className="flex items-center gap-2">
              <button
                type="button"
                aria-label="Batalkan pindah atau salin"
                disabled={clipboard.busy}
                onClick={clipboard.onCancel}
                className="inline-flex h-14 w-14 items-center justify-center rounded-2xl border border-[var(--border)] bg-[var(--surface)] text-[var(--text)] shadow-[var(--shadow-overlay)] transition-transform duration-150 active:scale-95 disabled:opacity-50"
              >
                <IconClose size={20} />
              </button>
              <button
                type="button"
                disabled={clipboard.busy}
                onClick={clipboard.onPaste}
                className="inline-flex h-14 items-center justify-center gap-2 rounded-2xl bg-[var(--accent)] px-5 text-sm font-semibold text-[var(--accent-text)] shadow-[var(--shadow-overlay)] transition-transform duration-150 active:scale-95 disabled:opacity-60"
              >
                {clipboard.mode === 'cut' ? <IconFolderMove size={18} /> : <IconCopy size={18} />}
                <span>{clipboard.busy ? 'Memproses...' : `Tempel (${clipboard.total})`}</span>
              </button>
            </div>
          ) : (
            <div className="flex items-center gap-2">
              {selectionActive && selection && (
                <button
                  type="button"
                  aria-label="Batal pilih semua"
                  disabled={selection.busy}
                  onClick={() => {
                    setFabOpen(false);
                    selection.onClear();
                  }}
                  className="inline-flex h-14 w-14 items-center justify-center rounded-2xl border border-[var(--border)] bg-[var(--surface)] text-[var(--text)] shadow-[var(--shadow-overlay)] transition-transform duration-150 active:scale-95 disabled:opacity-50"
                >
                  <IconClose size={20} />
                </button>
              )}
              <button
                type="button"
                aria-label={
                  selectionActive
                    ? fabOpen
                      ? 'Tutup menu item terpilih'
                      : `Aksi untuk ${selection?.count} item terpilih`
                    : fabOpen
                      ? 'Tutup menu baru'
                      : 'Buat atau upload'
                }
                aria-expanded={fabOpen}
                aria-haspopup="menu"
                onClick={() => setFabOpen((v) => !v)}
                className="inline-flex h-14 min-w-[56px] items-center justify-center gap-2 rounded-2xl bg-[var(--accent)] px-4 text-sm font-semibold text-[var(--accent-text)] shadow-[var(--shadow-overlay)] transition-transform duration-150 active:scale-95"
              >
                {fabOpen ? (
                  <IconPlus size={22} className="rotate-45 transition-transform duration-200" />
                ) : selectionActive ? (
                  <span>{selection?.count} dipilih</span>
                ) : (
                  <>
                    <IconPlus size={22} />
                    <span>Baru</span>
                  </>
                )}
              </button>
            </div>
          )}
        </div>
      </div>,
          document.body,
        )}
    </>
  );
}
