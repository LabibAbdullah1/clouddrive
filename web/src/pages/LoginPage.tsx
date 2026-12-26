import { useState } from 'react';
import { ApiError, loginAdmin } from '../lib/api';
import { IconCloud, IconEye, IconEyeOff, IconMoon, IconSun } from '../lib/icons';
import type { ThemeMode } from '../lib/types';

export function LoginPage({
  theme,
  onToggleTheme,
  onSuccess,
}: {
  theme: ThemeMode;
  onToggleTheme: () => void;
  onSuccess: () => void;
}) {
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [totpCode, setTotpCode] = useState('');
  const [needTotp, setNeedTotp] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const handleSubmit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    const cleanUser = username.trim();
    if (!cleanUser || !password) {
      setError('Username dan password wajib diisi.');
      return;
    }
    setBusy(true);
    setError('');
    try {
      await loginAdmin(cleanUser, password, needTotp ? totpCode.trim() : undefined);
      onSuccess();
    } catch (err) {
      if (err instanceof ApiError && err.code === 'TOTP_REQUIRED') {
        setNeedTotp(true);
        setError('Masukkan kode 2FA 6 digit dari aplikasi authenticator Anda.');
      } else if (err instanceof ApiError && err.code === 'INVALID_TOTP') {
        setNeedTotp(true);
        setError('Kode 2FA salah.');
      } else if (err instanceof ApiError && err.status === 429) {
        setError(err.message);
      } else if (err instanceof ApiError && err.status === 401) {
        setError('Username atau password salah.');
      } else {
        setError(err instanceof Error ? err.message : 'Gagal terhubung ke server.');
      }
    } finally {
      setBusy(false);
    }
  };

  const handleResetTotp = () => {
    setNeedTotp(false);
    setTotpCode('');
    setError('');
  };

  return (
    <div className="flex min-h-dvh flex-col bg-[var(--bg)] text-[var(--text)]">
      <header className="flex w-full items-center justify-between px-4 py-3 sm:px-6 sm:py-4">
        <div className="flex items-center gap-2.5">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent)] text-[var(--accent-text)]">
            <IconCloud size={18} />
          </span>
          <span className="text-sm font-semibold tracking-tight">CloudDrive</span>
        </div>

        <button
          type="button"
          className="btn btn-ghost tap-target gap-2 px-3 text-xs font-medium"
          onClick={onToggleTheme}
          aria-label={theme === 'dark' ? 'Aktifkan mode terang' : 'Aktifkan mode gelap'}
        >
          {theme === 'dark' ? <IconSun size={17} /> : <IconMoon size={17} />}
          <span className="hidden sm:inline">{theme === 'dark' ? 'Terang' : 'Gelap'}</span>
        </button>
      </header>

      <main className="flex flex-1 items-center justify-center px-4 pb-12 pt-4">
        <div className="surface-card w-full max-w-[380px] p-6 sm:p-8">
          <div className="mb-6">
            <h1 className="m-0 text-xl font-semibold tracking-tight">Masuk ke CloudDrive</h1>
            <p className="m-0 mt-1.5 text-sm text-[var(--text-muted)]">
              Gunakan username dan password akun Anda untuk membuka ruang penyimpanan.
            </p>
          </div>

          <form onSubmit={handleSubmit} className="flex flex-col gap-4" noValidate>
            <div>
              <label htmlFor="login-user" className="mb-1.5 block text-sm font-medium">
                Username
              </label>
              <input
                id="login-user"
                className="input"
                type="text"
                autoComplete="username"
                autoCapitalize="none"
                autoCorrect="off"
                spellCheck={false}
                placeholder="Masukkan username"
                value={username}
                onChange={(ev) => setUsername(ev.target.value)}
                disabled={busy}
                required
                autoFocus={!needTotp}
              />
            </div>

            <div>
              <label htmlFor="login-pass" className="mb-1.5 block text-sm font-medium">
                Password
              </label>
              <div className="relative">
                <input
                  id="login-pass"
                  type={showPassword ? 'text' : 'password'}
                  className="input pr-11"
                  autoComplete="current-password"
                  placeholder="Masukkan password"
                  value={password}
                  onChange={(ev) => setPassword(ev.target.value)}
                  disabled={busy}
                  required
                />
                <button
                  type="button"
                  className="absolute right-0 top-0 inline-flex h-full w-11 items-center justify-center rounded-r-[var(--radius-sm)] text-[var(--text-muted)] hover:text-[var(--text)]"
                  onClick={() => setShowPassword((prev) => !prev)}
                  aria-label={showPassword ? 'Sembunyikan password' : 'Tampilkan password'}
                  aria-pressed={showPassword}
                >
                  {showPassword ? <IconEyeOff size={18} /> : <IconEye size={18} />}
                </button>
              </div>
            </div>

            {needTotp && (
              <div>
                <div className="mb-1.5 flex items-center justify-between gap-2">
                  <label htmlFor="login-totp" className="text-sm font-medium">
                    Kode 2FA (6 digit)
                  </label>
                  <button
                    type="button"
                    className="text-xs font-medium text-[var(--accent)] hover:underline"
                    onClick={handleResetTotp}
                  >
                    Ganti akun
                  </button>
                </div>
                <input
                  id="login-totp"
                  className="input mono tracking-[0.18em]"
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  maxLength={6}
                  placeholder="123456"
                  value={totpCode}
                  onChange={(ev) => setTotpCode(ev.target.value.replace(/\D/g, ''))}
                  disabled={busy}
                  required
                  autoFocus
                />
              </div>
            )}

            {error && (
              <p
                className="m-0 rounded-[var(--radius-sm)] border border-[var(--danger)]/30 bg-[var(--danger-soft)] px-3 py-2 text-xs text-[var(--danger)]"
                role="alert"
              >
                {error}
              </p>
            )}

            <button
              type="submit"
              className="btn btn-primary mt-1 min-h-[44px] w-full"
              disabled={busy}
              aria-busy={busy}
            >
              {busy ? 'Memeriksa...' : 'Masuk'}
            </button>
          </form>
        </div>
      </main>
    </div>
  );
}
