import { useEffect, useMemo, useRef, useState } from 'react';
import { baseName, formatBytes } from '../lib/format';
import { IconClose, IconFile, IconFolder, IconSearch } from '../lib/icons';
import type { FileItem } from '../lib/types';

interface PaletteItem {
  kind: 'folder' | 'file';
  key: string;
  label: string;
  sub: string;
  folderPath?: string;
  file?: FileItem;
}

export function CommandPalette({
  files,
  folders,
  onSelectFolder,
  onSelectFile,
  onClose,
}: {
  files: FileItem[];
  folders: string[];
  onSelectFolder: (path: string) => void;
  onSelectFile: (file: FileItem) => void;
  onClose: () => void;
}) {
  const [query, setQuery] = useState('');
  const [activeIndex, setActiveIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    inputRef.current?.focus();
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') {
        ev.preventDefault();
        onClose();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const items = useMemo<PaletteItem[]>(() => {
    const q = query.trim().toLowerCase();
    const out: PaletteItem[] = [];
    for (const fp of folders) {
      if (q && !fp.toLowerCase().includes(q)) continue;
      out.push({
        kind: 'folder',
        key: `d:${fp}`,
        label: baseName(fp),
        sub: fp,
        folderPath: fp,
      });
    }
    for (const f of files) {
      if (baseName(f.rel_path) === '.keep') continue;
      if (q && !f.rel_path.toLowerCase().includes(q)) continue;
      out.push({
        kind: 'file',
        key: `f:${f.file_id}`,
        label: baseName(f.rel_path),
        sub: `${f.rel_path} · ${formatBytes(f.size_bytes)}`,
        file: f,
      });
    }
    return out.slice(0, 40);
  }, [files, folders, query]);

  useEffect(() => {
    setActiveIndex(0);
  }, [query]);

  const choose = (item: PaletteItem | undefined) => {
    if (!item) return;
    if (item.kind === 'folder' && item.folderPath !== undefined) {
      onSelectFolder(item.folderPath);
    } else if (item.kind === 'file' && item.file) {
      onSelectFile(item.file);
    }
    onClose();
  };

  return (
    <div
      className="overlay-backdrop fixed inset-0 z-50 flex items-start justify-center p-4 pt-[12dvh]"
      onMouseDown={(ev) => {
        if (ev.target === ev.currentTarget) onClose();
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Cari cepat file dan folder"
        className="surface-card flex w-full max-w-lg flex-col overflow-hidden shadow-[var(--shadow-overlay)]"
      >
        <div className="flex items-center gap-2 border-b border-[var(--border)] px-3 py-2.5 focus-within:ring-2 focus-within:ring-inset focus-within:ring-[var(--focus-ring)]">
          <IconSearch size={18} className="shrink-0 text-[var(--text-muted)]" />
          <input
            ref={inputRef}
            type="search"
            className="w-full border-0 bg-transparent text-sm text-[var(--text)] outline-none placeholder:text-[var(--text-muted)]"
            placeholder="Cari cepat file atau folder..."
            value={query}
            onChange={(ev) => setQuery(ev.target.value)}
            onKeyDown={(ev) => {
              if (ev.key === 'ArrowDown') {
                ev.preventDefault();
                setActiveIndex((i) => Math.min(items.length - 1, i + 1));
              } else if (ev.key === 'ArrowUp') {
                ev.preventDefault();
                setActiveIndex((i) => Math.max(0, i - 1));
              } else if (ev.key === 'Enter') {
                ev.preventDefault();
                choose(items[activeIndex]);
              }
            }}
          />
          <button
            type="button"
            className="btn btn-ghost min-h-[44px] min-w-[44px] px-1.5 sm:min-h-[34px] sm:min-w-[34px]"
            aria-label="Tutup pencarian cepat"
            onClick={onClose}
          >
            <IconClose size={17} />
          </button>
        </div>

        <ul className="m-0 max-h-[52dvh] list-none divide-y divide-[var(--border)] overflow-y-auto p-1">
          {items.length === 0 ? (
            <li className="px-3 py-6 text-center text-sm text-[var(--text-muted)]">
              Tidak ada file atau folder yang cocok.
            </li>
          ) : (
            items.map((item, idx) => (
              <li key={item.key}>
                <button
                  type="button"
                  className={`flex w-full items-center gap-2.5 rounded-[var(--radius-sm)] px-3 py-2.5 text-left transition-colors ${
                    idx === activeIndex ? 'bg-[var(--accent-soft)]' : 'hover:bg-[var(--surface-subtle)]'
                  }`}
                  onMouseEnter={() => setActiveIndex(idx)}
                  onClick={() => choose(item)}
                >
                  {item.kind === 'folder' ? (
                    <IconFolder size={18} className="shrink-0 text-[var(--accent)]" />
                  ) : (
                    <IconFile size={18} className="shrink-0 text-[var(--text-muted)]" />
                  )}
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-sm font-medium text-[var(--text)]">{item.label}</div>
                    <div className="truncate text-xs text-[var(--text-muted)]">{item.sub}</div>
                  </div>
                </button>
              </li>
            ))
          )}
        </ul>

        <div className="flex items-center justify-between border-t border-[var(--border)] bg-[var(--surface-subtle)] px-3 py-1.5 text-xs text-[var(--text-muted)]">
          <span>↑↓ pilih · Enter buka · Esc tutup</span>
          <span>{items.length} hasil</span>
        </div>
      </div>
    </div>
  );
}
