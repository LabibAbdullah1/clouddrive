export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${Math.round(bytes)} B`;
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let idx = 0;
  let val = bytes;
  while (val >= 1000 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  const rounded = val >= 100 || idx === 0 ? Math.round(val) : Math.round(val * 10) / 10;
  const text = Number.isInteger(rounded) ? String(rounded) : rounded.toFixed(1).replace(/\.0$/, '');
  return `${text} ${units[idx]}`;
}

export function formatDate(iso?: string | null): string {
  if (!iso) return '-';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '-';
  return d.toLocaleString('id-ID', {
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function baseName(relPath: string): string {
  const clean = relPath.replace(/\\/g, '/').replace(/\/+$/, '');
  const idx = clean.lastIndexOf('/');
  return idx >= 0 ? clean.slice(idx + 1) : clean;
}

export function fileExtension(name: string): string {
  const lower = baseName(name).toLowerCase();
  if (lower.startsWith('.') && !lower.slice(1).includes('.')) {
    return lower.slice(1);
  }
  const dot = lower.lastIndexOf('.');
  return dot >= 0 ? lower.slice(dot + 1) : '';
}

export type PreviewKind = 'image' | 'pdf' | 'video' | 'audio' | 'docx' | 'xlsx' | 'zip' | 'text' | 'binary';

const IMAGE_EXT = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp', 'bmp', 'ico']);
const VIDEO_EXT = new Set(['mp4', 'webm', 'mov']);
const AUDIO_EXT = new Set(['mp3', 'wav', 'ogg', 'm4a']);
const TEXT_EXT = new Set([
  'txt', 'md', 'json', 'yaml', 'yml', 'env', 'csv', 'html', 'htm',
  'css', 'js', 'ts', 'tsx', 'jsx', 'go', 'py', 'php', 'sql', 'log',
  'xml', 'ini', 'conf', 'sh', 'ps1', 'bat', 'gitignore', 'htaccess',
]);

export function previewKind(name: string): PreviewKind {
  const ext = fileExtension(name);
  if (IMAGE_EXT.has(ext)) return 'image';
  if (ext === 'pdf') return 'pdf';
  if (VIDEO_EXT.has(ext)) return 'video';
  if (AUDIO_EXT.has(ext)) return 'audio';
  if (ext === 'docx') return 'docx';
  if (ext === 'xlsx') return 'xlsx';
  if (ext === 'zip') return 'zip';
  if (TEXT_EXT.has(ext) || ext === '') return 'text';
  return 'binary';
}

export function joinRelPath(folder: string, name: string): string {
  const left = folder.replace(/^\/+|\/+$/g, '');
  const right = name.replace(/^\/+|\/+$/g, '');
  if (!left) return right;
  if (!right) return left;
  return `${left}/${right}`;
}

export type SortKey = 'type-asc' | 'name-asc' | 'name-desc' | 'size-desc' | 'size-asc' | 'date-desc' | 'date-asc';
export type TypeFilter = 'all' | 'starred' | 'recent' | 'image' | 'doc' | 'video' | 'audio';

export const SORT_OPTIONS: { value: SortKey; label: string }[] = [
  { value: 'type-asc', label: 'Tipe (Folder, 0-9 A-Z)' },
  { value: 'name-asc', label: 'Nama 0-9 A-Z' },
  { value: 'name-desc', label: 'Nama Z-A 9-0' },
  { value: 'size-desc', label: 'Terbesar' },
  { value: 'size-asc', label: 'Terkecil' },
  { value: 'date-desc', label: 'Terbaru' },
  { value: 'date-asc', label: 'Terlama' },
];

export const SHARE_FILTER_OPTIONS: { value: TypeFilter; label: string }[] = [
  { value: 'all', label: 'Semua tipe' },
  { value: 'image', label: 'Gambar' },
  { value: 'doc', label: 'Dokumen' },
  { value: 'video', label: 'Video' },
  { value: 'audio', label: 'Audio' },
];

export function naturalCompare(a: string, b: string): number {
  return a.localeCompare(b, undefined, { numeric: true, sensitivity: 'base' });
}

export function sortEntriesByKey<T extends { kind: 'folder' | 'file'; name: string; sizeBytes?: number; file?: { size_bytes: number; updated_at?: string } }>(
  list: T[],
  sortBy: SortKey,
): T[] {
  return [...list].sort((a, b) => {
    if (a.kind !== b.kind) return a.kind === 'folder' ? -1 : 1;
    if (a.kind === 'folder' && b.kind === 'folder') {
      if (sortBy === 'size-desc') return (b.sizeBytes || 0) - (a.sizeBytes || 0);
      if (sortBy === 'size-asc') return (a.sizeBytes || 0) - (b.sizeBytes || 0);
      return sortBy === 'name-desc' ? naturalCompare(b.name, a.name) : naturalCompare(a.name, b.name);
    }
    const fa = a.file!;
    const fb = b.file!;
    switch (sortBy) {
      case 'type-asc': {
        const extA = fileExtension(a.name);
        const extB = fileExtension(b.name);
        if (extA !== extB) return extA.localeCompare(extB, undefined, { sensitivity: 'base' });
        return naturalCompare(a.name, b.name);
      }
      case 'name-desc':
        return naturalCompare(b.name, a.name);
      case 'size-desc':
        return fb.size_bytes - fa.size_bytes;
      case 'size-asc':
        return fa.size_bytes - fb.size_bytes;
      case 'date-desc':
        return (fb.updated_at || '').localeCompare(fa.updated_at || '');
      case 'date-asc':
        return (fa.updated_at || '').localeCompare(fb.updated_at || '');
      default:
        return naturalCompare(a.name, b.name);
    }
  });
}
