import { useState } from 'react';
import { ApiError, loginAdmin } from '../lib/api';
import { IconCloud, IconMoon, IconSun } from '../lib/icons';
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
  const [username, setUsername] = useState('admin');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const handleSubmit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!username.trim() || !password) return;
    setBusy(true);
    setError('');
    try {
      await loginAdmin(username.trim(), password);
      onSuccess();
    } catch (err) {
      if (err instanceof ApiError && err.status === 429) {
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

  return (
    <div className="flex min-h-dvh flex-col bg-[var(--bg)] px-4 py-6 text-[var(--text)]">
      <div className="mx-auto flex w-full max-w-md justify-end">
        <button
          type="button"
          className="btn btn-ghost tap-target px-2.5 text-sm"
          onClick={onToggleTheme}
          aria-label={theme === 'dark' ? 'Aktifkan mode terang' : 'Aktifkan mode gelap'}
        >
          {theme === 'dark' ? <IconSun size={18} /> : <IconMoon size={18} />}
        </button>
      </div>

      <main className="mx-auto flex w-full max-w-sm flex-1 flex-col justify-center pb-10">
        <div className="surface-card p-6 sm:p-7">
          <div className="mb-5 flex items-center gap-3">
            <span className="inline-flex h-10 w-10 items-center justify-center rounded-[var(--radius-md)] bg-[var(--accent)] text-[var(--accent-text)]">
              <IconCloud size={22} />
            </span>
            <div>
              <h1 className="m-0 text-lg font-semibold leading-tight">CloudDrive</h1>
              <p className="m-0 text-xs text-[var(--text-muted)]">Penyimpanan file pribadi</p>
            </div>
          </div>

          <form onSubmit={handleSubmit} className="flex flex-col gap-3.5">
            <div>
              <label htmlFor="login-user" className="mb-1.5 block text-sm font-medium">
                Username
              </label>
              <input
                id="login-user"
                className="input"
                autoComplete="username"
                value={username}
                onChange={(ev) => setUsername(ev.target.value)}
                required
              />
            </div>

            <div>
              <label htmlFor="login-pass" className="mb-1.5 block text-sm font-medium">
                Password
              </label>
              <input
                id="login-pass"
                type="password"
                className="input"
                autoComplete="current-password"
                placeholder="Masukkan password admin"
                value={password}
                onChange={(ev) => setPassword(ev.target.value)}
                required
              />
            </div>

            {error && (
              <p
                className="m-0 rounded-[var(--radius-sm)] border border-[var(--danger)]/30 bg-[var(--danger-soft)] px-3 py-2 text-xs text-[var(--danger)]"
                role="alert"
              >
                {error}
              </p>
            )}

            <button type="submit" className="btn btn-primary mt-1 w-full" disabled={busy}>
              {busy ? 'Memeriksa...' : 'Masuk'}
            </button>
          </form>
        </div>
      </main>
    </div>
  );
}
