import { useEffect, useMemo, useRef, useState } from 'react';
import { baseName, formatBytes, previewKind } from '../lib/format';
import {
  IconChevronRight,
  IconClose,
  IconFile,
  IconFolder,
  IconImage,
  IconSearch,
} from '../lib/icons';
import type { FileItem } from '../lib/types';

interface PaletteItem {
  kind: 'folder' | 'file';
  key: string;
  label: string;
  parent: string;
  meta: string;
  isImage?: boolean;
  folderPath?: string;
  file?: FileItem;
}

function parentDir(relPath: string): string {
  const idx = relPath.lastIndexOf('/');
  return idx > 0 ? relPath.slice(0, idx) : 'Root';
}

function Kbd({ children }: { children: string }) {
  return (
    <kbd className="mono inline-flex min-w-[20px] items-center justify-center rounded-[4px] border border-[var(--border)] bg-[var(--surface)] px-1.5 py-0.5 text-[11px] font-medium leading-none text-[var(--text-muted)]">
      {children}
    </kbd>
  );
}

export function CommandPalette({
  query,
  onQueryChange,
  open,
  onOpenChange,
  focusTick,
  files,
  folders,
  onSelectFolder,
  onSelectFile,
}: {
  query: string;
  onQueryChange: (next: string) => void;
  open: boolean;
  onOpenChange: (next: boolean) => void;
  focusTick: number;
  files: FileItem[];
  folders: string[];
  onSelectFolder: (path: string) => void;
  onSelectFile: (file: FileItem) => void;
}) {
  const [activeIndex, setActiveIndex] = useState(0);
  const wrapRef = useRef<HTMLDivElement | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);
  const itemRefs = useRef<(HTMLButtonElement | null)[]>([]);

  useEffect(() => {
    if (focusTick > 0) {
      inputRef.current?.focus();
      inputRef.current?.select();
    }
  }, [focusTick]);

  useEffect(() => {
    if (!open) return;
    const onPointer = (ev: MouseEvent) => {
      if (wrapRef.current && !wrapRef.current.contains(ev.target as Node)) {
        onOpenChange(false);
      }
    };
    document.addEventListener('mousedown', onPointer);
    return () => document.removeEventListener('mousedown', onPointer);
  }, [open, onOpenChange]);

  const { folderItems, fileItems, flat } = useMemo(() => {
    const q = query.trim().toLowerCase();
    const dirs: PaletteItem[] = [];
    for (const fp of folders) {
      if (q && !fp.toLowerCase().includes(q)) continue;
      dirs.push({
        kind: 'folder',
        key: `d:${fp}`,
        label: baseName(fp),
        parent: parentDir(fp),
        meta: 'Folder',
        folderPath: fp,
      });
    }
    const docs: PaletteItem[] = [];
    for (const f of files) {
      if (baseName(f.rel_path) === '.keep') continue;
      if (q && !f.rel_path.toLowerCase().includes(q)) continue;
      docs.push({
        kind: 'file',
        key: `f:${f.file_id}`,
        label: baseName(f.rel_path),
        parent: parentDir(f.rel_path),
        meta: formatBytes(f.size_bytes),
        isImage: previewKind(f.rel_path) === 'image',
        file: f,
      });
    }
    const cappedDirs = dirs.slice(0, 8);
    const cappedDocs = docs.slice(0, 24 - cappedDirs.length);
    return {
      folderItems: cappedDirs,
      fileItems: cappedDocs,
      flat: [...cappedDirs, ...cappedDocs],
    };
  }, [files, folders, query]);

  useEffect(() => {
    setActiveIndex(0);
  }, [query, open]);

  useEffect(() => {
    if (!open) return;
    itemRefs.current[activeIndex]?.scrollIntoView({ block: 'nearest' });
  }, [activeIndex, open]);

  const choose = (item: PaletteItem | undefined) => {
    if (!item) return;
    if (item.kind === 'folder' && item.folderPath !== undefined) {
      onSelectFolder(item.folderPath);
    } else if (item.kind === 'file' && item.file) {
      onSelectFile(item.file);
    }
    onOpenChange(false);
    inputRef.current?.blur();
  };

  const renderRow = (item: PaletteItem, idx: number) => {
    const active = idx === activeIndex;
    return (
      <li key={item.key}>
        <button
          ref={(el) => {
            itemRefs.current[idx] = el;
          }}
          type="button"
          className={`flex min-h-[46px] w-full items-center gap-3 rounded-[var(--radius-sm)] px-3 py-2 text-left transition-colors ${
            active
              ? 'bg-[var(--accent-soft)] text-[var(--text)]'
              : 'hover:bg-[var(--surface-subtle)]'
          }`}
          onMouseEnter={() => setActiveIndex(idx)}
          onClick={() => choose(item)}
        >
          <span
            className={`inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--radius-sm)] ${
              item.kind === 'folder'
                ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                : 'bg-[var(--surface-subtle)] text-[var(--text-muted)]'
            }`}
          >
            {item.kind === 'folder' ? (
              <IconFolder size={17} />
            ) : item.isImage ? (
              <IconImage size={17} className="text-[var(--accent)]" />
            ) : (
              <IconFile size={17} />
            )}
          </span>

          <div className="min-w-0 flex-1">
            <div className="truncate text-sm font-medium text-[var(--text)]">{item.label}</div>
            <div className="truncate text-xs text-[var(--text-muted)]">{item.parent}</div>
          </div>

          <span className="shrink-0 tabular-nums text-xs text-[var(--text-muted)]">
            {item.meta}
          </span>
          {active && (
            <IconChevronRight size={15} className="hidden shrink-0 text-[var(--accent)] sm:block" />
          )}
        </button>
      </li>
    );
  };

  return (
    <div ref={wrapRef} className="relative flex-1">
      <IconSearch
        size={16}
        className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-[var(--text-muted)]"
      />
      <input
        ref={inputRef}
        type="search"
        className={`input pl-9 ${query ? 'pr-11' : 'sm:pr-20'}`}
        placeholder="Cari file atau folder"
        value={query}
        onFocus={() => onOpenChange(true)}
        onChange={(ev) => {
          onQueryChange(ev.target.value);
          if (!open) onOpenChange(true);
        }}
        onKeyDown={(ev) => {
          if (ev.key === 'Escape') {
            ev.preventDefault();
            onOpenChange(false);
            inputRef.current?.blur();
          } else if (ev.key === 'ArrowDown') {
            ev.preventDefault();
            if (!open) onOpenChange(true);
            else setActiveIndex((i) => Math.min(flat.length - 1, i + 1));
          } else if (ev.key === 'ArrowUp' && open) {
            ev.preventDefault();
            setActiveIndex((i) => Math.max(0, i - 1));
          } else if (ev.key === 'Enter' && open && flat[activeIndex]) {
            ev.preventDefault();
            choose(flat[activeIndex]);
          }
        }}
        aria-label="Cari file atau folder"
        aria-expanded={open}
        aria-controls="unified-search-results"
      />
      {query ? (
        <button
          type="button"
          onClick={() => {
            onQueryChange('');
            inputRef.current?.focus();
          }}
          aria-label="Hapus kata kunci pencarian"
          className="btn btn-ghost absolute top-1/2 right-1 min-h-[34px] min-w-[34px] -translate-y-1/2 px-1.5"
        >
          <IconClose size={15} />
        </button>
      ) : (
        <span
          aria-hidden="true"
          className="mono pointer-events-none absolute top-1/2 right-2 hidden -translate-y-1/2 rounded-[4px] border border-[var(--border)] bg-[var(--surface-subtle)] px-1.5 py-0.5 text-[11px] font-medium text-[var(--text-muted)] sm:inline-flex"
        >
          Ctrl+K
        </span>
      )}

      {open && (
        <div
          id="unified-search-results"
          role="listbox"
          aria-label="Hasil pencarian cepat"
          className="surface-card absolute inset-x-0 top-full z-40 mt-1.5 flex max-h-[60dvh] flex-col overflow-hidden rounded-[var(--radius-lg)] shadow-[var(--shadow-overlay)]"
        >
          <div className="overflow-y-auto p-2">
            {flat.length === 0 ? (
              <div className="flex flex-col items-center gap-1 px-4 py-6 text-center">
                <p className="m-0 text-sm font-medium text-[var(--text)]">Tidak ada hasil</p>
                <p className="m-0 text-xs text-[var(--text-muted)]">
                  {query.trim()
                    ? `Tidak ditemukan item untuk "${query.trim()}".`
                    : 'Folder dan file Anda akan tampil di sini.'}
                </p>
              </div>
            ) : (
              <div className="flex flex-col gap-2.5">
                {folderItems.length > 0 && (
                  <div>
                    <div className="px-3 pb-1 text-xs font-medium text-[var(--text-muted)]">
                      Folder
                    </div>
                    <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
                      {folderItems.map((item, i) => renderRow(item, i))}
                    </ul>
                  </div>
                )}

                {fileItems.length > 0 && (
                  <div>
                    <div className="px-3 pb-1 text-xs font-medium text-[var(--text-muted)]">
                      File
                    </div>
                    <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
                      {fileItems.map((item, i) => renderRow(item, folderItems.length + i))}
                    </ul>
                  </div>
                )}
              </div>
            )}
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border)] bg-[var(--surface-subtle)] px-3 py-1.5 text-xs text-[var(--text-muted)]">
            <div className="hidden items-center gap-2 sm:flex">
              <span className="inline-flex items-center gap-1">
                <Kbd>↑</Kbd>
                <Kbd>↓</Kbd>
                <span>pilih</span>
              </span>
              <span className="inline-flex items-center gap-1">
                <Kbd>Enter</Kbd>
                <span>buka</span>
              </span>
              <span className="inline-flex items-center gap-1">
                <Kbd>Esc</Kbd>
                <span>tetap filter</span>
              </span>
            </div>
            <span className="tabular-nums">{flat.length} hasil cepat</span>
          </div>
        </div>
      )}
    </div>
  );
}
