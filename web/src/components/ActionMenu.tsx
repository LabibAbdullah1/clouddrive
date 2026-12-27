import { useEffect, useRef, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { IconMoreVertical } from '../lib/icons';
import { useBodyScrollLock } from '../lib/useBodyScrollLock';

export interface ActionMenuItem {
  label: string;
  icon?: ReactNode;
  danger?: boolean;
  onSelect: () => void;
}

export function ActionMenu({
  label,
  items,
}: {
  label: string;
  items: ActionMenuItem[];
}) {
  const [open, setOpen] = useState(false);
  const [openUp, setOpenUp] = useState(false);
  const [dragY, setDragY] = useState(0);
  const wrapRef = useRef<HTMLDivElement | null>(null);
  const btnRef = useRef<HTMLButtonElement | null>(null);
  const sheetRef = useRef<HTMLDivElement | null>(null);
  const touchStartYRef = useRef<number | null>(null);
  const isMobileSheetOpen = open && typeof window !== 'undefined' && window.matchMedia('(max-width: 639px)').matches;
  useBodyScrollLock(isMobileSheetOpen);

  useEffect(() => {
    if (!open) {
      setDragY(0);
      touchStartYRef.current = null;
      return;
    }
    if (btnRef.current) {
      const rect = btnRef.current.getBoundingClientRect();
      const estHeight = Math.min(items.length * 38 + 16, 340);
      const spaceBelow = window.innerHeight - rect.bottom;
      const spaceAbove = rect.top;
      setOpenUp(spaceBelow < estHeight && spaceAbove > spaceBelow);
    }
    const onPointer = (ev: MouseEvent) => {
      const target = ev.target as Node;
      if (wrapRef.current?.contains(target)) return;
      if (sheetRef.current?.contains(target)) return;
      setOpen(false);
    };
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') {
        setOpen(false);
        btnRef.current?.focus();
      }
    };
    document.addEventListener('mousedown', onPointer);
    window.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onPointer);
      window.removeEventListener('keydown', onKey);
    };
  }, [open, items.length]);

  if (items.length === 0) return null;

  return (
    <div ref={wrapRef} className="relative inline-block shrink-0">
      <button
        ref={btnRef}
        type="button"
        className="btn btn-ghost min-h-[44px] min-w-[44px] px-1.5 sm:min-h-[34px] sm:min-w-[34px]"
        onClick={(ev) => {
          ev.stopPropagation();
          setOpen((v) => !v);
        }}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={label}
        title={label}
      >
        <IconMoreVertical size={18} />
      </button>

      {open && (
        <>
          {/* Mobile bottom sheet portaled to document.body so it always covers the full viewport above nav bars. */}
          {typeof document !== 'undefined' &&
            createPortal(
              <div className="sm:hidden">
                <div
                  className="overlay-backdrop fixed inset-0 z-[55] touch-none overscroll-contain"
                  aria-hidden="true"
                  onClick={(ev) => {
                    ev.stopPropagation();
                    setOpen(false);
                  }}
                />
                <div
                  ref={sheetRef}
                  role="menu"
                  aria-label={label}
                  style={{
                    transform: dragY > 0 ? `translateY(${dragY}px)` : undefined,
                    transition: dragY === 0 && touchStartYRef.current === null ? 'transform 180ms ease-out' : 'none',
                  }}
                  onTouchStart={(ev) => {
                    if (ev.touches.length !== 1) return;
                    if (sheetRef.current && sheetRef.current.scrollTop > 0) return;
                    touchStartYRef.current = ev.touches[0].clientY;
                  }}
                  onTouchMove={(ev) => {
                    if (touchStartYRef.current === null || ev.touches.length !== 1) return;
                    const dy = ev.touches[0].clientY - touchStartYRef.current;
                    if (dy > 0) {
                      setDragY(dy);
                    }
                  }}
                  onTouchEnd={() => {
                    if (touchStartYRef.current === null) return;
                    const shouldClose = dragY >= 72;
                    touchStartYRef.current = null;
                    setDragY(0);
                    if (shouldClose) setOpen(false);
                  }}
                  onTouchCancel={() => {
                    touchStartYRef.current = null;
                    setDragY(0);
                  }}
                  className="safe-pb sheet-up fixed inset-x-0 bottom-0 z-[60] max-h-[80dvh] overflow-y-auto overscroll-contain rounded-t-[var(--radius-lg)] border-t border-[var(--border)] bg-[var(--surface)] pb-2 pt-1.5 shadow-[var(--shadow-overlay)]"
                  onClick={(ev) => ev.stopPropagation()}
                >
                  <div className="touch-none">
                    <div className="mx-auto mb-2 h-1 w-10 rounded-full bg-[var(--border)]" aria-hidden="true" />
                    <div className="border-b border-[var(--border)] px-4 pb-2 pt-0.5 text-left text-xs font-medium text-[var(--text-muted)]">
                      <span className="line-clamp-1">{label}</span>
                    </div>
                  </div>
                  {items.map((item) => (
                    <button
                      key={item.label}
                      type="button"
                      role="menuitem"
                      className={`flex min-h-[44px] w-full items-center gap-3 px-4 py-2.5 text-left text-sm transition-colors ${
                        item.danger
                          ? 'text-[var(--danger)] hover:bg-[var(--danger-soft)]'
                          : 'text-[var(--text)] hover:bg-[var(--surface-subtle)]'
                      }`}
                      onClick={() => {
                        setOpen(false);
                        item.onSelect();
                      }}
                    >
                      {item.icon && <span className="inline-flex shrink-0 opacity-85">{item.icon}</span>}
                      <span className="truncate">{item.label}</span>
                    </button>
                  ))}
                </div>
              </div>,
              document.body,
            )}

          {/* Desktop anchored popover with automatic flip-up near bottom edge. */}
          <div
            role="menu"
            className={`absolute right-0 z-40 hidden min-w-[180px] max-h-[70dvh] overflow-y-auto rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface)] py-1 shadow-[var(--shadow-overlay)] sm:block ${
              openUp ? 'bottom-full mb-1' : 'top-full mt-1'
            }`}
            onClick={(ev) => ev.stopPropagation()}
          >
            {items.map((item) => (
              <button
                key={item.label}
                type="button"
                role="menuitem"
                className={`flex min-h-[36px] w-full items-center gap-2.5 px-3 py-2 text-left text-sm transition-colors ${
                  item.danger
                    ? 'text-[var(--danger)] hover:bg-[var(--danger-soft)]'
                    : 'text-[var(--text)] hover:bg-[var(--surface-subtle)]'
                }`}
                onClick={() => {
                  setOpen(false);
                  item.onSelect();
                }}
              >
                {item.icon && <span className="inline-flex shrink-0 opacity-85">{item.icon}</span>}
                <span className="truncate">{item.label}</span>
              </button>
            ))}
          </div>
        </>
      )}
    </div>
  );
}
