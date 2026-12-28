import { useEffect, useState } from 'react';
import {
  deleteFile,
  fetchStorageInsights,
  type InsightFileItem,
  type StorageInsightsResponse,
} from '../lib/api';
import { baseName, formatBytes } from '../lib/format';
import { IconTrash } from '../lib/icons';
import type { FileItem } from '../lib/types';
import { FileTypeIcon } from './FileTypeIcon';
import { ModalFrame } from './Modals';

const CAT_COLOR: Record<string, string> = {
  video: 'bg-[var(--accent)]',
  image: 'bg-[var(--ok)]',
  doc: 'bg-[var(--warn)]',
  other: 'bg-[var(--text-muted)]',
};

export function StorageInsightsModal({
  onOpenFile,
  onChanged,
  onClose,
}: {
  onOpenFile: (file: FileItem) => void;
  onChanged: () => Promise<void>;
  onClose: () => void;
}) {
  const [data, setData] = useState<StorageInsightsResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [tab, setTab] = useState<'largest' | 'duplicates'>('largest');
  const [busyId, setBusyId] = useState('');

  const load = async () => {
    setLoading(true);
    setError('');
    try {
      setData(await fetchStorageInsights());
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Gagal memuat analisis penyimpanan.');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
  }, []);

  const handleTrash = async (item: InsightFileItem) => {
    setBusyId(item.file_id);
    setError('');
    try {
      await deleteFile(item.file_id, item.version);
      await Promise.all([load(), onChanged()]);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Gagal menghapus file.');
    } finally {
      setBusyId('');
    }
  };

  const toFileItem = (it: InsightFileItem): FileItem => ({
    file_id: it.file_id,
    rel_path: it.rel_path,
    size_bytes: it.size_bytes,
    version: it.version,
    updated_at: it.updated_at,
  });

  return (
    <ModalFrame
      title="Analisis penyimpanan"
      subtitle={data ? `${data.total_files} file · ${formatBytes(data.total_bytes)}` : undefined}
      onClose={onClose}
      wide
    >
      {loading && (
        <div className="flex flex-col gap-2 py-6" aria-busy="true">
          <div className="h-4 w-1/3 animate-pulse rounded bg-[var(--surface-subtle)]" />
          <div className="h-3 w-full animate-pulse rounded bg-[var(--surface-subtle)]" />
          <div className="h-12 w-full animate-pulse rounded bg-[var(--surface-subtle)]" />
          <div className="h-12 w-full animate-pulse rounded bg-[var(--surface-subtle)]" />
        </div>
      )}

      {error && (
        <p className="mb-3 mt-0 text-xs font-medium text-[var(--danger)]" role="alert">
          {error}
        </p>
      )}

      {!loading && data && (
        <div className="flex flex-col gap-4">
          {/* Category proportion bar */}
          <div className="rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface-subtle)] p-3.5">
            <div className="flex h-3 w-full overflow-hidden rounded-full bg-[var(--border)]">
              {data.breakdown.map((cat) => {
                const pct = data.total_bytes > 0 ? (cat.size_bytes / data.total_bytes) * 100 : 0;
                if (pct <= 0) return null;
                return (
                  <div
                    key={cat.key}
                    className={`${CAT_COLOR[cat.key] || CAT_COLOR.other} h-full`}
                    style={{ width: `${Math.max(pct, 1.5)}%` }}
                    title={`${cat.label}: ${formatBytes(cat.size_bytes)}`}
                  />
                );
              })}
            </div>
            <div className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-4">
              {data.breakdown.map((cat) => (
                <div key={cat.key} className="flex items-center gap-2 text-xs">
                  <span
                    className={`h-2.5 w-2.5 shrink-0 rounded-full ${CAT_COLOR[cat.key] || CAT_COLOR.other}`}
                    aria-hidden="true"
                  />
                  <div className="min-w-0">
                    <p className="m-0 font-medium text-[var(--text)]">{cat.label}</p>
                    <p className="m-0 tabular-nums text-[var(--text-muted)]">
                      {formatBytes(cat.size_bytes)} · {cat.count}
                    </p>
                  </div>
                </div>
              ))}
            </div>
          </div>

          {/* Segmented tabs */}
          <div className="flex gap-1 rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--surface-subtle)] p-1">
            <button
              type="button"
              onClick={() => setTab('largest')}
              className={`flex-1 rounded-[4px] px-3 py-2 text-xs font-medium transition-colors ${
                tab === 'largest'
                  ? 'bg-[var(--surface)] text-[var(--accent)] shadow-xs'
                  : 'text-[var(--text-muted)] hover:text-[var(--text)]'
              }`}
            >
              File terbesar ({data.largest_files?.length || 0})
            </button>
            <button
              type="button"
              onClick={() => setTab('duplicates')}
              className={`flex-1 rounded-[4px] px-3 py-2 text-xs font-medium transition-colors ${
                tab === 'duplicates'
                  ? 'bg-[var(--surface)] text-[var(--accent)] shadow-xs'
                  : 'text-[var(--text-muted)] hover:text-[var(--text)]'
              }`}
            >
              Duplikat ({data.duplicates?.length || 0})
              {data.total_wasted_bytes > 0 ? ` · hemat ${formatBytes(data.total_wasted_bytes)}` : ''}
            </button>
          </div>

          {tab === 'largest' && (
            <div className="divide-y divide-[var(--border)] overflow-hidden rounded-[var(--radius-md)] border border-[var(--border)]">
              {(data.largest_files || []).length === 0 ? (
                <p className="m-0 p-5 text-center text-xs text-[var(--text-muted)]">
                  Belum ada file untuk dianalisis.
                </p>
              ) : (
                data.largest_files.map((item) => (
                  <div key={item.file_id} className="flex items-center gap-3 px-3 py-2.5 text-sm">
                    <FileTypeIcon fileName={baseName(item.rel_path)} variant="inline" />
                    <button
                      type="button"
                      onClick={() => {
                        onClose();
                        onOpenFile(toFileItem(item));
                      }}
                      className="min-w-0 flex-1 text-left"
                    >
                      <p className="m-0 truncate font-medium text-[var(--text)]">
                        {baseName(item.rel_path)}
                      </p>
                      <p className="m-0 truncate text-xs text-[var(--text-muted)]">
                        {item.rel_path}
                      </p>
                    </button>
                    <span className="shrink-0 tabular-nums text-xs font-medium text-[var(--text-muted)]">
                      {formatBytes(item.size_bytes)}
                    </span>
                    <button
                      type="button"
                      disabled={busyId === item.file_id}
                      onClick={() => void handleTrash(item)}
                      aria-label={`Pindahkan ${baseName(item.rel_path)} ke Sampah`}
                      title="Pindah ke Sampah"
                      className="btn btn-danger min-h-[36px] min-w-[36px] px-2"
                    >
                      <IconTrash size={14} />
                    </button>
                  </div>
                ))
              )}
            </div>
          )}

          {tab === 'duplicates' && (
            <div className="flex flex-col gap-3">
              {(data.duplicates || []).length === 0 ? (
                <p className="m-0 rounded-[var(--radius-md)] border border-[var(--border)] p-5 text-center text-xs text-[var(--text-muted)]">
                  Tidak ada file duplikat yang terdeteksi. Penyimpanan Anda sudah rapi!
                </p>
              ) : (
                data.duplicates.map((grp) => (
                  <div
                    key={grp.sha256}
                    className="overflow-hidden rounded-[var(--radius-md)] border border-[var(--border)]"
                  >
                    <div className="flex items-center justify-between gap-2 border-b border-[var(--border)] bg-[var(--surface-subtle)] px-3 py-2 text-xs">
                      <span className="font-medium text-[var(--text)]">
                        {grp.files.length} file identik · {formatBytes(grp.size_bytes)}/file
                      </span>
                      <span className="tabular-nums font-semibold text-[var(--warn)]">
                        Hemat {formatBytes(grp.wasted_bytes)}
                      </span>
                    </div>
                    <div className="divide-y divide-[var(--border)]">
                      {grp.files.map((item) => (
                        <div key={item.file_id} className="flex items-center gap-3 px-3 py-2 text-xs">
                          <FileTypeIcon fileName={baseName(item.rel_path)} variant="inline" />
                          <span className="min-w-0 flex-1 truncate text-[var(--text)]">
                            {item.rel_path}
                          </span>
                          <button
                            type="button"
                            disabled={busyId === item.file_id}
                            onClick={() => void handleTrash(item)}
                            className="btn btn-danger min-h-[34px] px-2.5 text-xs"
                          >
                            <IconTrash size={13} />
                            <span>Hapus</span>
                          </button>
                        </div>
                      ))}
                    </div>
                  </div>
                ))
              )}
            </div>
          )}
        </div>
      )}
    </ModalFrame>
  );
}
