import { useState } from 'react';
import { emptyTrash, purgeFile, restoreFile } from '../lib/api';
import { formatBytes, formatDate } from '../lib/format';
import { IconRefresh, IconRestore, IconTrash } from '../lib/icons';
import type { TrashItem } from '../lib/types';
import { ConfirmModal } from '../components/Modals';
import { EmptyState, ErrorState, LoadingState } from '../components/StateViews';

export function TrashPage({
  items,
  loading,
  error,
  onRefresh,
}: {
  items: TrashItem[];
  loading: boolean;
  error: string;
  onRefresh: () => Promise<void>;
}) {
  const [purging, setPurging] = useState<TrashItem | null>(null);
  const [emptying, setEmptying] = useState(false);
  const [busyId, setBusyId] = useState('');

  return (
    <div>
      <div className="mb-4 flex items-center justify-between gap-2">
        <div>
          <h1 className="m-0 text-xl font-semibold tracking-tight">Sampah</h1>
          <p className="mt-1 mb-0 text-sm text-[var(--text-muted)]">
            File yang dihapus disimpan sementara sebelum dibersihkan permanen.
          </p>
        </div>
        <div className="flex gap-2">
          {items.length > 0 && (
            <button
              type="button"
              className="btn btn-danger min-h-[38px] text-xs"
              disabled={busyId === '__all__'}
              onClick={() => setEmptying(true)}
            >
              <IconTrash size={15} />
              <span>Kosongkan Sampah</span>
            </button>
          )}
          <button
            type="button"
            className="btn px-3"
            onClick={() => void onRefresh()}
            aria-label="Muat ulang daftar sampah"
          >
            <IconRefresh size={17} />
          </button>
        </div>
      </div>

      {loading && <LoadingState message="Memuat daftar sampah..." />}
      {!loading && error && <ErrorState message={error} onRetry={() => void onRefresh()} />}
      {!loading && !error && items.length === 0 && (
        <EmptyState
          title="Sampah kosong"
          description="File yang Anda hapus dari File saya akan muncul di sini sebelum dihapus permanen."
        />
      )}

      {!loading && !error && items.length > 0 && (
        <div className="surface-card divide-y divide-[var(--border)] overflow-hidden">
          {items.map((item) => (
            <div
              key={item.file_id}
              className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between"
            >
              <div className="min-w-0 flex-1">
                <p className="m-0 break-all text-sm font-medium text-[var(--text)]">
                  {item.rel_path}
                </p>
                <p className="mt-0.5 mb-0 text-xs text-[var(--text-muted)]">
                  {formatBytes(item.size_bytes)} · Dihapus {formatDate(item.deleted_at)}
                </p>
              </div>
              <div className="flex gap-2">
                <button
                  type="button"
                  className="btn min-h-[38px] text-xs"
                  disabled={busyId === item.file_id}
                  onClick={async () => {
                    setBusyId(item.file_id);
                    try {
                      await restoreFile(item.file_id);
                      await onRefresh();
                    } finally {
                      setBusyId('');
                    }
                  }}
                >
                  <IconRestore size={15} />
                  <span>Pulihkan</span>
                </button>
                <button
                  type="button"
                  className="btn btn-danger min-h-[38px] text-xs"
                  disabled={busyId === item.file_id}
                  onClick={() => setPurging(item)}
                >
                  <IconTrash size={15} />
                  <span>Hapus permanen</span>
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      {emptying && (
        <ConfirmModal
          title="Kosongkan Sampah?"
          message={`Semua ${items.length} file di Sampah akan dihapus permanen dari disk server dan tidak dapat dipulihkan.`}
          confirmLabel="Kosongkan"
          danger
          busy={busyId === '__all__'}
          onClose={() => setEmptying(false)}
          onConfirm={async () => {
            setBusyId('__all__');
            try {
              await emptyTrash();
              setEmptying(false);
              await onRefresh();
            } finally {
              setBusyId('');
            }
          }}
        />
      )}

      {purging && (
        <ConfirmModal
          title="Hapus permanen?"
          message={`File "${purging.rel_path}" akan dihapus dari disk server dan tidak dapat dipulihkan.`}
          confirmLabel="Hapus permanen"
          danger
          busy={busyId === purging.file_id}
          onClose={() => setPurging(null)}
          onConfirm={async () => {
            setBusyId(purging.file_id);
            try {
              await purgeFile(purging.file_id);
              setPurging(null);
              await onRefresh();
            } finally {
              setBusyId('');
            }
          }}
        />
      )}
    </div>
  );
}
