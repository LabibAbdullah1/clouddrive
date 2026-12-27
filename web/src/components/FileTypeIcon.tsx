import { fileExtension } from '../lib/format';
import { IconFolder } from '../lib/icons';

interface IconMeta {
  bg: string;
  fg: string;
  kind: 'md' | 'zip' | 'pdf' | 'sheet' | 'word' | 'image' | 'video' | 'audio' | 'code' | 'file';
}

const IMAGE_EXT = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp', 'bmp', 'ico', 'svg']);
const VIDEO_EXT = new Set(['mp4', 'webm', 'mov', 'mkv', 'avi']);
const AUDIO_EXT = new Set(['mp3', 'wav', 'ogg', 'm4a', 'flac']);
const ZIP_EXT = new Set(['zip', 'rar', '7z', 'tar', 'gz', 'bz2']);
const SHEET_EXT = new Set(['xlsx', 'xls', 'csv', 'ods']);
const WORD_EXT = new Set(['docx', 'doc', 'odt', 'rtf']);
const CODE_EXT = new Set([
  'js', 'ts', 'tsx', 'jsx', 'go', 'py', 'php', 'sql', 'json', 'yaml', 'yml',
  'html', 'htm', 'css', 'xml', 'sh', 'ps1', 'bat', 'env', 'ini', 'conf',
]);

function classify(fileName: string): IconMeta {
  const ext = fileExtension(fileName);
  if (ext === 'md' || ext === 'markdown') {
    return { bg: 'bg-[var(--accent-soft)]', fg: 'text-[var(--accent)]', kind: 'md' };
  }
  if (ZIP_EXT.has(ext)) {
    return { bg: 'bg-[var(--warn-soft)]', fg: 'text-[var(--warn)]', kind: 'zip' };
  }
  if (ext === 'pdf') {
    return { bg: 'bg-[var(--danger-soft)]', fg: 'text-[var(--danger)]', kind: 'pdf' };
  }
  if (SHEET_EXT.has(ext)) {
    return { bg: 'bg-[var(--ok-soft)]', fg: 'text-[var(--ok)]', kind: 'sheet' };
  }
  if (WORD_EXT.has(ext) || IMAGE_EXT.has(ext)) {
    return {
      bg: 'bg-[var(--accent-soft)]',
      fg: 'text-[var(--accent)]',
      kind: WORD_EXT.has(ext) ? 'word' : 'image',
    };
  }
  if (VIDEO_EXT.has(ext)) {
    return { bg: 'bg-[var(--surface-subtle)]', fg: 'text-[var(--text)]', kind: 'video' };
  }
  if (AUDIO_EXT.has(ext)) {
    return { bg: 'bg-[var(--surface-subtle)]', fg: 'text-[var(--text)]', kind: 'audio' };
  }
  if (CODE_EXT.has(ext)) {
    return { bg: 'bg-[var(--surface-subtle)]', fg: 'text-[var(--text)]', kind: 'code' };
  }
  return { bg: 'bg-[var(--surface-subtle)]', fg: 'text-[var(--text-muted)]', kind: 'file' };
}

function Glyph({ kind, size }: { kind: IconMeta['kind']; size: number }) {
  const common = {
    width: size,
    height: size,
    viewBox: '0 0 24 24',
    fill: 'none',
    stroke: 'currentColor',
    strokeWidth: 1.75,
    strokeLinecap: 'round' as const,
    strokeLinejoin: 'round' as const,
    'aria-hidden': true,
  };
  switch (kind) {
    case 'md':
      return (
        <svg {...common}>
          <rect x="3" y="5" width="18" height="14" rx="2" />
          <path d="M6.5 15V9l2.5 3 2.5-3v6" />
          <path d="M16.5 9v6m-2-2 2 2 2-2" />
        </svg>
      );
    case 'zip':
      return (
        <svg {...common}>
          <rect x="4" y="4" width="16" height="16" rx="2" />
          <path d="M12 4v12" />
          <path d="M10.5 6.5h1.5m0 3h1.5m-3 3h1.5" />
          <rect x="10.2" y="15.5" width="3.6" height="2.8" rx="0.8" />
        </svg>
      );
    case 'pdf':
      return (
        <svg {...common}>
          <path d="M6 3.5h8l4 4v13a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1v-16a1 1 0 0 1 1-1Z" />
          <path d="M14 3.5v4h4" />
          <path d="M8.5 15.5h1.5a1.5 1.5 0 0 0 0-3H8.5v4.5" />
          <path d="M13.5 17v-4.5h2" />
        </svg>
      );
    case 'sheet':
      return (
        <svg {...common}>
          <rect x="3.5" y="4.5" width="17" height="15" rx="2" />
          <path d="M3.5 9.5h17M3.5 14.5h17M9.5 4.5v15" />
        </svg>
      );
    case 'word':
      return (
        <svg {...common}>
          <path d="M6 3.5h8l4 4v13a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1v-16a1 1 0 0 1 1-1Z" />
          <path d="M14 3.5v4h4" />
          <path d="M8.5 12h7M8.5 15.5h7M8.5 19h4" />
        </svg>
      );
    case 'image':
      return (
        <svg {...common}>
          <rect x="3.5" y="4.5" width="17" height="15" rx="2" />
          <circle cx="9" cy="10" r="1.5" />
          <path d="m20.5 15.5-4.5-4.5L7 19.5" />
        </svg>
      );
    case 'video':
      return (
        <svg {...common}>
          <rect x="3.5" y="5" width="17" height="14" rx="2" />
          <path d="m10 9.5 5 2.5-5 2.5v-5Z" fill="currentColor" stroke="none" />
        </svg>
      );
    case 'audio':
      return (
        <svg {...common}>
          <path d="M9 17.5V6.5l10-2v11" />
          <circle cx="7" cy="17.5" r="2.2" />
          <circle cx="17" cy="15.5" r="2.2" />
        </svg>
      );
    case 'code':
      return (
        <svg {...common}>
          <path d="m8.5 8.5-4 3.5 4 3.5" />
          <path d="m15.5 8.5 4 3.5-4 3.5" />
          <path d="m13.5 6.5-3 11" />
        </svg>
      );
    default:
      return (
        <svg {...common}>
          <path d="M6 3.5h8l4 4v13a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1v-16a1 1 0 0 1 1-1Z" />
          <path d="M14 3.5v4h4" />
        </svg>
      );
  }
}

export function FolderTypeIcon({ variant = 'inline' }: { variant?: 'inline' | 'tile' }) {
  if (variant === 'tile') {
    return (
      <span className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent-soft)] text-[var(--accent)]">
        <IconFolder size={20} />
      </span>
    );
  }
  return (
    <span className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent-soft)] text-[var(--accent)]">
      <IconFolder size={17} />
    </span>
  );
}

export function FileTypeIcon({
  fileName,
  variant = 'inline',
}: {
  fileName: string;
  variant?: 'inline' | 'tile';
}) {
  const meta = classify(fileName);
  if (variant === 'tile') {
    return (
      <span
        className={`inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-[var(--radius-sm)] ${meta.bg} ${meta.fg}`}
      >
        <Glyph kind={meta.kind} size={20} />
      </span>
    );
  }
  return (
    <span
      className={`inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--radius-sm)] ${meta.bg} ${meta.fg}`}
    >
      <Glyph kind={meta.kind} size={17} />
    </span>
  );
}
