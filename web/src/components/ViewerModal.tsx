import { useEffect, useMemo, useRef, useState } from 'react';
import {
  extractZipFile,
  fetchXlsxPreview,
  fetchZipPreview,
  type ZipEntryItem,
} from '../lib/api';
import { baseName, fileExtension, formatBytes, previewKind } from '../lib/format';
import { IconChevronRight, IconDownload, IconMaximize } from '../lib/icons';
import type { FileItem } from '../lib/types';
import { MediaLightbox } from './MediaLightbox';
import { ConfirmModal, ModalFrame } from './Modals';

function parseCSV(raw: string): string[][] {
  const rows: string[][] = [];
  let curRow: string[] = [];
  let cur = '';
  let inQuotes = false;
  for (let i = 0; i < raw.length; i++) {
    const ch = raw[i];
    if (inQuotes) {
      if (ch === '"' && raw[i + 1] === '"') {
        cur += '"';
        i++;
      } else if (ch === '"') {
        inQuotes = false;
      } else {
        cur += ch;
      }
    } else if (ch === '"') {
      inQuotes = true;
    } else if (ch === ',') {
      curRow.push(cur);
      cur = '';
    } else if (ch === '\n' || ch === '\r') {
      if (ch === '\r' && raw[i + 1] === '\n') i++;
      curRow.push(cur);
      if (curRow.some((c) => c !== '')) rows.push(curRow);
      curRow = [];
      cur = '';
    } else {
      cur += ch;
    }
  }
  if (cur !== '' || curRow.length > 0) {
    curRow.push(cur);
    rows.push(curRow);
  }
  return rows.slice(0, 200);
}

function MarkdownPreview({ text }: { text: string }) {
  const blocks = useMemo(() => text.split(/\r?\n/), [text]);
  return (
    <div className="max-h-[62dvh] overflow-y-auto rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface-subtle)] p-4 text-sm leading-relaxed">
      {blocks.map((line, i) => {
        if (line.startsWith('### ')) {
          return <h3 key={i} className="mt-4 mb-1 text-base font-semibold">{line.slice(4)}</h3>;
        }
        if (line.startsWith('## ')) {
          return <h2 key={i} className="mt-4 mb-1.5 text-lg font-semibold">{line.slice(3)}</h2>;
        }
        if (line.startsWith('# ')) {
          return <h1 key={i} className="mt-2 mb-2 text-xl font-bold">{line.slice(2)}</h1>;
        }
        if (line.startsWith('- ') || line.startsWith('* ')) {
          return <li key={i} className="ml-5 list-disc">{line.slice(2)}</li>;
        }
        if (line.trim() === '') {
          return <div key={i} className="h-2" />;
        }
        return <p key={i} className="my-1 whitespace-pre-wrap">{line}</p>;
      })}
    </div>
  );
}

export function ViewerModal({
  file,
  canEdit,
  galleryLabel,
  onPrev,
  onNext,
  loadBlobUrl,
  loadText,
  loadDocxText,
  onSaveText,
  onExtracted,
  onDownload,
  onClose,
}: {
  file: FileItem;
  canEdit: boolean;
  galleryLabel?: string;
  onPrev?: () => void;
  onNext?: () => void;
  loadBlobUrl: (file: FileItem) => Promise<string>;
  loadText: (file: FileItem) => Promise<string>;
  loadDocxText: (file: FileItem) => Promise<string>;
  onSaveText?: (file: FileItem, content: string) => Promise<void>;
  onExtracted?: () => Promise<void>;
  onDownload: (file: FileItem) => void;
  onClose: () => void;
}) {
  const kind = previewKind(file.rel_path);
  const ext = fileExtension(file.rel_path);
  const isMD = ext === 'md';
  const isCSV = ext === 'csv';
  const title = baseName(file.rel_path);

  const [tab, setTab] = useState<'edit' | 'preview'>(isMD || isCSV ? 'preview' : 'edit');
  const [loading, setLoading] = useState(kind !== 'binary');
  const [error, setError] = useState('');
  const [blobUrl, setBlobUrl] = useState('');
  const [blobKind, setBlobKind] = useState<ReturnType<typeof previewKind> | null>(null);
  const activeBlobRef = useRef('');
  const [mediaBuffering, setMediaBuffering] = useState(false);
  const [lightboxOpen, setLightboxOpen] = useState(false);
  const [confirmSaveOpen, setConfirmSaveOpen] = useState(false);
  const [text, setText] = useState('');
  const [initialText, setInitialText] = useState('');
  const [saving, setSaving] = useState(false);
  const dirty = text !== initialText;
  const [saveNotice, setSaveNotice] = useState('');
  const [zipEntries, setZipEntries] = useState<ZipEntryItem[]>([]);
  const [zipTotal, setZipTotal] = useState(0);
  const [extracting, setExtracting] = useState(false);
  const [xlsxRows, setXlsxRows] = useState<string[][]>([]);
  const [xlsxSheet, setXlsxSheet] = useState('');

  const csvRows = useMemo(() => (isCSV ? parseCSV(text) : []), [isCSV, text]);

  // Revoke any active object URL only when the viewer modal unmounts.
  useEffect(() => {
    return () => {
      if (activeBlobRef.current.startsWith('blob:')) {
        URL.revokeObjectURL(activeBlobRef.current);
        activeBlobRef.current = '';
      }
    };
  }, []);

  useEffect(() => {
    let active = true;
    let createdUrl = '';

    async function load() {
      if (kind === 'binary') {
        setLoading(false);
        return;
      }
      setLoading(true);
      setError('');
      try {
        if (kind === 'text') {
          const content = await loadText(file);
          if (active) {
            setText(content);
            setInitialText(content);
          }
        } else if (kind === 'docx') {
          const content = await loadDocxText(file);
          if (active) {
            setText(content);
            setInitialText(content);
          }
        } else if (kind === 'zip') {
          const res = await fetchZipPreview(file.file_id);
          if (active) {
            setZipEntries(res.entries || []);
            setZipTotal(res.total || 0);
          }
        } else if (kind === 'xlsx') {
          const res = await fetchXlsxPreview(file.file_id);
          if (active) {
            setXlsxSheet(res.sheet_name || 'Sheet1');
            setXlsxRows(res.rows || []);
          }
        } else {
          createdUrl = await loadBlobUrl(file);
          if (active) {
            const prev = activeBlobRef.current;
            activeBlobRef.current = createdUrl;
            setBlobUrl(createdUrl);
            setBlobKind(kind);
            if (prev && prev !== createdUrl && prev.startsWith('blob:')) {
              URL.revokeObjectURL(prev);
            }
          } else if (createdUrl.startsWith('blob:')) {
            URL.revokeObjectURL(createdUrl);
          }
        }
      } catch (err) {
        if (active) setError(err instanceof Error ? err.message : 'Gagal membuka file.');
      } finally {
        if (active) setLoading(false);
      }
    }

    void load();
    return () => {
      active = false;
    };
    // Depend only on file_id/rel_path/kind so saving text doesn't trigger a stale re-fetch.
  }, [file.file_id, file.rel_path, kind]);

  const requestSave = () => {
    if (!canEdit || !onSaveText || saving || !dirty) return;
    setConfirmSaveOpen(true);
  };

  const handleSave = async () => {
    if (!canEdit || !onSaveText || saving || !dirty) return;
    setConfirmSaveOpen(false);
    setSaving(true);
    setError('');
    setSaveNotice('');
    try {
      await onSaveText(file, text);
      setInitialText(text);
      setSaveNotice('Tersimpan.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Gagal menyimpan file.');
    } finally {
      setSaving(false);
    }
  };

  useEffect(() => {
    if (kind !== 'text' || !canEdit || !onSaveText) return;
    const onKey = (ev: KeyboardEvent) => {
      if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === 's') {
        ev.preventDefault();
        requestSave();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });

  useEffect(() => {
    if ((kind !== 'image' && kind !== 'video') || (!onPrev && !onNext)) return;
    const onKey = (ev: KeyboardEvent) => {
      const tag = (ev.target as HTMLElement | null)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      if (ev.key === 'ArrowLeft' && onPrev) {
        ev.preventDefault();
        onPrev();
      } else if (ev.key === 'ArrowRight' && onNext) {
        ev.preventDefault();
        onNext();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [kind, onPrev, onNext]);

  const subtitle = `${formatBytes(file.size_bytes)}${
    kind === 'docx' || kind === 'xlsx' ? ' · Preview baca saja' : ''
  }`;
  const showSaveBtn = kind === 'text' && canEdit && onSaveText;
  const showFullscreenBtn = (kind === 'image' || kind === 'video') && Boolean(blobUrl);
  const showTabs = isMD || isCSV;

  return (
    <ModalFrame title={title} subtitle={subtitle} onClose={onClose} wide>
      <div className="mb-3 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        {showTabs && (
          <div className="flex flex-nowrap gap-1 overflow-x-auto rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--surface-subtle)] p-1">
            {(isMD || isCSV) && (
              <>
                <button
                  type="button"
                  className={`shrink-0 flex-1 rounded-[4px] px-3 py-2 text-xs font-medium transition-colors sm:flex-none sm:py-1.5 ${
                    tab === 'preview'
                      ? 'bg-[var(--surface)] text-[var(--accent)] shadow-xs'
                      : 'text-[var(--text-muted)] hover:text-[var(--text)]'
                  }`}
                  onClick={() => setTab('preview')}
                >
                  {isCSV ? 'Tabel' : 'Preview'}
                </button>
                <button
                  type="button"
                  className={`shrink-0 flex-1 rounded-[4px] px-3 py-2 text-xs font-medium transition-colors sm:flex-none sm:py-1.5 ${
                    tab === 'edit'
                      ? 'bg-[var(--surface)] text-[var(--accent)] shadow-xs'
                      : 'text-[var(--text-muted)] hover:text-[var(--text)]'
                  }`}
                  onClick={() => setTab('edit')}
                >
                  Edit
                </button>
              </>
            )}
          </div>
        )}
        <div className="flex items-center gap-2 sm:shrink-0">
          {showSaveBtn && (
            <button
              type="button"
              className="btn btn-primary min-h-[42px] flex-1 px-3 text-xs sm:min-h-[34px] sm:flex-none"
              disabled={saving || loading || !dirty}
              onClick={requestSave}
            >
              {saving ? 'Menyimpan...' : dirty ? 'Simpan perubahan' : 'Simpan'}
            </button>
          )}
          {showFullscreenBtn && (
            <button
              type="button"
              className="btn min-h-[42px] px-3 text-xs sm:min-h-[34px]"
              onClick={() => setLightboxOpen(true)}
            >
              <IconMaximize size={15} />
              <span>Layar penuh</span>
            </button>
          )}
          <button
            type="button"
            className={`btn min-h-[42px] px-3 text-xs sm:min-h-[34px] ${showSaveBtn || showFullscreenBtn ? '' : 'w-full sm:w-auto'}`}
            onClick={() => onDownload(file)}
          >
            <IconDownload size={15} />
            <span>Download</span>
          </button>
        </div>
      </div>

      {saveNotice && (
        <p className="mb-2 mt-0 text-xs font-medium text-[var(--ok)]" role="status">
          {saveNotice}
        </p>
      )}
      {error && (
        <p className="mb-2 mt-0 text-xs font-medium text-[var(--danger)]" role="alert">
          {error}
        </p>
      )}

      {loading && kind !== 'image' && kind !== 'video' && (
        <div className="py-16 text-center text-sm text-[var(--text-muted)]" role="status">
          Memuat isi file...
        </div>
      )}

      {!loading && !error && kind === 'binary' && (
        <div className="py-12 text-center">
          <p className="m-0 text-sm text-[var(--text-muted)]">
            Format file ini tidak mendukung preview di browser.
          </p>
          <button type="button" className="btn btn-primary mt-4" onClick={() => onDownload(file)}>
            <IconDownload size={16} />
            <span>Download file</span>
          </button>
        </div>
      )}

      {!error && kind === 'image' && (
        <div className="flex flex-col gap-2">
          <button
            type="button"
            onClick={() => { if (blobUrl && blobKind === 'image') setLightboxOpen(true); }}
            aria-label="Buka gambar layar penuh"
            className="relative flex min-h-[260px] cursor-zoom-in items-center justify-center overflow-hidden rounded-[var(--radius-md)] border border-[var(--border)] bg-black/95 p-2"
          >
            {blobUrl && blobKind === 'image' && (
              <img
                src={blobUrl}
                alt={title}
                className={`max-h-[64dvh] w-auto max-w-full object-contain transition-opacity duration-150 ${
                  loading ? 'opacity-40' : 'opacity-100'
                }`}
              />
            )}
            {loading && (
              <div role="status" className="pointer-events-none absolute inset-0 flex items-center justify-center">
                <span className="inline-flex items-center gap-2 rounded-full bg-black/75 px-3 py-1.5 text-xs font-medium text-white">
                  <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-white/30 border-t-white" />
                  Memuat...
                </span>
              </div>
            )}
          </button>
          {(onPrev || onNext) && (
            <div className="flex items-center justify-between gap-2">
              <button
                type="button"
                className="btn min-h-[44px] px-3 text-xs sm:min-h-[38px]"
                onClick={onPrev}
                disabled={!onPrev}
              >
                <IconChevronRight size={15} className="rotate-180" />
                <span>Sebelumnya</span>
              </button>
              {galleryLabel && (
                <span className="tabular-nums text-xs text-[var(--text-muted)]">{galleryLabel}</span>
              )}
              <button
                type="button"
                className="btn min-h-[44px] px-3 text-xs sm:min-h-[38px]"
                onClick={onNext}
                disabled={!onNext}
              >
                <span>Berikutnya</span>
                <IconChevronRight size={15} />
              </button>
            </div>
          )}
        </div>
      )}

      {!loading && !error && kind === 'pdf' && blobUrl && (
        <iframe src={blobUrl} title={title} className="h-[68dvh] w-full rounded-[var(--radius-md)] border border-[var(--border)]" />
      )}

      {!error && kind === 'video' && (
        <div className="flex flex-col gap-2">
          <div className="relative flex min-h-[260px] items-center justify-center overflow-hidden rounded-[var(--radius-md)] bg-black">
            {blobUrl && blobKind === 'video' && (
              <video
                src={blobUrl}
                controls
                playsInline
                preload="metadata"
                onWaiting={() => setMediaBuffering(true)}
                onCanPlay={() => setMediaBuffering(false)}
                onPlaying={() => setMediaBuffering(false)}
                className={`max-h-[68dvh] w-full bg-black transition-opacity duration-150 ${
                  loading ? 'opacity-40' : 'opacity-100'
                }`}
              />
            )}
            {(loading || mediaBuffering) && (
              <div className="pointer-events-none absolute top-3 right-3 rounded-[var(--radius-sm)] bg-black/75 px-2.5 py-1 text-xs font-medium text-white">
                {loading ? 'Memuat...' : 'Memuat buffer...'}
              </div>
            )}
          </div>
          {(onPrev || onNext) && (
            <div className="flex items-center justify-between gap-2">
              <button
                type="button"
                className="btn min-h-[44px] px-3 text-xs sm:min-h-[38px]"
                onClick={onPrev}
                disabled={!onPrev}
              >
                <IconChevronRight size={15} className="rotate-180" />
                <span>Sebelumnya</span>
              </button>
              {galleryLabel && (
                <span className="tabular-nums text-xs text-[var(--text-muted)]">{galleryLabel}</span>
              )}
              <button
                type="button"
                className="btn min-h-[44px] px-3 text-xs sm:min-h-[38px]"
                onClick={onNext}
                disabled={!onNext}
              >
                <span>Berikutnya</span>
                <IconChevronRight size={15} />
              </button>
            </div>
          )}
        </div>
      )}

      {!loading && !error && kind === 'audio' && blobUrl && (
        <div className="py-8">
          <audio src={blobUrl} controls preload="metadata" className="w-full" />
        </div>
      )}

      {!loading && !error && kind === 'docx' && (
        <div className="max-h-[65dvh] overflow-y-auto whitespace-pre-wrap rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface-subtle)] p-4 text-sm leading-relaxed">
          {text || 'Dokumen tidak berisi teks yang dapat dibaca.'}
        </div>
      )}

      {!loading && !error && kind === 'xlsx' && (
        <div className="flex flex-col gap-2">
          <div className="text-xs text-[var(--text-muted)]">
            {xlsxSheet || 'Sheet1'} · {xlsxRows.length} baris (preview baca saja)
          </div>
          <div className="max-h-[62dvh] overflow-auto rounded-[var(--radius-md)] border border-[var(--border)]">
            {xlsxRows.length === 0 ? (
              <p className="m-0 p-4 text-sm text-[var(--text-muted)]">Spreadsheet kosong atau tidak terbaca.</p>
            ) : (
              <table className="w-full border-collapse text-left text-xs">
                <tbody>
                  {xlsxRows.map((row, ri) => (
                    <tr key={ri} className={ri === 0 ? 'bg-[var(--surface-subtle)] font-semibold' : 'border-t border-[var(--border)]'}>
                      {row.map((cell, ci) => (
                        <td key={ci} className="whitespace-nowrap px-3 py-2">{cell}</td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </div>
      )}

      {!loading && !error && kind === 'zip' && (
        <div className="flex flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-xs text-[var(--text-muted)]">
              {zipTotal} item di dalam arsip{zipTotal > zipEntries.length ? ` (menampilkan ${zipEntries.length} pertama)` : ''}
            </span>
            {canEdit && onExtracted && (
              <button
                type="button"
                className="btn btn-primary min-h-[44px] px-3 text-xs sm:min-h-[36px]"
                disabled={extracting}
                onClick={async () => {
                  setExtracting(true);
                  setError('');
                  setSaveNotice('');
                  try {
                    const res = await extractZipFile(file.file_id);
                    setSaveNotice(`Berhasil mengekstrak ${res.extracted} file.`);
                    await onExtracted();
                  } catch (err) {
                    setError(err instanceof Error ? err.message : 'Gagal mengekstrak arsip ZIP.');
                  } finally {
                    setExtracting(false);
                  }
                }}
              >
                {extracting ? 'Mengekstrak...' : 'Ekstrak ke folder ini'}
              </button>
            )}
          </div>
          <div className="max-h-[58dvh] overflow-auto rounded-[var(--radius-md)] border border-[var(--border)]">
            {zipEntries.length === 0 ? (
              <p className="m-0 p-4 text-sm text-[var(--text-muted)]">Arsip ZIP kosong.</p>
            ) : (
              <table className="w-full border-collapse text-left text-xs">
                <thead>
                  <tr className="border-b border-[var(--border)] bg-[var(--surface-subtle)] text-[var(--text-muted)]">
                    <th className="px-3 py-2">Nama</th>
                    <th className="w-24 px-3 py-2 text-right">Ukuran</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--border)]">
                  {zipEntries.map((ent) => (
                    <tr key={ent.name}>
                      <td className="break-all px-3 py-2 font-mono text-[12px]">{ent.name}</td>
                      <td className="whitespace-nowrap px-3 py-2 text-right text-[var(--text-muted)]">
                        {ent.is_dir ? 'Folder' : formatBytes(ent.size_bytes)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </div>
      )}

      {tab === 'preview' && !loading && !error && isMD && <MarkdownPreview text={text} />}

      {tab === 'preview' && !loading && !error && isCSV && (
        <div className="max-h-[62dvh] overflow-auto rounded-[var(--radius-md)] border border-[var(--border)]">
          <table className="w-full border-collapse text-left text-xs">
            <tbody>
              {csvRows.map((row, ri) => (
                <tr key={ri} className={ri === 0 ? 'bg-[var(--surface-subtle)] font-semibold' : 'border-t border-[var(--border)]'}>
                  {row.map((cell, ci) => (
                    <td key={ci} className="whitespace-nowrap px-3 py-2">{cell}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {(tab === 'edit' || (!isMD && !isCSV)) && !loading && !error && kind === 'text' && (
        <textarea
          value={text}
          readOnly={!canEdit || !onSaveText}
          onChange={(ev) => {
            setText(ev.target.value);
            setSaveNotice('');
          }}
          spellCheck={false}
          aria-label={`Isi file ${title}`}
          className="mono h-[62dvh] w-full resize-y rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface-subtle)] p-3 text-[13px] leading-relaxed text-[var(--text)]"
        />
      )}

      {confirmSaveOpen && (
        <ConfirmModal
          title="Simpan perubahan file?"
          message={`Isi file "${title}" akan diperbarui dengan perubahan terbaru Anda. Perubahan ini akan menimpa isi sebelumnya.`}
          confirmLabel="Ya, simpan"
          busy={saving}
          onClose={() => setConfirmSaveOpen(false)}
          onConfirm={() => void handleSave()}
        />
      )}

      {lightboxOpen && (kind === 'image' || kind === 'video') && (
        <MediaLightbox
          kind={kind}
          src={blobKind === kind ? blobUrl : ''}
          title={title}
          loading={loading || blobKind !== kind || !blobUrl}
          galleryLabel={galleryLabel}
          onPrev={onPrev}
          onNext={onNext}
          onDownload={() => onDownload(file)}
          onClose={() => setLightboxOpen(false)}
        />
      )}
    </ModalFrame>
  );
}
