import { useEffect, useState, type ReactNode } from 'react';
import { IconClose, IconCopy } from '../lib/icons';
import { useBackToClose } from '../lib/useBackToClose';
import { useBodyScrollLock } from '../lib/useBodyScrollLock';
import type { ShareLinkItem } from '../lib/types';
import { CustomSelect } from './CustomSelect';
import { QrCode, QrFullscreenModal } from './QrCode';

export function ModalFrame({
  title,
  subtitle,
  onClose,
  wide,
  mobileFullscreen,
  children,
}: {
  title: string;
  subtitle?: string;
  onClose: () => void;
  wide?: boolean;
  mobileFullscreen?: boolean;
  children: ReactNode;
}) {
  useBodyScrollLock(true);
  useBackToClose(onClose, true);

  useEffect(() => {
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  return (
    <div
      className={`fixed inset-0 z-50 flex justify-center sm:items-center sm:p-4 ${
        mobileFullscreen ? 'items-stretch' : 'items-end'
      }`}
      role="dialog"
      aria-modal="true"
      aria-label={title}
    >
      <div className="overlay-backdrop fixed inset-0 touch-none overscroll-contain" aria-hidden="true" onClick={onClose} />
      <div
        className={`safe-pb relative z-10 flex w-full flex-col overflow-hidden bg-[var(--surface)] shadow-[var(--shadow-overlay)] ${
          mobileFullscreen
            ? 'h-dvh max-h-dvh rounded-none border-0 sm:h-auto sm:max-h-[92dvh] sm:rounded-[var(--radius-lg)] sm:border sm:border-[var(--border)]'
            : 'max-h-[92dvh] rounded-t-[var(--radius-lg)] border border-[var(--border)] sm:rounded-[var(--radius-lg)]'
        } ${
          wide ? 'sm:max-w-4xl' : 'sm:max-w-md'
        }`}
      >
        <div className="flex items-start justify-between gap-3 border-b border-[var(--border)] px-4 py-3 sm:px-5">
          <div className="min-w-0 flex-1">
            <h2 className="m-0 break-words text-base font-semibold leading-snug text-[var(--text)]">{title}</h2>
            {subtitle && (
              <p className="m-0 mt-0.5 tabular-nums text-xs text-[var(--text-muted)]">{subtitle}</p>
            )}
          </div>
          <button
            type="button"
            className="btn btn-ghost tap-target shrink-0 px-2"
            onClick={onClose}
            aria-label="Tutup dialog"
          >
            <IconClose size={18} />
          </button>
        </div>
        <div
          className={`overflow-y-auto overscroll-contain px-4 py-4 sm:px-5 ${
            mobileFullscreen ? 'flex flex-1 flex-col' : ''
          }`}
        >
          {children}
        </div>
      </div>
    </div>
  );
}

export function ConfirmModal({
  title,
  message,
  confirmLabel = 'Konfirmasi',
  danger = false,
  busy = false,
  error,
  onConfirm,
  onClose,
}: {
  title: string;
  message: string;
  confirmLabel?: string;
  danger?: boolean;
  busy?: boolean;
  error?: string;
  onConfirm: () => void;
  onClose: () => void;
}) {
  return (
    <ModalFrame title={title} onClose={onClose}>
      <p className="m-0 text-sm text-[var(--text-muted)]">{message}</p>
      {error && (
        <p
          className="m-0 mt-3 rounded-[var(--radius-sm)] border border-[var(--danger)]/30 bg-[var(--danger-soft)] px-3 py-2 text-xs text-[var(--danger)]"
          role="alert"
        >
          {error}
        </p>
      )}
      <div className="mt-5 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <button type="button" className="btn" onClick={onClose} disabled={busy}>
          Batal
        </button>
        <button
          type="button"
          className={`btn ${danger ? 'btn-danger' : 'btn-primary'}`}
          onClick={onConfirm}
          disabled={busy}
        >
          {busy ? 'Memproses...' : confirmLabel}
        </button>
      </div>
    </ModalFrame>
  );
}

export function PromptModal({
  title,
  label,
  initialValue = '',
  placeholder,
  submitLabel = 'Simpan',
  busy = false,
  error,
  onSubmit,
  onClose,
}: {
  title: string;
  label: string;
  initialValue?: string;
  placeholder?: string;
  submitLabel?: string;
  busy?: boolean;
  error?: string;
  onSubmit: (value: string) => void;
  onClose: () => void;
}) {
  const [value, setValue] = useState(initialValue);

  return (
    <ModalFrame title={title} onClose={onClose}>
      <form
        onSubmit={(ev) => {
          ev.preventDefault();
          const trimmed = value.trim();
          if (!trimmed) return;
          onSubmit(trimmed);
        }}
      >
        <label htmlFor="prompt-input" className="mb-1.5 block text-sm font-medium text-[var(--text)]">
          {label}
        </label>
        <input
          id="prompt-input"
          className="input"
          value={value}
          onChange={(ev) => setValue(ev.target.value)}
          placeholder={placeholder}
          autoFocus
        />
        {error && <p className="mt-2 mb-0 text-xs text-[var(--danger)]">{error}</p>}
        <div className="mt-5 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
          <button type="button" className="btn" onClick={onClose} disabled={busy}>
            Batal
          </button>
          <button type="submit" className="btn btn-primary" disabled={busy || !value.trim()}>
            {busy ? 'Menyimpan...' : submitLabel}
          </button>
        </div>
      </form>
    </ModalFrame>
  );
}
export function CreateShareModal({
  targetLabel,
  isFolder,
  busy,
  error,
  createdUrl,
  onSubmit,
  onClose,
}: {
  targetLabel: string;
  isFolder: boolean;
  busy: boolean;
  error?: string;
  createdUrl?: string;
  onSubmit: (opts: {
    permission: 'viewer' | 'editor';
    allowUpload: boolean;
    password: string;
    expiresInHours: number;
    maxDownloads: number;
  }) => void;
  onClose: () => void;
}) {
  const [permission, setPermission] = useState<'viewer' | 'editor'>('viewer');
  const [allowUpload, setAllowUpload] = useState(false);
  const [password, setPassword] = useState('');
  const [expiresInHours, setExpiresInHours] = useState(24);
  const [maxDownloads, setMaxDownloads] = useState(0);
  const [copied, setCopied] = useState(false);
  const [qrFullOpen, setQrFullOpen] = useState(false);

  if (createdUrl) {
    const fullUrl = new URL(createdUrl, window.location.origin).toString();
    return (
      <ModalFrame title="Link berbagi siap digunakan" onClose={onClose}>
        <p className="mt-0 mb-2 text-sm text-[var(--text-muted)]">
          Salin link bertanda tangan untuk <strong className="text-[var(--text)]">{targetLabel}</strong>:
        </p>
        <input
          readOnly
          value={fullUrl}
          className="input mono text-xs"
          aria-label="URL link berbagi"
          onFocus={(ev) => ev.currentTarget.select()}
        />
        <div className="mt-4 flex flex-col items-center">
          <button
            type="button"
            onClick={() => setQrFullOpen(true)}
            aria-label="Perbesar QR Code layar penuh"
            className="cursor-zoom-in rounded-[var(--radius-sm)] transition-transform active:scale-[0.98]"
          >
            <QrCode value={fullUrl} size={160} />
          </button>
          <p className="mt-2 mb-0 text-center text-xs text-[var(--text-muted)]">
            Ketuk QR untuk layar penuh agar mudah di-scan kamera HP.
          </p>
        </div>
        {qrFullOpen && (
          <QrFullscreenModal
            value={fullUrl}
            label={targetLabel}
            onClose={() => setQrFullOpen(false)}
          />
        )}
        <div className="mt-4 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
          <button type="button" className="btn" onClick={onClose}>
            Tutup
          </button>
          <button
            type="button"
            className="btn btn-primary"
            onClick={async () => {
              await navigator.clipboard.writeText(fullUrl).catch(() => {});
              setCopied(true);
            }}
          >
            <IconCopy size={16} />
            <span>{copied ? 'Disalin' : 'Salin link'}</span>
          </button>
        </div>
      </ModalFrame>
    );
  }

  return (
    <ModalFrame title={`Bagikan ${isFolder ? 'folder' : 'file'}`} onClose={onClose}>
      <p className="mt-0 mb-4 text-sm text-[var(--text-muted)]">
        Target: <strong className="break-all text-[var(--text)]">{targetLabel}</strong>
      </p>
      <form
        className="flex flex-col gap-3.5"
        onSubmit={(ev) => {
          ev.preventDefault();
          onSubmit({
            permission,
            allowUpload: isFolder && (allowUpload || permission === 'editor'),
            password,
            expiresInHours,
            maxDownloads,
          });
        }}
      >
        <div>
          <label htmlFor="share-perm" className="mb-1.5 block text-sm font-medium">
            Hak akses penerima
          </label>
          <CustomSelect<'viewer' | 'editor'>
            id="share-perm"
            value={permission}
            onChange={setPermission}
            ariaLabel="Hak akses penerima"
            options={[
              { value: 'viewer', label: 'Lihat saja (Viewer)' },
              { value: 'editor', label: 'Editor (buat, edit, upload, hapus)' },
            ]}
          />
        </div>

        {isFolder && permission === 'viewer' && (
          <label className="flex min-h-[44px] items-center gap-2.5 text-sm">
            <input
              type="checkbox"
              className="h-4 w-4"
              checked={allowUpload}
              onChange={(ev) => setAllowUpload(ev.target.checked)}
            />
            <span>Izinkan penerima mengunggah file (tanpa edit/hapus)</span>
          </label>
        )}

        <div>
          <label htmlFor="share-exp" className="mb-1.5 block text-sm font-medium">
            Masa berlaku
          </label>
          <CustomSelect<number>
            id="share-exp"
            value={expiresInHours}
            onChange={setExpiresInHours}
            ariaLabel="Masa berlaku"
            options={[
              { value: 1, label: '1 jam' },
              { value: 24, label: '24 jam' },
              { value: 168, label: '7 hari' },
              { value: 720, label: '30 hari' },
              { value: 0, label: 'Tanpa batas waktu' },
            ]}
          />
        </div>

        <div>
          <label htmlFor="share-maxdl" className="mb-1.5 block text-sm font-medium">
            Batas download
          </label>
          <CustomSelect<number>
            id="share-maxdl"
            value={maxDownloads}
            onChange={setMaxDownloads}
            ariaLabel="Batas download"
            options={[
              { value: 0, label: 'Tanpa batas' },
              { value: 1, label: '1x (One-time link)' },
              { value: 5, label: '5x download' },
              { value: 10, label: '10x download' },
              { value: 25, label: '25x download' },
            ]}
          />
        </div>

        <div>
          <label htmlFor="share-pw" className="mb-1.5 block text-sm font-medium">
            Password opsional
          </label>
          <input
            id="share-pw"
            name="share_link_secret"
            type="password"
            className="input"
            autoComplete="new-password"
            placeholder="Kosongkan jika tanpa password"
            value={password}
            onChange={(ev) => setPassword(ev.target.value)}
          />
        </div>

        {error && <p className="m-0 text-xs text-[var(--danger)]">{error}</p>}

        <div className="mt-2 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
          <button type="button" className="btn" onClick={onClose} disabled={busy}>
            Batal
          </button>
          <button type="submit" className="btn btn-primary" disabled={busy}>
            {busy ? 'Membuat...' : 'Buat link'}
          </button>
        </div>
      </form>
    </ModalFrame>
  );
}
export function ManageShareModal({
  share,
  busy,
  error,
  onSave,
  onClose,
}: {
  share: ShareLinkItem;
  busy: boolean;
  error?: string;
  onSave: (payload: {
    permission: 'viewer' | 'editor';
    password?: string;
    remove_password?: boolean;
  }) => void;
  onClose: () => void;
}) {
  const [permission, setPermission] = useState<'viewer' | 'editor'>(share.permission);
  const [newPassword, setNewPassword] = useState('');
  const [removePassword, setRemovePassword] = useState(false);

  return (
    <ModalFrame title="Kelola link berbagi" onClose={onClose}>
      <form
        className="flex flex-col gap-3.5"
        onSubmit={(ev) => {
          ev.preventDefault();
          onSave({
            permission,
            password: removePassword ? undefined : newPassword || undefined,
            remove_password: removePassword,
          });
        }}
      >
        <p className="m-0 text-xs text-[var(--text-muted)]">
          Perubahan hak akses atau password langsung berlaku tanpa mengubah URL. Sesi lama yang
          sudah unlock akan diminta memasukkan password baru.
        </p>

        <div>
          <label htmlFor="manage-perm" className="mb-1.5 block text-sm font-medium">
            Hak akses
          </label>
          <CustomSelect<'viewer' | 'editor'>
            id="manage-perm"
            value={permission}
            onChange={setPermission}
            ariaLabel="Hak akses"
            options={[
              { value: 'viewer', label: 'Lihat saja (Viewer)' },
              { value: 'editor', label: 'Editor' },
            ]}
          />
        </div>

        <div>
          <label htmlFor="manage-pw" className="mb-1.5 block text-sm font-medium">
            {share.has_password ? 'Ganti password' : 'Tambah password'}
          </label>
          <input
            id="manage-pw"
            name="share_link_secret_edit"
            type="password"
            className="input"
            autoComplete="new-password"
            disabled={removePassword}
            placeholder="Kosongkan jika tidak diubah"
            value={newPassword}
            onChange={(ev) => setNewPassword(ev.target.value)}
          />
        </div>

        {share.has_password && (
          <label className="flex min-h-[44px] items-center gap-2.5 text-sm">
            <input
              type="checkbox"
              className="h-4 w-4"
              checked={removePassword}
              onChange={(ev) => setRemovePassword(ev.target.checked)}
            />
            <span>Hapus proteksi password</span>
          </label>
        )}

        {error && <p className="m-0 text-xs text-[var(--danger)]">{error}</p>}

        <div className="mt-2 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
          <button type="button" className="btn" onClick={onClose} disabled={busy}>
            Batal
          </button>
          <button type="submit" className="btn btn-primary" disabled={busy}>
            {busy ? 'Menyimpan...' : 'Simpan perubahan'}
          </button>
        </div>
      </form>
    </ModalFrame>
  );
}
export function MoveModal({
  count,
  folders,
  currentFolder,
  busy,
  error,
  onSubmit,
  onClose,
}: {
  count: number;
  folders: string[];
  currentFolder: string;
  busy: boolean;
  error?: string;
  onSubmit: (destFolder: string) => void;
  onClose: () => void;
}) {
  const [dest, setDest] = useState(currentFolder);

  return (
    <ModalFrame title={`Pindahkan ${count} file`} onClose={onClose}>
      <form
        className="flex flex-col gap-3.5"
        onSubmit={(ev) => {
          ev.preventDefault();
          onSubmit(dest.trim().replace(/^\/+|\/+$/g, ''));
        }}
      >
        <div>
          <label htmlFor="move-dest" className="mb-1.5 block text-sm font-medium">
            Folder tujuan
          </label>
          <input
            id="move-dest"
            className="input"
            placeholder="Kosongkan untuk Root (mis: Dokumen/2026)"
            value={dest}
            onChange={(ev) => setDest(ev.target.value)}
            autoFocus
          />
        </div>

        <div className="flex flex-wrap gap-1.5">
          <button
            type="button"
            className={`btn min-h-[34px] px-2.5 text-xs ${dest === '' ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]' : ''}`}
            onClick={() => setDest('')}
          >
            Root (/)
          </button>
          {folders.slice(0, 12).map((fp) => (
            <button
              key={fp}
              type="button"
              className={`btn min-h-[34px] px-2.5 text-xs ${dest === fp ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]' : ''}`}
              onClick={() => setDest(fp)}
            >
              {fp}
            </button>
          ))}
        </div>

        {error && <p className="m-0 text-xs text-[var(--danger)]">{error}</p>}

        <div className="mt-2 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
          <button type="button" className="btn" onClick={onClose} disabled={busy}>
            Batal
          </button>
          <button type="submit" className="btn btn-primary" disabled={busy}>
            {busy ? 'Memindahkan...' : 'Pindahkan di sini'}
          </button>
        </div>
      </form>
    </ModalFrame>
  );
}
