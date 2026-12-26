import { useCallback, useEffect, useState } from 'react';
import { fetchAuditLogs } from '../lib/api';
import { formatDate } from '../lib/format';
import { IconRefresh } from '../lib/icons';
import type { AuditLogItem } from '../lib/types';
import { EmptyState, ErrorState, LoadingState } from '../components/StateViews';

export function AuditPage() {
  const [logs, setLogs] = useState<AuditLogItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      setLogs(await fetchAuditLogs(200));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Gagal memuat log aktivitas.');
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
          <h1 className="m-0 text-xl font-semibold tracking-tight">Aktivitas</h1>
          <p className="mt-1 mb-0 text-sm text-[var(--text-muted)]">
            Riwayat login, pengelolaan akun, dan pembuatan link berbagi terbaru.
          </p>
        </div>
        <button type="button" className="btn px-3" onClick={() => void load()} aria-label="Muat ulang aktivitas">
          <IconRefresh size={17} />
        </button>
      </div>

      {loading && <LoadingState message="Memuat riwayat aktivitas..." />}
      {!loading && error && <ErrorState message={error} onRetry={() => void load()} />}
      {!loading && !error && logs.length === 0 && (
        <EmptyState title="Belum ada aktivitas tercatat" description="Aksi keamanan dan manajemen akun akan tampil di sini." />
      )}

      {!loading && !error && logs.length > 0 && (
        <div className="surface-card overflow-hidden">
          <div className="hidden overflow-x-auto sm:block">
            <table className="w-full border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border)] bg-[var(--surface-subtle)] text-xs font-medium text-[var(--text-muted)]">
                  <th className="px-4 py-2.5">Waktu</th>
                  <th className="px-3 py-2.5">User</th>
                  <th className="px-3 py-2.5">Aksi</th>
                  <th className="px-3 py-2.5">Target</th>
                  <th className="px-4 py-2.5">IP</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border)]">
                {logs.map((l) => (
                  <tr key={l.log_id}>
                    <td className="whitespace-nowrap px-4 py-2.5 text-xs text-[var(--text-muted)]">{formatDate(l.created_at)}</td>
                    <td className="px-3 py-2.5 font-medium">{l.username}</td>
                    <td className="px-3 py-2.5 mono text-xs">{l.action}</td>
                    <td className="px-3 py-2.5 text-xs text-[var(--text-muted)]">{l.target || '-'}</td>
                    <td className="whitespace-nowrap px-4 py-2.5 mono text-xs text-[var(--text-muted)]">{l.ip_address || '-'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <ul className="m-0 divide-y divide-[var(--border)] p-0 list-none sm:hidden">
            {logs.map((l) => (
              <li key={`m-${l.log_id}`} className="p-3.5 text-sm">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-semibold">{l.username}</span>
                  <span className="mono text-xs text-[var(--accent)]">{l.action}</span>
                </div>
                <p className="mt-1 mb-0 text-xs text-[var(--text-muted)]">
                  {formatDate(l.created_at)} · {l.ip_address || '-'}
                  {l.target ? ` · ${l.target}` : ''}
                </p>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
