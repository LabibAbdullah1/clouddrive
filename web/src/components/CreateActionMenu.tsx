import { useEffect, useRef, useState } from 'react';
import { IconFile, IconFolder, IconPlus, IconUpload } from '../lib/icons';

export function CreateActionMenu({
  onUploadFile,
  onUploadFolder,
  onNewFolder,
  onNewFile,
  hasBottomNav = false,
}: {
  onUploadFile: () => void;
  onUploadFolder?: () => void;
  onNewFolder: () => void;
  onNewFile: () => void;
  hasBottomNav?: boolean;
}) {
  const [menuOpen, setMenuOpen] = useState(false);
  const [fabOpen, setFabOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement | null>(null);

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

  const actions = [
    { key: 'upload-file', label: 'Upload file', icon: IconUpload, group: 'upload', run: onUploadFile },
    ...(onUploadFolder
      ? [{ key: 'upload-folder', label: 'Upload folder', icon: IconFolder, group: 'upload', run: onUploadFolder }]
      : []),
    { key: 'new-folder', label: 'Folder baru', icon: IconFolder, group: 'create', run: onNewFolder },
    { key: 'new-file', label: 'File baru', icon: IconFile, group: 'create', run: onNewFile },
  ];

  const fabBottom = hasBottomNav
    ? 'bottom-[calc(72px+env(safe-area-inset-bottom))]'
    : 'bottom-[calc(20px+env(safe-area-inset-bottom))]';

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
            className="absolute right-0 top-full z-40 mt-1.5 min-w-[192px] rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface)] p-1 shadow-[var(--shadow-overlay)]"
          >
            {actions.map((act, idx) => {
              const Icon = act.icon;
              const prev = actions[idx - 1];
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

      {/* Mobile hero floating "+ Baru" button with staggered speed dial */}
      <div className="sm:hidden">
        {fabOpen && (
          <div
            className="overlay-backdrop fixed inset-0 z-30"
            aria-hidden="true"
            onClick={() => setFabOpen(false)}
          />
        )}
        <div className={`fixed right-4 ${fabBottom} z-40 flex flex-col items-end gap-2.5`}>
          {fabOpen && (
            <div role="menu" aria-label="Buat atau upload item" className="flex flex-col items-end gap-2">
              {[...actions].reverse().map((act, idx) => {
                const Icon = act.icon;
                return (
                  <button
                    key={act.key}
                    type="button"
                    role="menuitem"
                    className="fab-pop flex min-h-[46px] items-center gap-3 rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--surface)] px-4 text-sm font-medium text-[var(--text)] shadow-[var(--shadow-overlay)] active:scale-[0.98]"
                    style={{ animationDelay: `${(actions.length - 1 - idx) * 30}ms` }}
                    onClick={() => {
                      setFabOpen(false);
                      act.run();
                    }}
                  >
                    <span className="inline-flex h-7 w-7 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent-soft)] text-[var(--accent)]">
                      <Icon size={16} />
                    </span>
                    <span>{act.label}</span>
                  </button>
                );
              })}
            </div>
          )}

          <button
            type="button"
            aria-label={fabOpen ? 'Tutup menu baru' : 'Buat atau upload'}
            aria-expanded={fabOpen}
            aria-haspopup="menu"
            onClick={() => setFabOpen((v) => !v)}
            className="inline-flex h-14 min-w-[56px] items-center justify-center gap-2 rounded-2xl bg-[var(--accent)] px-4 text-sm font-semibold text-[var(--accent-text)] shadow-[var(--shadow-overlay)] transition-transform duration-150 active:scale-95"
          >
            <IconPlus
              size={22}
              className={`transition-transform duration-200 ${fabOpen ? 'rotate-45' : ''}`}
            />
            {!fabOpen && <span>Baru</span>}
          </button>
        </div>
      </div>
    </>
  );
}
