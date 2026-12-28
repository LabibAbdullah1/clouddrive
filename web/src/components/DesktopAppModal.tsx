import { useEffect, useState } from 'react';
import { fetchClientLatest, type ClientReleaseInfo } from '../lib/api';
import { formatBytes } from '../lib/format';
import { IconCopy, IconDownload } from '../lib/icons';
import { ModalFrame } from './Modals';

export function DesktopAppModal({
  username,
  onClose,
}: {
  username?: string;
  onClose: () => void;
}) {
  const [info, setInfo] = useState<ClientReleaseInfo | null>(null);
  const [loading, setLoading] = useState(true);
  const [copiedUrl, setCopiedUrl] = useState(false);
  const [copiedUser, setCopiedUser] = useState(false);

  const serverUrl = typeof window !== 'undefined' ? window.location.origin : '';
  const isMobile =
    typeof navigator !== 'undefined' && /Android|iPhone|iPad|iPod/i.test(navigator.userAgent);
  const isStandalonePWA =
    typeof window !== 'undefined' &&
    (window.matchMedia('(display-mode: standalone)').matches ||
      Boolean((navigator as { standalone?: boolean }).standalone));

  useEffect(() => {
    if (isMobile) {
      setLoading(false);
      return;
    }
    let alive = true;
    setLoading(true);
    fetchClientLatest()
      .then((res) => {
        if (alive) setInfo(res);
      })
      .catch(() => {
        if (alive) {
          setInfo({
            version: '',
            release_url: 'https://github.com/LabibAbdullah1/clouddrive/releases/latest',
            installer_url: 'https://github.com/LabibAbdullah1/clouddrive/releases/latest',
            installer_name: 'CloudDrive-Setup.exe',
            installer_size: 0,
          });
        }
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [isMobile]);

  const copyText = async (value: string, onDone: (v: boolean) => void) => {
    try {
      await navigator.clipboard.writeText(value);
      onDone(true);
      setTimeout(() => onDone(false), 2000);
    } catch {
      // Clipboard API may be unavailable on non-HTTPS origins.
    }
  };

  return (
    <ModalFrame title="Aplikasi Desktop Windows" onClose={onClose}>
      {isMobile ? (
        <div className="flex flex-col gap-4">
          <div className="rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface-subtle)] p-4">
            <p className="m-0 text-sm font-semibold text-[var(--text)]">
              Silakan gunakan laptop atau PC Windows untuk mengunduh aplikasi desktop.
            </p>
            <p className="mt-1.5 mb-0 text-xs text-[var(--text-muted)]">
              {isStandalonePWA
                ? 'Installer ini khusus untuk Windows 10/11 (64-bit). Anda sudah menggunakan CloudDrive versi PWA di HP.'
                : 'Installer ini khusus untuk Windows 10/11 (64-bit). Di HP, Anda dapat tetap menggunakan CloudDrive langsung melalui browser atau Tambahkan ke Layar Utama (PWA).'}
            </p>
          </div>
          <div className="flex justify-end">
            <button type="button" className="btn" onClick={onClose}>
              Tutup
            </button>
          </div>
        </div>
      ) : (
        <div className="flex flex-col gap-4">
          <p className="m-0 text-sm text-[var(--text-muted)]">
            Pasang CloudDrive di PC Windows untuk mengakses file sebagai drive virtual atau sinkronisasi otomatis folder lokal.
          </p>

          <div className="rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface-subtle)] p-3.5">
            <div className="flex items-center justify-between gap-3">
              <div className="min-w-0">
                <p className="m-0 text-sm font-semibold text-[var(--text)]">
                  {info?.installer_name || 'CloudDrive-Setup.exe'}
                </p>
                <p className="mt-0.5 mb-0 text-xs text-[var(--text-muted)]">
                  {loading
                    ? 'Memeriksa versi terbaru...'
                    : [
                        info?.version ? `Versi ${info.version}` : 'Rilis terbaru',
                        info?.installer_size ? formatBytes(info.installer_size) : '',
                        'Windows 10/11 (64-bit)',
                      ]
                        .filter(Boolean)
                        .join(' · ')}
                </p>
              </div>
              <a
                href={info?.installer_url || 'https://github.com/LabibAbdullah1/clouddrive/releases/latest'}
                target="_blank"
                rel="noopener noreferrer"
                className="btn btn-primary shrink-0 text-sm"
              >
                <IconDownload size={16} />
                <span>Unduh</span>
              </a>
            </div>
          </div>

          <div className="flex flex-col gap-2.5">
            <div className="flex flex-col gap-1">
              <label htmlFor="desktop-server-url" className="text-xs font-medium text-[var(--text-muted)]">
                URL Server Anda
              </label>
              <div className="flex gap-2">
                <input
                  id="desktop-server-url"
                  type="text"
                  readOnly
                  value={serverUrl}
                  className="input mono flex-1 text-xs"
                  onFocus={(ev) => ev.currentTarget.select()}
                />
                <button
                  type="button"
                  className="btn shrink-0 px-3 text-xs"
                  onClick={() => void copyText(serverUrl, setCopiedUrl)}
                >
                  <IconCopy size={14} />
                  <span>{copiedUrl ? 'Disalin' : 'Salin'}</span>
                </button>
              </div>
            </div>

            {username && (
              <div className="flex flex-col gap-1">
                <label htmlFor="desktop-account-user" className="text-xs font-medium text-[var(--text-muted)]">
                  Username Akun Anda
                </label>
                <div className="flex gap-2">
                  <input
                    id="desktop-account-user"
                    type="text"
                    readOnly
                    value={username}
                    className="input mono flex-1 text-xs"
                    onFocus={(ev) => ev.currentTarget.select()}
                  />
                  <button
                    type="button"
                    className="btn shrink-0 px-3 text-xs"
                    onClick={() => void copyText(username, setCopiedUser)}
                  >
                    <IconCopy size={14} />
                    <span>{copiedUser ? 'Disalin' : 'Salin'}</span>
                  </button>
                </div>
              </div>
            )}
          </div>

          <ol className="m-0 flex flex-col gap-1.5 pl-5 text-xs text-[var(--text-muted)]">
            <li>
              Unduh dan jalankan <strong className="text-[var(--text)]">CloudDrive-Setup.exe</strong>{' '}
              (jika Windows SmartScreen muncul, klik <em>More info</em> → <em>Run anyway</em>).
            </li>
            <li>
              Pada halaman <strong className="text-[var(--text)]">Server Connection</strong>, tempel{' '}
              <strong className="text-[var(--text)]">URL Server</strong> di atas.
            </li>
            <li>
              Masukkan <strong className="text-[var(--text)]">Username</strong>{' '}
              {username ? (
                <>
                  (<strong className="text-[var(--text)]">{username}</strong>)
                </>
              ) : (
                'akun Anda'
              )}{' '}
              dan <strong className="text-[var(--text)]">Password</strong> CloudDrive Anda.
            </li>
            <li>
              Klik <strong className="text-[var(--text)]">Install</strong> — CloudDrive otomatis aktif
              di system tray Windows (pojok kanan bawah dekat jam).
            </li>
          </ol>

          <div className="flex flex-col-reverse gap-2 sm:flex-row sm:items-center sm:justify-between">
            <a
              href={info?.release_url || 'https://github.com/LabibAbdullah1/clouddrive/releases/latest'}
              target="_blank"
              rel="noopener noreferrer"
              className="text-xs text-[var(--accent)] hover:underline"
            >
              Lihat semua rilis / versi CLI
            </a>
            <button type="button" className="btn" onClick={onClose}>
              Tutup
            </button>
          </div>
        </div>
      )}
    </ModalFrame>
  );
}
