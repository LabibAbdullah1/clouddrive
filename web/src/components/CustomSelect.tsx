import { useEffect, useRef, useState } from 'react';
import { IconChevronRight } from '../lib/icons';

export interface SelectOption<T extends string | number = string> {
  value: T;
  label: string;
}

export function CustomSelect<T extends string | number = string>({
  id,
  value,
  options,
  onChange,
  ariaLabel,
  className = '',
  compact = false,
}: {
  id?: string;
  value: T;
  options: SelectOption<T>[];
  onChange: (next: T) => void;
  ariaLabel?: string;
  className?: string;
  compact?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [alignRight, setAlignRight] = useState(false);
  const wrapRef = useRef<HTMLDivElement | null>(null);
  const btnRef = useRef<HTMLButtonElement | null>(null);

  useEffect(() => {
    if (!open) return;
    if (compact && btnRef.current) {
      const rect = btnRef.current.getBoundingClientRect();
      const vw = window.innerWidth;
      const minMenuWidth = Math.max(rect.width, 168);
      const overflowsRight = rect.left + minMenuWidth > vw - 12;
      const fitsLeft = rect.right - minMenuWidth >= 12;
      setAlignRight(overflowsRight && fitsLeft);
    } else {
      setAlignRight(false);
    }
    const onPointer = (ev: MouseEvent) => {
      if (wrapRef.current && !wrapRef.current.contains(ev.target as Node)) {
        setOpen(false);
      }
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
  }, [open]);

  const current = options.find((o) => o.value === value) || options[0];

  return (
    <div ref={wrapRef} className={`relative ${compact ? 'inline-block' : 'w-full'} ${className}`}>
      <button
        ref={btnRef}
        id={id}
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-label={ariaLabel}
        onClick={() => setOpen((v) => !v)}
        className={`flex w-full items-center justify-between gap-3 rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--surface)] text-left text-[var(--text)] transition-colors hover:border-[var(--border-strong)] hover:bg-[var(--surface-subtle)] ${
          compact ? 'min-h-[44px] pl-3.5 pr-3 py-1.5 text-xs font-medium sm:min-h-[38px]' : 'min-h-[44px] pl-3.5 pr-3 py-2 text-sm sm:min-h-[42px]'
        }`}
      >
        <span className="truncate">{current?.label ?? ''}</span>
        <IconChevronRight
          size={15}
          className={`shrink-0 text-[var(--text-muted)] transition-transform duration-150 ${
            open ? '-rotate-90' : 'rotate-90'
          }`}
        />
      </button>

      {open && (
        <ul
          role="listbox"
          aria-label={ariaLabel}
          className={`absolute z-50 m-0 mt-1 max-h-60 max-w-[calc(100vw-24px)] overflow-y-auto rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface)] p-1 list-none shadow-[var(--shadow-overlay)] ${
            compact
              ? `${alignRight ? 'right-0' : 'left-0'} min-w-[168px]`
              : 'left-0 right-0'
          }`}
        >
          {options.map((opt) => {
            const active = opt.value === value;
            return (
              <li key={String(opt.value)} role="option" aria-selected={active}>
                <button
                  type="button"
                  onClick={() => {
                    onChange(opt.value);
                    setOpen(false);
                    btnRef.current?.focus();
                  }}
                  className={`flex min-h-[44px] w-full items-center justify-between gap-2 rounded-[var(--radius-sm)] px-2.5 py-1.5 text-left text-sm transition-colors sm:min-h-[38px] ${
                    active
                      ? 'bg-[var(--accent-soft)] font-semibold text-[var(--accent)]'
                      : 'text-[var(--text)] hover:bg-[var(--surface-subtle)]'
                  }`}
                >
                  <span className="truncate">{opt.label}</span>
                  {active && (
                    <span className="text-xs font-bold" aria-hidden="true">
                      ✓
                    </span>
                  )}
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
