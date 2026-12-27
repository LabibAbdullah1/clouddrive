import { useEffect, useMemo, useState } from 'react';
import { IconClose, IconCopy } from '../lib/icons';

// Compact pure-TypeScript QR Code generator (Byte mode, ECC Level L, Versions 1-10)
// so share links stay private and never hit third-party QR APIs.

const ECC_PER_BLOCK_L = [0, 7, 10, 15, 20, 26, 18, 20, 24, 30, 18];
const NUM_BLOCKS_L = [0, 1, 1, 1, 1, 1, 2, 2, 2, 2, 4];
const TOTAL_DATA_CW_L = [0, 19, 34, 55, 80, 108, 136, 156, 194, 232, 274];
const ALIGN_POS: number[][] = [
  [],
  [],
  [6, 18],
  [6, 22],
  [6, 26],
  [6, 30],
  [6, 34],
  [6, 22, 38],
  [6, 24, 42],
  [6, 26, 46],
  [6, 28, 50],
];

const GF_EXP = new Uint8Array(512);
const GF_LOG = new Uint8Array(256);
(() => {
  let x = 1;
  for (let i = 0; i < 255; i++) {
    GF_EXP[i] = x;
    GF_LOG[x] = i;
    x <<= 1;
    if (x & 0x100) x ^= 0x11d;
  }
  for (let i = 255; i < 512; i++) GF_EXP[i] = GF_EXP[i - 255];
})();

function gfMul(a: number, b: number): number {
  if (a === 0 || b === 0) return 0;
  return GF_EXP[GF_LOG[a] + GF_LOG[b]];
}

function rsGeneratorPoly(degree: number): Uint8Array {
  let poly = new Uint8Array([1]);
  for (let i = 0; i < degree; i++) {
    const next = new Uint8Array(poly.length + 1);
    for (let j = 0; j < poly.length; j++) {
      next[j] ^= poly[j];
      next[j + 1] ^= gfMul(poly[j], GF_EXP[i]);
    }
    poly = next;
  }
  return poly;
}

function rsEncode(data: Uint8Array, ecLen: number): Uint8Array {
  const gen = rsGeneratorPoly(ecLen);
  const msg = new Uint8Array(data.length + ecLen);
  msg.set(data);
  for (let i = 0; i < data.length; i++) {
    const coef = msg[i];
    if (coef !== 0) {
      for (let j = 0; j < gen.length; j++) {
        msg[i + j] ^= gfMul(gen[j], coef);
      }
    }
  }
  return msg.slice(data.length);
}

function pickVersion(byteLen: number): number {
  for (let v = 1; v <= 10; v++) {
    const countBits = v <= 9 ? 8 : 16;
    const capBits = TOTAL_DATA_CW_L[v] * 8;
    if (4 + countBits + byteLen * 8 <= capBits) return v;
  }
  return 0;
}

function encodeBits(bytes: Uint8Array, version: number): Uint8Array {
  const totalCW = TOTAL_DATA_CW_L[version];
  const bits: number[] = [];
  const push = (val: number, len: number) => {
    for (let i = len - 1; i >= 0; i--) bits.push((val >>> i) & 1);
  };
  push(0b0100, 4); // Byte mode
  push(bytes.length, version <= 9 ? 8 : 16);
  for (const b of bytes) push(b, 8);
  const term = Math.min(4, totalCW * 8 - bits.length);
  push(0, term);
  while (bits.length % 8 !== 0) bits.push(0);
  const out = new Uint8Array(totalCW);
  for (let i = 0; i < bits.length / 8; i++) {
    let v = 0;
    for (let j = 0; j < 8; j++) v = (v << 1) | bits[i * 8 + j];
    out[i] = v;
  }
  const pad = [0xec, 0x11];
  for (let i = bits.length / 8, p = 0; i < totalCW; i++, p++) {
    out[i] = pad[p & 1];
  }
  return out;
}

function interleave(data: Uint8Array, version: number): Uint8Array {
  const blocks = NUM_BLOCKS_L[version];
  const ecPer = ECC_PER_BLOCK_L[version];
  const baseLen = Math.floor(data.length / blocks);
  const extra = data.length % blocks;
  const dataBlocks: Uint8Array[] = [];
  const ecBlocks: Uint8Array[] = [];
  let offset = 0;
  for (let b = 0; b < blocks; b++) {
    const len = baseLen + (b >= blocks - extra ? 1 : 0);
    const slice = data.slice(offset, offset + len);
    offset += len;
    dataBlocks.push(slice);
    ecBlocks.push(rsEncode(slice, ecPer));
  }
  const out: number[] = [];
  const maxData = baseLen + (extra > 0 ? 1 : 0);
  for (let i = 0; i < maxData; i++) {
    for (let b = 0; b < blocks; b++) {
      if (i < dataBlocks[b].length) out.push(dataBlocks[b][i]);
    }
  }
  for (let i = 0; i < ecPer; i++) {
    for (let b = 0; b < blocks; b++) out.push(ecBlocks[b][i]);
  }
  return new Uint8Array(out);
}

function buildMatrix(text: string): boolean[][] | null {
  const bytes = new TextEncoder().encode(text);
  const version = pickVersion(bytes.length);
  if (version === 0) return null;
  const size = 17 + version * 4;
  const grid: (boolean | null)[][] = Array.from({ length: size }, () => Array<boolean | null>(size).fill(null));
  const reserved: boolean[][] = Array.from({ length: size }, () => Array<boolean>(size).fill(false));

  const setModule = (r: number, c: number, val: boolean, lock = true) => {
    if (r < 0 || c < 0 || r >= size || c >= size) return;
    grid[r][c] = val;
    if (lock) reserved[r][c] = true;
  };

  const placeFinder = (tr: number, tc: number) => {
    for (let r = -1; r <= 7; r++) {
      for (let c = -1; c <= 7; c++) {
        const inBox = r >= 0 && r <= 6 && c >= 0 && c <= 6;
        const dark =
          inBox &&
          (r === 0 || r === 6 || c === 0 || c === 6 || (r >= 2 && r <= 4 && c >= 2 && c <= 4));
        setModule(tr + r, tc + c, dark);
      }
    }
  };

  placeFinder(0, 0);
  placeFinder(0, size - 7);
  placeFinder(size - 7, 0);

  for (let i = 8; i < size - 8; i++) {
    setModule(6, i, i % 2 === 0);
    setModule(i, 6, i % 2 === 0);
  }

  const aligns = ALIGN_POS[version];
  for (const ar of aligns) {
    for (const ac of aligns) {
      if ((ar === 6 && ac === 6) || (ar === 6 && ac === size - 7) || (ar === size - 7 && ac === 6)) continue;
      for (let dr = -2; dr <= 2; dr++) {
        for (let dc = -2; dc <= 2; dc++) {
          const dark = Math.max(Math.abs(dr), Math.abs(dc)) !== 1;
          setModule(ar + dr, ac + dc, dark);
        }
      }
    }
  }

  // Reserve format info & dark module
  for (let i = 0; i <= 8; i++) {
    if (!reserved[8][i]) setModule(8, i, false);
    if (!reserved[i][8]) setModule(i, 8, false);
  }
  for (let i = 0; i < 8; i++) {
    if (!reserved[8][size - 1 - i]) setModule(8, size - 1 - i, false);
    if (!reserved[size - 1 - i][8]) setModule(size - 1 - i, 8, false);
  }
  setModule(size - 8, 8, true);

  // Reserve version info for v >= 7
  if (version >= 7) {
    const verBits = bchVersion(version);
    for (let i = 0; i < 18; i++) {
      const bit = ((verBits >>> i) & 1) === 1;
      const r = Math.floor(i / 3);
      const c = size - 11 + (i % 3);
      setModule(r, c, bit);
      setModule(c, r, bit);
    }
  }

  const cw = interleave(encodeBits(bytes, version), version);
  let bitIdx = 0;
  let upward = true;
  for (let col = size - 1; col >= 1; col -= 2) {
    if (col === 6) col--;
    for (let step = 0; step < size; step++) {
      const r = upward ? size - 1 - step : step;
      for (let dc = 0; dc < 2; dc++) {
        const c = col - dc;
        if (reserved[r][c]) continue;
        const rawBit =
          bitIdx < cw.length * 8 ? ((cw[bitIdx >>> 3] >>> (7 - (bitIdx & 7))) & 1) === 1 : false;
        bitIdx++;
        const masked = (r + c) % 2 === 0 ? !rawBit : rawBit; // Mask 0
        grid[r][c] = masked;
      }
    }
    upward = !upward;
  }

  // Format info for ECC L (01) + Mask 0 (000) -> 0x77c4 after BCH + XOR mask
  const fmt = bchFormat((0b01 << 3) | 0b000);
  for (let i = 0; i < 15; i++) {
    const bit = ((fmt >>> i) & 1) === 1;
    if (i < 6) setModule(i, 8, bit);
    else if (i < 8) setModule(i + 1, 8, bit);
    else setModule(size - 15 + i, 8, bit);

    if (i < 8) setModule(8, size - i - 1, bit);
    else if (i < 9) setModule(8, 15 - i, bit);
    else setModule(8, 14 - i, bit);
  }

  return grid.map((row) => row.map((v) => Boolean(v)));
}

function bchFormat(data5: number): number {
  let d = data5 << 10;
  const g = 0x537;
  for (let i = 4; i >= 0; i--) {
    if (d & (1 << (i + 10))) d ^= g << i;
  }
  return ((data5 << 10) | d) ^ 0x5412;
}

function bchVersion(ver: number): number {
  let d = ver << 12;
  const g = 0x1f25;
  for (let i = 5; i >= 0; i--) {
    if (d & (1 << (i + 12))) d ^= g << i;
  }
  return (ver << 12) | d;
}

export function QrCode({
  value,
  size = 168,
  className = '',
}: {
  value: string;
  size?: number;
  className?: string;
}) {
  const matrix = useMemo(() => buildMatrix(value), [value]);
  if (!matrix) return null;
  const n = matrix.length;
  const quiet = 4;
  const view = n + quiet * 2;
  const paths: string[] = [];
  for (let r = 0; r < n; r++) {
    for (let c = 0; c < n; c++) {
      if (matrix[r][c]) paths.push(`M${c + quiet},${r + quiet}h1v1h-1z`);
    }
  }
  return (
    <svg
      width={size}
      height={size}
      viewBox={`0 0 ${view} ${view}`}
      role="img"
      aria-label="QR Code link berbagi"
      className={`mx-auto block rounded-[var(--radius-sm)] border border-[var(--border)] bg-white ${className}`}
    >
      <rect width={view} height={view} fill="#ffffff" />
      <path d={paths.join('')} fill="#111827" />
    </svg>
  );
}

export function QrFullscreenModal({
  value,
  label,
  onClose,
}: {
  value: string;
  label: string;
  onClose: () => void;
}) {
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') {
        ev.stopPropagation();
        onClose();
      }
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [onClose]);

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={`QR Code ${label}`}
      className="safe-pb fixed inset-0 z-[70] flex h-dvh w-dvw flex-col items-center justify-between bg-white px-5 pt-6 pb-8 text-[#111827]"
    >
      <div className="flex w-full max-w-md flex-col items-center gap-2 text-center">
        <p className="m-0 line-clamp-2 w-full break-words text-base font-semibold text-[#111827]">
          {label}
        </p>
        <button
          type="button"
          onClick={async () => {
            await navigator.clipboard.writeText(value).catch(() => {});
            setCopied(true);
            setTimeout(() => setCopied(false), 1800);
          }}
          className="inline-flex min-h-[38px] items-center gap-1.5 rounded-full border border-[#d1d5db] bg-[#f9fafb] px-4 text-xs font-medium text-[#111827] hover:bg-[#f3f4f6]"
        >
          <IconCopy size={14} />
          <span>{copied ? 'Link disalin' : 'Salin link'}</span>
        </button>
      </div>

      <div className="flex w-full flex-col items-center justify-center gap-3">
        <QrCode
          value={value}
          size={420}
          className="h-auto w-full max-w-[min(84vw,62dvh,420px)] border-[#e5e7eb] shadow-sm"
        />
        <p className="m-0 text-center text-xs text-[#4b5563]">
          Scan QR dari kamera HP untuk membuka link ini.
        </p>
      </div>

      <div className="flex w-full justify-center">
        <button
          type="button"
          onClick={onClose}
          className="inline-flex min-h-[48px] min-w-[148px] items-center justify-center gap-2 rounded-full bg-[#111827] px-7 text-sm font-semibold text-white shadow-md hover:bg-[#1f2937] active:scale-95"
        >
          <IconClose size={18} />
          <span>Tutup</span>
        </button>
      </div>
    </div>
  );
}
