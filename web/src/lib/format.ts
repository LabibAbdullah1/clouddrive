export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const idx = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  const val = bytes / Math.pow(1024, idx);
  return `${val >= 100 || idx === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[idx]}`;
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

export type PreviewKind = 'image' | 'pdf' | 'video' | 'audio' | 'docx' | 'text' | 'binary';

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
