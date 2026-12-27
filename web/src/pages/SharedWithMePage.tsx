import { useCallback, useEffect, useState } from 'react';
import { fetchReceivedShares, removeReceivedShare } from '../lib/api';
import { formatDate } from '../lib/format';
import { IconFile, IconFolder, IconLock, IconRefresh, IconTrash } from '../lib/icons';
import type { ReceivedShareItem } from '../lib/types';
import { EmptyState, ErrorState, LoadingState } from '../components/StateViews';

export function SharedWithMePage() {
  const [items, setItems] = useState<ReceivedShareItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      setItems(await fetchReceivedShares());
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Gagal memuat daftar berbagi.');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div>
      <div className="mb-4 flex items-center justify-between gap-2">
        <div>
          <h1 className="m-0 text-xl font-semibold tracking-tight">Dibagikan ke saya</h1>
          <p className="mt-1 mb-0 text-sm text-[var(--text-muted)]">
            File dan folder dari akun lain yang pernah Anda buka atau simpan (otomatis hilang bila kedaluwarsa atau dicabut).
          </p>
        </div>
        <button type="button" className="btn px-3" onClick={() => void load()} aria-label="Muat ulang">
          <IconRefresh size={17} />
        </button>
      </div>

      {loading && <LoadingState message="Memuat item yang dibagikan ke Anda..." variant="cards" />}
      {!loading && error && <ErrorState message={error} onRetry={() => void load()} />}
      {!loading && !error && items.length === 0 && (
        <EmptyState
          title="Belum ada item yang dibagikan"
          description="Saat Anda membuka link berbagi dari pengguna lain sambil login, item tersebut otomatis tersimpan di sini."
        />
      )}

      {!loading && !error && items.length > 0 && (
        <div className="flex flex-col gap-3">
          {items.map((sh) => (
            <article
              key={sh.share_id}
              className="surface-card flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between"
            >
              <div className="flex min-w-0 flex-1 items-start gap-3">
                <span className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent-soft)] text-[var(--accent)]">
                  {sh.is_folder ? <IconFolder size={20} /> : <IconFile size={20} />}
                </span>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="m-0 break-all text-sm font-semibold text-[var(--text)]">
                      {sh.name || (sh.is_folder ? 'Folder bersama' : 'File bersama')}
                    </h2>
                    <span className="rounded border border-[var(--border)] bg-[var(--accent-soft)] px-2 py-0.5 text-xs font-medium text-[var(--accent)]">
                      {sh.permission === 'editor' ? 'Editor' : 'Viewer'}
                    </span>
                    {sh.has_password && (
                      <span className="inline-flex items-center gap-1 rounded border border-[var(--border)] bg-[var(--surface-subtle)] px-2 py-0.5 text-xs text-[var(--text-muted)]">
                        <IconLock size={12} />
                        Password
                      </span>
                    )}
                  </div>
                  <p className="mt-1 mb-0 text-xs text-[var(--text-muted)]">
                    Dari: <strong className="text-[var(--text)]">{sh.owner_username}</strong> · Kedaluwarsa:{' '}
                    {sh.expires_at ? formatDate(sh.expires_at) : 'Tanpa batas waktu'}
                  </p>
                </div>
              </div>

              <div className="flex flex-wrap gap-2">
                <a href={sh.share_path} className="btn btn-primary min-h-[38px] text-xs no-underline">
                  Buka
                </a>
                <button
                  type="button"
                  className="btn btn-danger min-h-[38px] px-3 text-xs"
                  aria-label={`Hapus ${sh.name} dari daftar`}
                  title="Hapus dari daftar"
                  onClick={async () => {
                    await removeReceivedShare(sh.share_id);
                    await load();
                  }}
                >
                  <IconTrash size={15} />
                </button>
              </div>
            </article>
          ))}
        </div>
      )}
    </div>
  );
}
