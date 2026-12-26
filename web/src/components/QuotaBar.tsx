import { formatBytes } from '../lib/format';
import type { StorageQuota } from '../lib/types';

export function QuotaBar({
  quota,
  loading,
  collapsed,
  label = 'Penyimpanan server',
}: {
  quota: StorageQuota | null;
  loading: boolean;
  collapsed?: boolean;
  label?: string;
}) {
  if (collapsed) return null;
  if (loading) {
    return (
      <div className="rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface-subtle)] p-3 text-xs text-[var(--text-muted)]">
        Mengambil kuota disk...
      </div>
    );
  }
  if (!quota || quota.total_bytes <= 0) {
    return (
      <div className="rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface-subtle)] p-3 text-xs text-[var(--text-muted)]">
        Kuota disk belum tersedia.
      </div>
    );
  }

  const pct = Math.min(100, Math.round((quota.used_bytes / quota.total_bytes) * 100));
  const barColor = pct >= 90 ? 'var(--danger)' : 'var(--accent)';

  return (
    <div className="rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface-subtle)] p-3">
      <div className="flex items-center justify-between text-xs font-medium text-[var(--text)]">
        <span>{label}</span>
        <span>{pct}%</span>
      </div>
      <div
        className="mt-2 h-2 w-full overflow-hidden rounded bg-[var(--border)]"
        role="progressbar"
        aria-valuenow={pct}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-label="Penggunaan penyimpanan server"
      >
        <div
          className="h-full rounded transition-[width] duration-150 ease-out"
          style={{ width: `${pct}%`, background: barColor }}
        />
      </div>
      <p className="mt-2 mb-0 text-xs text-[var(--text-muted)]">
        {formatBytes(quota.free_bytes)} bebas dari {formatBytes(quota.total_bytes)}
      </p>
    </div>
  );
}
