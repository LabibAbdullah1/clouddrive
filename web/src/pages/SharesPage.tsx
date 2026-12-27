import { useState } from 'react';
import { revokeShare, updateShare } from '../lib/api';
import { formatDate } from '../lib/format';
import { IconCopy, IconLock, IconQrCode, IconRefresh, IconTrash } from '../lib/icons';
import type { ShareLinkItem } from '../lib/types';
import { ConfirmModal, ManageShareModal } from '../components/Modals';
import { QrFullscreenModal } from '../components/QrCode';
import { EmptyState, ErrorState, LoadingState } from '../components/StateViews';

export function SharesPage({
  shares,
  loading,
  error,
  onRefresh,
}: {
  shares: ShareLinkItem[];
  loading: boolean;
  error: string;
  onRefresh: () => Promise<void>;
}) {
  const [managing, setManaging] = useState<ShareLinkItem | null>(null);
  const [revoking, setRevoking] = useState<ShareLinkItem | null>(null);
  const [qrTarget, setQrTarget] = useState<{ label: string; url: string } | null>(null);
  const [copiedId, setCopiedId] = useState('');
  const [busy, setBusy] = useState(false);
  const [modalError, setModalError] = useState('');

  return (
    <div>
      <div className="mb-4 flex items-center justify-between gap-2">
        <div>
          <h1 className="m-0 text-xl font-semibold tracking-tight">Link bersama</h1>
          <p className="mt-1 mb-0 text-sm text-[var(--text-muted)]">
            Kelola hak akses, password, dan masa berlaku link yang telah dibagikan.
          </p>
        </div>
        <button
          type="button"
          className="btn px-3"
          onClick={() => void onRefresh()}
          aria-label="Muat ulang daftar link"
        >
          <IconRefresh size={17} />
        </button>
      </div>

      {loading && <LoadingState message="Memuat daftar link berbagi..." variant="cards" />}
      {!loading && error && <ErrorState message={error} onRetry={() => void onRefresh()} />}
      {!loading && !error && shares.length === 0 && (
        <EmptyState
          title="Belum ada link berbagi"
          description="Pilih file atau folder di halaman File saya, lalu klik tombol Bagikan untuk membuat link bertanda tangan."
        />
      )}

      {!loading && !error && shares.length > 0 && (
        <div className="flex flex-col gap-3">
          {shares.map((sh) => {
            const fullUrl = new URL(sh.share_path, window.location.origin).toString();
            const label = sh.is_folder ? sh.folder_path : sh.rel_path || sh.file_id;
            return (
              <article
                key={sh.share_id}
                className="surface-card flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between"
              >
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="m-0 break-all text-sm font-semibold text-[var(--text)]">
                      {label}
                    </h2>
                    <span className="rounded border border-[var(--border)] bg-[var(--surface-subtle)] px-2 py-0.5 text-xs font-medium text-[var(--text-muted)]">
                      {sh.is_folder ? 'Folder' : 'File'}
                    </span>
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
                    Kedaluwarsa: {sh.expires_at ? formatDate(sh.expires_at) : 'Tanpa batas waktu'}
                    {sh.max_downloads && sh.max_downloads > 0
                      ? ` · Download: ${sh.download_count || 0}/${sh.max_downloads}`
                      : sh.download_count
                        ? ` · Download: ${sh.download_count}`
                        : ''}
                  </p>
                </div>

                <div className="flex flex-wrap gap-2">
                  <button
                    type="button"
                    className="btn min-h-[38px] text-xs"
                    onClick={() => setQrTarget({ label, url: fullUrl })}
                    aria-label={`Tampilkan QR Code ${label}`}
                  >
                    <IconQrCode size={15} />
                    <span>QR</span>
                  </button>
                  <button
                    type="button"
                    className="btn min-h-[38px] text-xs"
                    onClick={async () => {
                      await navigator.clipboard.writeText(fullUrl).catch(() => {});
                      setCopiedId(sh.share_id);
                      setTimeout(() => setCopiedId(''), 1800);
                    }}
                  >
                    <IconCopy size={15} />
                    <span>{copiedId === sh.share_id ? 'Disalin' : 'Salin link'}</span>
                  </button>
                  <button
                    type="button"
                    className="btn min-h-[38px] text-xs"
                    onClick={() => {
                      setModalError('');
                      setManaging(sh);
                    }}
                  >
                    Kelola
                  </button>
                  <button
                    type="button"
                    className="btn btn-danger min-h-[38px] px-3 text-xs"
                    onClick={() => setRevoking(sh)}
                    aria-label={`Cabut link ${label}`}
                  >
                    <IconTrash size={15} />
                  </button>
                </div>
              </article>
            );
          })}
        </div>
      )}

      {managing && (
        <ManageShareModal
          share={managing}
          busy={busy}
          error={modalError}
          onClose={() => setManaging(null)}
          onSave={async (payload) => {
            setBusy(true);
            setModalError('');
            try {
              await updateShare(managing.share_id, payload);
              setManaging(null);
              await onRefresh();
            } catch (err) {
              setModalError(err instanceof Error ? err.message : 'Gagal memperbarui link.');
            } finally {
              setBusy(false);
            }
          }}
        />
      )}

      {revoking && (
        <ConfirmModal
          title="Cabut link berbagi?"
          message="Penerima tidak akan bisa lagi mengakses file atau folder lewat link ini."
          confirmLabel="Cabut link"
          danger
          busy={busy}
          onClose={() => setRevoking(null)}
          onConfirm={async () => {
            setBusy(true);
            try {
              await revokeShare(revoking.share_id);
              setRevoking(null);
              await onRefresh();
            } finally {
              setBusy(false);
            }
          }}
        />
      )}

      {qrTarget && (
        <QrFullscreenModal
          value={qrTarget.url}
          label={qrTarget.label}
          onClose={() => setQrTarget(null)}
        />
      )}
    </div>
  );
}
