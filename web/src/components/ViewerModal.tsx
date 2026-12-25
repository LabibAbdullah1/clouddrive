import { useEffect, useState } from 'react';
import { baseName, formatBytes, previewKind } from '../lib/format';
import { IconDownload } from '../lib/icons';
import type { FileItem } from '../lib/types';
import { ModalFrame } from './Modals';

export function ViewerModal({
  file,
  canEdit,
  loadBlobUrl,
  loadText,
  loadDocxText,
  onSaveText,
  onDownload,
  onClose,
}: {
  file: FileItem;
  canEdit: boolean;
  loadBlobUrl: (file: FileItem) => Promise<string>;
  loadText: (file: FileItem) => Promise<string>;
  loadDocxText: (file: FileItem) => Promise<string>;
  onSaveText?: (file: FileItem, content: string) => Promise<void>;
  onDownload: (file: FileItem) => void;
  onClose: () => void;
}) {
  const kind = previewKind(file.rel_path);
  const title = baseName(file.rel_path);

  const [loading, setLoading] = useState(kind !== 'binary');
  const [error, setError] = useState('');
  const [blobUrl, setBlobUrl] = useState('');
  const [text, setText] = useState('');
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saveNotice, setSaveNotice] = useState('');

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
          if (active) setText(content);
        } else if (kind === 'docx') {
          const content = await loadDocxText(file);
          if (active) setText(content);
        } else {
          createdUrl = await loadBlobUrl(file);
          if (active) setBlobUrl(createdUrl);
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
      if (createdUrl.startsWith('blob:')) URL.revokeObjectURL(createdUrl);
    };
  }, [file.file_id, file.rel_path, kind]);

  const handleSave = async () => {
    if (!canEdit || !onSaveText || saving) return;
    setSaving(true);
    setError('');
    setSaveNotice('');
    try {
      await onSaveText(file, text);
      setDirty(false);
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
        void handleSave();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });

  return (
    <ModalFrame title={title} onClose={onClose} wide>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--text-muted)]">
        <span>
          {formatBytes(file.size_bytes)} · v{file.version}
          {kind === 'docx' ? ' · Preview baca saja' : ''}
        </span>
        <div className="flex flex-wrap items-center gap-2">
          {kind === 'text' && canEdit && onSaveText && (
            <button
              type="button"
              className="btn btn-primary min-h-[34px] px-3 text-xs"
              disabled={saving || loading}
              onClick={() => void handleSave()}
            >
              {saving ? 'Menyimpan...' : dirty ? 'Simpan perubahan' : 'Simpan'}
            </button>
          )}
          <button
            type="button"
            className="btn min-h-[34px] px-3 text-xs"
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

      {loading && (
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

      {!loading && !error && kind === 'image' && blobUrl && (
        <div className="flex justify-center rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface-subtle)] p-2">
          <img
            src={blobUrl}
            alt={title}
            className="max-h-[68dvh] w-auto max-w-full object-contain"
          />
        </div>
      )}

      {!loading && !error && kind === 'pdf' && blobUrl && (
        <iframe
          src={blobUrl}
          title={title}
          className="h-[68dvh] w-full rounded-[var(--radius-md)] border border-[var(--border)]"
        />
      )}

      {!loading && !error && kind === 'video' && blobUrl && (
        <video
          src={blobUrl}
          controls
          className="max-h-[68dvh] w-full rounded-[var(--radius-md)] bg-black"
        />
      )}

      {!loading && !error && kind === 'audio' && blobUrl && (
        <div className="py-8">
          <audio src={blobUrl} controls className="w-full" />
        </div>
      )}

      {!loading && !error && kind === 'docx' && (
        <div className="max-h-[65dvh] overflow-y-auto whitespace-pre-wrap rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface-subtle)] p-4 text-sm leading-relaxed">
          {text || 'Dokumen tidak berisi teks yang dapat dibaca.'}
        </div>
      )}

      {!loading && !error && kind === 'text' && (
        <textarea
          value={text}
          readOnly={!canEdit || !onSaveText}
          onChange={(ev) => {
            setText(ev.target.value);
            setDirty(true);
            setSaveNotice('');
          }}
          spellCheck={false}
          aria-label={`Isi file ${title}`}
          className="mono h-[62dvh] w-full resize-y rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface-subtle)] p-3 text-[13px] leading-relaxed text-[var(--text)]"
        />
      )}
    </ModalFrame>
  );
}
