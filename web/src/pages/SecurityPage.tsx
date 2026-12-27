import { useCallback, useEffect, useState } from 'react';
import {
  disableTOTP,
  enableTOTP,
  fetchDevices,
  fetchTOTPStatus,
  revokeDevice,
  setupTOTP,
} from '../lib/api';
import { formatDate } from '../lib/format';
import { IconCopy, IconRefresh, IconShield, IconTrash } from '../lib/icons';
import type { DeviceItem } from '../lib/types';
import { EmptyState, ErrorState, LoadingState } from '../components/StateViews';

export function SecurityPage() {
  const [devices, setDevices] = useState<DeviceItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const [totpEnabled, setTotpEnabled] = useState(false);
  const [setupData, setSetupData] = useState<{ secret: string; otpauth_uri: string } | null>(null);
  const [code, setCode] = useState('');
  const [disablePw, setDisablePw] = useState('');
  const [totpMsg, setTotpMsg] = useState('');
  const [totpErr, setTotpErr] = useState('');
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [devs, enabled] = await Promise.all([fetchDevices(), fetchTOTPStatus()]);
      setDevices(devs);
      setTotpEnabled(enabled);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Gagal memuat pengaturan keamanan.');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div className="flex flex-col gap-5">
      <div className="flex items-center justify-between gap-2">
        <div>
          <h1 className="m-0 text-xl font-semibold tracking-tight">Keamanan</h1>
          <p className="mt-1 mb-0 text-sm text-[var(--text-muted)]">
            Kelola autentikasi dua faktor (2FA) dan perangkat yang sedang terhubung.
          </p>
        </div>
        <button type="button" className="btn px-3" onClick={() => void load()} aria-label="Muat ulang">
          <IconRefresh size={17} />
        </button>
      </div>

      {loading && <LoadingState message="Memuat status keamanan..." />}
      {!loading && error && <ErrorState message={error} onRetry={() => void load()} />}

      {!loading && !error && (
        <>
          <section className="surface-card p-4 sm:p-5">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-2.5">
                <IconShield size={20} className="text-[var(--accent)]" />
                <div>
                  <h2 className="m-0 text-base font-semibold">Autentikasi Dua Faktor (2FA / TOTP)</h2>
                  <p className="m-0 text-xs text-[var(--text-muted)]">
                    Status: {totpEnabled ? 'Aktif' : 'Nonaktif'}
                  </p>
                </div>
              </div>
              {!totpEnabled && !setupData && (
                <button
                  type="button"
                  className="btn btn-primary text-sm"
                  disabled={busy}
                  onClick={async () => {
                    setBusy(true);
                    setTotpErr('');
                    setTotpMsg('');
                    try {
                      setSetupData(await setupTOTP());
                    } catch (err) {
                      setTotpErr(err instanceof Error ? err.message : 'Gagal menyiapkan 2FA.');
                    } finally {
                      setBusy(false);
                    }
                  }}
                >
                  Aktifkan 2FA
                </button>
              )}
            </div>

            {setupData && !totpEnabled && (
              <div className="mt-4 flex flex-col gap-3 border-t border-[var(--border)] pt-4">
                <p className="m-0 text-sm text-[var(--text-muted)]">
                  Tambahkan secret berikut ke Google Authenticator / Authy, lalu masukkan kode 6 digit untuk mengaktifkan.
                </p>
                <div className="flex flex-wrap items-center gap-2">
                  <code className="mono rounded border border-[var(--border)] bg-[var(--surface-subtle)] px-3 py-2 text-sm">
                    {setupData.secret}
                  </code>
                  <button
                    type="button"
                    className="btn min-h-[44px] text-xs sm:min-h-[38px]"
                    onClick={() => void navigator.clipboard.writeText(setupData.secret).catch(() => {})}
                  >
                    <IconCopy size={15} />
                    <span>Salin secret</span>
                  </button>
                </div>
                <form
                  className="flex max-w-sm flex-wrap items-end gap-2"
                  onSubmit={async (ev) => {
                    ev.preventDefault();
                    setBusy(true);
                    setTotpErr('');
                    try {
                      await enableTOTP(code);
                      setTotpEnabled(true);
                      setSetupData(null);
                      setCode('');
                      setTotpMsg('2FA berhasil diaktifkan.');
                    } catch (err) {
                      setTotpErr(err instanceof Error ? err.message : 'Kode 2FA tidak valid.');
                    } finally {
                      setBusy(false);
                    }
                  }}
                >
                  <div className="flex-1">
                    <label htmlFor="totp-verify" className="mb-1 block text-xs font-medium">
                      Kode 6 digit
                    </label>
                    <input
                      id="totp-verify"
                      className="input mono"
                      inputMode="numeric"
                      autoComplete="one-time-code"
                      maxLength={6}
                      placeholder="123456"
                      value={code}
                      onChange={(ev) => setCode(ev.target.value)}
                      required
                    />
                  </div>
                  <button type="submit" className="btn btn-primary" disabled={busy}>
                    Verifikasi
                  </button>
                </form>
              </div>
            )}

            {totpEnabled && (
              <form
                className="mt-4 flex max-w-sm flex-wrap items-end gap-2 border-t border-[var(--border)] pt-4"
                onSubmit={async (ev) => {
                  ev.preventDefault();
                  setBusy(true);
                  setTotpErr('');
                  setTotpMsg('');
                  try {
                    await disableTOTP(disablePw);
                    setTotpEnabled(false);
                    setDisablePw('');
                    setTotpMsg('2FA telah dinonaktifkan.');
                  } catch (err) {
                    setTotpErr(err instanceof Error ? err.message : 'Gagal menonaktifkan 2FA.');
                  } finally {
                    setBusy(false);
                  }
                }}
              >
                <div className="flex-1">
                  <label htmlFor="totp-dis-pw" className="mb-1 block text-xs font-medium">
                    Password saat ini untuk menonaktifkan 2FA
                  </label>
                  <input
                    id="totp-dis-pw"
                    type="password"
                    className="input"
                    autoComplete="current-password"
                    value={disablePw}
                    onChange={(ev) => setDisablePw(ev.target.value)}
                    required
                  />
                </div>
                <button type="submit" className="btn btn-danger" disabled={busy}>
                  Nonaktifkan
                </button>
              </form>
            )}

            {totpMsg && <p className="mt-3 mb-0 text-xs font-medium text-[var(--ok)]">{totpMsg}</p>}
            {totpErr && <p className="mt-3 mb-0 text-xs font-medium text-[var(--danger)]">{totpErr}</p>}
          </section>

          <section className="flex flex-col gap-3">
            <h2 className="m-0 text-base font-semibold">Perangkat Aktif ({devices.length})</h2>
            {devices.length === 0 ? (
              <EmptyState title="Tidak ada perangkat aktif" description="Perangkat yang login akan tampil di sini." />
            ) : (
              <div className="surface-card divide-y divide-[var(--border)] overflow-hidden">
                {devices.map((d) => (
                  <div key={d.client_id} className="flex flex-col gap-2.5 p-4 sm:flex-row sm:items-center sm:justify-between">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <p className="m-0 text-sm font-semibold text-[var(--text)]">{d.device_name || d.client_id}</p>
                        {d.is_current && (
                          <span className="rounded border border-[var(--border)] bg-[var(--accent-soft)] px-2 py-0.5 text-xs font-medium text-[var(--accent)]">
                            Perangkat ini
                          </span>
                        )}
                      </div>
                      <p className="mt-0.5 mb-0 text-xs text-[var(--text-muted)]">
                        ID: <span className="mono">{d.client_id}</span> · Aktif terakhir: {formatDate(d.last_seen_at || d.created_at)}
                      </p>
                    </div>
                    {!d.is_current && (
                      <button
                        type="button"
                        className="btn btn-danger min-h-[44px] text-xs sm:min-h-[36px]"
                        onClick={async () => {
                          await revokeDevice(d.client_id);
                          await load();
                        }}
                      >
                        <IconTrash size={15} />
                        <span>Putuskan</span>
                      </button>
                    )}
                  </div>
                ))}
              </div>
            )}
          </section>
        </>
      )}
    </div>
  );
}
