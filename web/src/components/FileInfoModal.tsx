import { useEffect, useState } from 'react';
import { addFileComment, deleteFileComment, fetchFileComments, type FileCommentItem } from '../lib/api';
import { baseName, formatBytes, formatDate } from '../lib/format';
import { IconTrash } from '../lib/icons';
import type { FileItem } from '../lib/types';
import { ModalFrame } from './Modals';

export function FileInfoModal({
  file,
  canEdit,
  onClose,
}: {
  file: FileItem;
  canEdit: boolean;
  onClose: () => void;
}) {
  const title = baseName(file.rel_path);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [existingComments, setExistingComments] = useState<FileCommentItem[]>([]);
  const [draft, setDraft] = useState('');

  const latestNote = existingComments.length > 0 ? existingComments[existingComments.length - 1] : null;
  const dirty = draft.trim() !== (latestNote?.body.trim() || '');

  useEffect(() => {
    let active = true;
    setLoading(true);
    setError('');
    setNotice('');
    fetchFileComments(file.file_id)
      .then((list) => {
        if (!active) return;
        setExistingComments(list);
        const latest = list.length > 0 ? list[list.length - 1] : null;
        setDraft(latest?.body || '');
      })
      .catch(() => {
        if (active) setExistingComments([]);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [file.file_id]);

  const handleSaveNote = async (ev: React.FormEvent) => {
    ev.preventDefault();
    const clean = draft.trim();
    if (!clean || busy) return;
    setBusy(true);
    setError('');
    setNotice('');
    try {
      for (const old of existingComments) {
        await deleteFileComment(file.file_id, old.comment_id).catch(() => {});
      }
      const created = await addFileComment(file.file_id, clean);
      setExistingComments([created]);
      setDraft(created.body);
      setNotice('Catatan disimpan.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Gagal menyimpan catatan.');
    } finally {
      setBusy(false);
    }
  };

  const handleDeleteNote = async () => {
    if (existingComments.length === 0 || busy) return;
    setBusy(true);
    setError('');
    setNotice('');
    try {
      for (const old of existingComments) {
        await deleteFileComment(file.file_id, old.comment_id);
      }
      setExistingComments([]);
      setDraft('');
      setNotice('Catatan dihapus.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Gagal menghapus catatan.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <ModalFrame title="Info file" subtitle={title} onClose={onClose}>
      <dl className="m-0 grid grid-cols-1 gap-2 rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface-subtle)] p-3.5 text-sm sm:grid-cols-[130px_1fr]">
        <dt className="text-xs font-medium text-[var(--text-muted)]">Nama</dt>
        <dd className="m-0 break-words font-medium text-[var(--text)]">{title}</dd>

        <dt className="text-xs font-medium text-[var(--text-muted)]">Lokasi</dt>
        <dd className="m-0 break-all font-mono text-xs text-[var(--text)]">{file.rel_path}</dd>

        <dt className="text-xs font-medium text-[var(--text-muted)]">Ukuran</dt>
        <dd className="m-0 tabular-nums text-[var(--text)]">{formatBytes(file.size_bytes)}</dd>

        <dt className="text-xs font-medium text-[var(--text-muted)]">Diperbarui</dt>
        <dd className="m-0 text-[var(--text)]">{file.updated_at ? formatDate(file.updated_at) : '-'}</dd>
      </dl>

      <form onSubmit={(ev) => void handleSaveNote(ev)} className="mt-4 flex flex-col gap-2">
        <div className="flex items-center justify-between gap-2">
          <label htmlFor="single-file-note" className="text-xs font-semibold text-[var(--text)]">
            Catatan file
          </label>
          {latestNote && (
            <span className="text-[11px] text-[var(--text-muted)]">
              {latestNote.username} · {formatDate(latestNote.created_at)}
            </span>
          )}
        </div>

        <textarea
          id="single-file-note"
          rows={3}
          maxLength={1000}
          value={draft}
          readOnly={!canEdit || loading}
          disabled={loading || busy}
          onChange={(ev) => {
            setDraft(ev.target.value);
            setNotice('');
          }}
          placeholder={loading ? 'Memuat catatan...' : 'Tambahkan satu catatan singkat untuk file ini'}
          className="input h-auto min-h-[84px] resize-y py-2 text-sm leading-relaxed"
        />

        {notice && (
          <p className="m-0 text-xs font-medium text-[var(--ok)]" role="status">
            {notice}
          </p>
        )}
        {error && (
          <p className="m-0 text-xs font-medium text-[var(--danger)]" role="alert">
            {error}
          </p>
        )}

        <div className="mt-1 flex flex-wrap items-center justify-between gap-2">
          {canEdit && latestNote ? (
            <button
              type="button"
              className="btn btn-danger min-h-[38px] px-3 text-xs"
              disabled={busy || loading}
              onClick={() => void handleDeleteNote()}
            >
              <IconTrash size={14} />
              <span>Hapus catatan</span>
            </button>
          ) : (
            <span />
          )}

          <div className="flex gap-2">
            <button type="button" className="btn min-h-[38px] px-3 text-xs" onClick={onClose}>
              Tutup
            </button>
            {canEdit && (
              <button
                type="submit"
                className="btn btn-primary min-h-[38px] px-3 text-xs"
                disabled={busy || loading || !draft.trim() || !dirty}
              >
                {busy ? 'Menyimpan...' : latestNote ? 'Simpan perubahan' : 'Simpan catatan'}
              </button>
            )}
          </div>
        </div>
      </form>
    </ModalFrame>
  );
}
