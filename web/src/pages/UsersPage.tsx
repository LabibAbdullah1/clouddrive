import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  adminCreateUser,
  adminDeleteUser,
  adminResetUserPassword,
  adminSetUserSuspended,
  adminUpdateUsername,
  adminUpdateUserQuota,
  downloadAdminBackupDB,
  fetchAdminOverview,
  type AdminOverview,
} from '../lib/api';
import { formatBytes, formatDate } from '../lib/format';
import {
  IconClose,
  IconDownload,
  IconEdit,
  IconKey,
  IconPlus,
  IconRefresh,
  IconSearch,
  IconTrash,
} from '../lib/icons';
import type { ManagedUser, UserProfile } from '../lib/types';
import { CustomSelect } from '../components/CustomSelect';
import { ModalFrame } from '../components/Modals';
import { EmptyState, ErrorState, LoadingState } from '../components/StateViews';

const GB = 1024 * 1024 * 1024;

export function UsersPage({
  me,
  users,
  loading,
  error,
  onRefresh,
}: {
  me: UserProfile;
  users: ManagedUser[];
  loading: boolean;
  error: string;
  onRefresh: () => Promise<void>;
}) {
  const [createOpen, setCreateOpen] = useState(false);
  const [quotaTarget, setQuotaTarget] = useState<ManagedUser | null>(null);
  const [resetTarget, setResetTarget] = useState<ManagedUser | null>(null);
  const [renameTarget, setRenameTarget] = useState<ManagedUser | null>(null);
  const [renameValue, setRenameValue] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<ManagedUser | null>(null);
  const [busy, setBusy] = useState(false);
  const [modalError, setModalError] = useState('');

  const [search, setSearch] = useState('');
  const [statusFilter, setStatusFilter] = useState<'all' | 'active' | 'suspended'>('all');
  const [pageSize, setPageSize] = useState<'10' | '25' | '50'>('10');
  const [page, setPage] = useState(1);

  const [newUsername, setNewUsername] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [newQuotaGB, setNewQuotaGB] = useState('5');
  const [newRole, setNewRole] = useState<'user' | 'superadmin'>('user');

  const [editQuotaGB, setEditQuotaGB] = useState('5');
  const [resetPassword, setResetPassword] = useState('');
  const [deleteFiles, setDeleteFiles] = useState(false);

  const [overview, setOverview] = useState<AdminOverview | null>(null);
  const [backupBusy, setBackupBusy] = useState(false);
  const [actionErr, setActionErr] = useState('');

  const loadOverview = useCallback(async () => {
    try {
      setOverview(await fetchAdminOverview());
    } catch {
      // Ignore overview errors gracefully.
    }
  }, []);

  useEffect(() => {
    void loadOverview();
  }, [loadOverview, users.length]);

  useEffect(() => {
    setPage(1);
  }, [search, statusFilter, pageSize]);

  const filteredUsers = useMemo(() => {
    const q = search.trim().toLowerCase();
    return users.filter((u) => {
      if (statusFilter === 'active' && u.is_suspended) return false;
      if (statusFilter === 'suspended' && !u.is_suspended) return false;
      if (!q) return true;
      return (
        u.username.toLowerCase().includes(q) ||
        u.role.toLowerCase().includes(q) ||
        (u.root_prefix || '').toLowerCase().includes(q)
      );
    });
  }, [users, search, statusFilter]);

  const perPage = Number(pageSize);
  const totalPages = Math.max(1, Math.ceil(filteredUsers.length / perPage));
  const currentPage = Math.min(page, totalPages);
  const startIdx = (currentPage - 1) * perPage;
  const pagedUsers = filteredUsers.slice(startIdx, startIdx + perPage);

  return (
    <div>
      <div className="mb-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="m-0 text-xl font-semibold tracking-tight">Pengguna</h1>
          <p className="mt-1 mb-0 text-sm text-[var(--text-muted)]">
            Kelola akun terdaftar, ruang folder terpisah, kuota penyimpanan, dan reset password.
          </p>
        </div>
        <div className="flex gap-2">
          <button
            type="button"
            className="btn btn-primary"
            onClick={() => {
              setModalError('');
              setNewUsername('');
              setNewPassword('');
              setNewQuotaGB('5');
              setNewRole('user');
              setCreateOpen(true);
            }}
          >
            <IconPlus size={16} />
            <span>Tambah user</span>
          </button>
          <button
            type="button"
            className="btn"
            disabled={backupBusy}
            onClick={async () => {
              setBackupBusy(true);
              setActionErr('');
              try {
                await downloadAdminBackupDB();
              } catch (err) {
                setActionErr(err instanceof Error ? err.message : 'Gagal mengunduh backup database.');
              } finally {
                setBackupBusy(false);
              }
            }}
          >
            <IconDownload size={16} />
            <span>{backupBusy ? 'Menyiapkan...' : 'Backup DB'}</span>
          </button>
          <button
            type="button"
            className="btn px-3"
            onClick={() => {
              void onRefresh();
              void loadOverview();
            }}
            aria-label="Muat ulang daftar pengguna"
          >
            <IconRefresh size={17} />
          </button>
        </div>
      </div>

      {actionErr && (
        <p className="mb-3 mt-0 rounded-[var(--radius-sm)] border border-[var(--danger)]/30 bg-[var(--danger-soft)] px-3 py-2 text-xs text-[var(--danger)]" role="alert">
          {actionErr}
        </p>
      )}

      {overview && (
        <div className="mb-4 grid grid-cols-2 gap-3 sm:grid-cols-4">
          <div className="surface-card p-3.5">
            <div className="text-xs text-[var(--text-muted)]">Total user</div>
            <div className="mt-1 tabular-nums text-lg font-semibold">
              {overview.total_users}
              {overview.suspended_users > 0 && (
                <span className="ml-1.5 text-xs font-normal text-[var(--danger)]">
                  ({overview.suspended_users} nonaktif)
                </span>
              )}
            </div>
          </div>
          <div className="surface-card p-3.5">
            <div className="text-xs text-[var(--text-muted)]">Total file aktif</div>
            <div className="mt-1 tabular-nums text-lg font-semibold">{overview.active_files}</div>
          </div>
          <div className="surface-card p-3.5">
            <div className="text-xs text-[var(--text-muted)]">Sesi aktif</div>
            <div className="mt-1 tabular-nums text-lg font-semibold">{overview.active_devices}</div>
          </div>
          <div className="surface-card p-3.5">
            <div className="text-xs text-[var(--text-muted)]">Disk tersisa</div>
            <div className="mt-1 tabular-nums text-lg font-semibold">
              {overview.disk_total > 0 ? formatBytes(overview.disk_free) : '-'}
            </div>
          </div>
        </div>
      )}

      {loading && <LoadingState message="Memuat daftar pengguna..." />}
      {!loading && error && <ErrorState message={error} onRetry={() => void onRefresh()} />}
      {!loading && !error && users.length === 0 && (
        <EmptyState
          title="Belum ada pengguna terdaftar"
          description="Tambahkan user baru agar teman Anda mendapatkan ruang CloudDrive terpisah dengan kuota sendiri."
        />
      )}

      {!loading && !error && users.length > 0 && (
        <>
          <div className="mb-3 flex flex-col gap-2 sm:flex-row sm:items-center">
            <div className="relative flex-1">
              <IconSearch
                size={16}
                className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-[var(--text-muted)]"
              />
              <input
                type="search"
                className={`input pl-9 ${search ? 'pr-10' : ''}`}
                placeholder="Cari username, role, atau ruang"
                aria-label="Cari pengguna"
                value={search}
                onChange={(ev) => setSearch(ev.target.value)}
              />
              {search && (
                <button
                  type="button"
                  aria-label="Hapus pencarian pengguna"
                  onClick={() => setSearch('')}
                  className="btn btn-ghost absolute top-1/2 right-1 min-h-[34px] min-w-[34px] -translate-y-1/2 px-1.5"
                >
                  <IconClose size={15} />
                </button>
              )}
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <CustomSelect<'all' | 'active' | 'suspended'>
                compact
                value={statusFilter}
                onChange={setStatusFilter}
                ariaLabel="Filter status akun"
                options={[
                  { value: 'all', label: 'Semua status' },
                  { value: 'active', label: 'Aktif' },
                  { value: 'suspended', label: 'Nonaktif' },
                ]}
              />
              <CustomSelect<'10' | '25' | '50'>
                compact
                value={pageSize}
                onChange={setPageSize}
                ariaLabel="Jumlah pengguna per halaman"
                options={[
                  { value: '10', label: '10 / hal' },
                  { value: '25', label: '25 / hal' },
                  { value: '50', label: '50 / hal' },
                ]}
              />
            </div>
          </div>

          {filteredUsers.length === 0 ? (
            <EmptyState
              title="Pengguna tidak ditemukan"
              description={`Tidak ada akun yang cocok dengan filter${search ? ` "${search}"` : ''}.`}
              action={
                <button
                  type="button"
                  className="btn"
                  onClick={() => {
                    setSearch('');
                    setStatusFilter('all');
                  }}
                >
                  Reset filter
                </button>
              }
            />
          ) : (
            <div className="flex flex-col gap-3">
              {pagedUsers.map((u) => {
            const isSelf = u.user_id === me.user_id;
            const hasCap = u.quota_bytes > 0;
            const pct = hasCap ? Math.min(100, Math.round((u.used_bytes / u.quota_bytes) * 100)) : 0;
            return (
              <article key={u.user_id} className="surface-card flex flex-col gap-3 p-4">
                <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <h2 className="m-0 text-sm font-semibold text-[var(--text)]">{u.username}</h2>
                      <span
                        className={`rounded border border-[var(--border)] px-2 py-0.5 text-xs font-medium ${
                          u.role === 'superadmin'
                            ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                            : 'bg-[var(--surface-subtle)] text-[var(--text-muted)]'
                        }`}
                      >
                        {u.role === 'superadmin' ? 'Super Admin' : 'User'}
                      </span>
                      {isSelf && (
                        <span className="rounded border border-[var(--border)] bg-[var(--surface-subtle)] px-2 py-0.5 text-xs text-[var(--text-muted)]">
                          Anda
                        </span>
                      )}
                      {u.is_suspended && (
                        <span className="rounded border border-[var(--danger)]/40 bg-[var(--danger-soft)] px-2 py-0.5 text-xs font-medium text-[var(--danger)]">
                          Nonaktif
                        </span>
                      )}
                    </div>
                    <p className="mt-1 mb-0 text-xs text-[var(--text-muted)]">
                      Ruang: <span className="mono">{u.root_prefix || '/'}</span> · {u.file_count} file · Dibuat {formatDate(u.created_at)}
                    </p>
                    <div className="mt-2.5 max-w-md">
                      <div className="flex items-center justify-between text-xs text-[var(--text-muted)]">
                        <span>Terpakai: {formatBytes(u.used_bytes)}</span>
                        <span>{hasCap ? `Kuota: ${formatBytes(u.quota_bytes)} (${pct}%)` : 'Disk hosting'}</span>
                      </div>
                      {hasCap && (
                        <div className="mt-1 h-1.5 w-full overflow-hidden rounded bg-[var(--surface-subtle)]">
                          <div
                            className="h-full rounded"
                            style={{
                              width: `${pct}%`,
                              background: pct >= 90 ? 'var(--danger)' : 'var(--accent)',
                            }}
                          />
                        </div>
                      )}
                    </div>
                  </div>

                  <div className="flex flex-wrap gap-2">
                    <button
                      type="button"
                      className="btn min-h-[40px] text-xs sm:min-h-[38px]"
                      onClick={() => {
                        setModalError('');
                        setRenameValue(u.username);
                        setRenameTarget(u);
                      }}
                    >
                      <IconEdit size={14} />
                      <span>Ubah username</span>
                    </button>
                    <button
                      type="button"
                      className="btn min-h-[40px] text-xs sm:min-h-[38px]"
                      onClick={() => {
                        setModalError('');
                        setEditQuotaGB(u.quota_bytes > 0 ? String(Math.max(0.1, Number((u.quota_bytes / GB).toFixed(2)))) : '0');
                        setQuotaTarget(u);
                      }}
                    >
                      Ubah kuota
                    </button>
                    <button
                      type="button"
                      className="btn min-h-[38px] text-xs"
                      onClick={() => {
                        setModalError('');
                        setResetPassword('');
                        setResetTarget(u);
                      }}
                    >
                      <IconKey size={14} />
                      <span>Reset password</span>
                    </button>
                    {!isSelf && (
                      <>
                        <button
                          type="button"
                          className="btn min-h-[38px] text-xs"
                          onClick={async () => {
                            setActionErr('');
                            try {
                              await adminSetUserSuspended(u.user_id, !u.is_suspended);
                              await onRefresh();
                              await loadOverview();
                            } catch (err) {
                              setActionErr(err instanceof Error ? err.message : 'Gagal mengubah status akun.');
                            }
                          }}
                        >
                          {u.is_suspended ? 'Aktifkan' : 'Nonaktifkan'}
                        </button>
                        <button
                          type="button"
                          className="btn btn-danger min-h-[38px] px-3 text-xs"
                          onClick={() => {
                            setModalError('');
                            setDeleteFiles(false);
                            setDeleteTarget(u);
                          }}
                          aria-label={`Hapus user ${u.username}`}
                        >
                          <IconTrash size={15} />
                        </button>
                      </>
                    )}
                  </div>
                </div>
              </article>
            );
          })}
            </div>
          )}

          {filteredUsers.length > 0 && (
            <div className="mt-4 flex flex-col gap-2 border-t border-[var(--border)] pt-3 sm:flex-row sm:items-center sm:justify-between">
              <p className="m-0 tabular-nums text-xs text-[var(--text-muted)]">
                Menampilkan {startIdx + 1}-{Math.min(startIdx + perPage, filteredUsers.length)} dari {filteredUsers.length} pengguna
              </p>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  className="btn min-h-[42px] px-3 text-xs sm:min-h-[36px]"
                  disabled={currentPage <= 1}
                  onClick={() => setPage((p) => Math.max(1, p - 1))}
                >
                  Sebelumnya
                </button>
                <span className="tabular-nums text-xs font-medium text-[var(--text)]">
                  Hal {currentPage} / {totalPages}
                </span>
                <button
                  type="button"
                  className="btn min-h-[42px] px-3 text-xs sm:min-h-[36px]"
                  disabled={currentPage >= totalPages}
                  onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                >
                  Berikutnya
                </button>
              </div>
            </div>
          )}
        </>
      )}

      {renameTarget && (
        <ModalFrame title="Ubah username" subtitle={renameTarget.username} onClose={() => setRenameTarget(null)}>
          <form
            className="flex flex-col gap-3.5"
            autoComplete="off"
            onSubmit={async (ev) => {
              ev.preventDefault();
              setBusy(true);
              setModalError('');
              try {
                await adminUpdateUsername(renameTarget.user_id, renameValue.trim().toLowerCase());
                setRenameTarget(null);
                await onRefresh();
              } catch (err) {
                setModalError(err instanceof Error ? err.message : 'Gagal mengubah username.');
              } finally {
                setBusy(false);
              }
            }}
          >
            <div>
              <label htmlFor="rename-username-input" className="mb-1.5 block text-sm font-medium">
                Username baru
              </label>
              <input
                id="rename-username-input"
                name="rename_account_handle"
                className="input mono"
                autoComplete="off"
                autoCapitalize="none"
                autoCorrect="off"
                spellCheck={false}
                value={renameValue}
                onChange={(ev) => setRenameValue(ev.target.value)}
                required
                autoFocus
              />
              <p className="mt-1.5 mb-0 text-xs text-[var(--text-muted)]">
                Folder penyimpanan internal (<span className="mono">{renameTarget.root_prefix || '/'}</span>) tidak berubah, sehingga seluruh file tetap aman.
              </p>
            </div>
            {modalError && (
              <p className="m-0 rounded-[var(--radius-sm)] border border-[var(--danger)]/30 bg-[var(--danger-soft)] px-3 py-2 text-xs text-[var(--danger)]" role="alert">
                {modalError}
              </p>
            )}
            <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
              <button type="button" className="btn" onClick={() => setRenameTarget(null)} disabled={busy}>
                Batal
              </button>
              <button type="submit" className="btn btn-primary" disabled={busy}>
                {busy ? 'Menyimpan...' : 'Simpan'}
              </button>
            </div>
          </form>
        </ModalFrame>
      )}

      {createOpen && (
        <ModalFrame title="Tambah user baru" onClose={() => setCreateOpen(false)}>
          <form
            className="flex flex-col gap-3.5"
            autoComplete="off"
            onSubmit={async (ev) => {
              ev.preventDefault();
              const gbVal = parseFloat(newQuotaGB);
              if (newRole === 'user' && (!Number.isFinite(gbVal) || gbVal <= 0)) {
                setModalError('Masukkan kuota lebih dari 0 GB.');
                return;
              }
              setBusy(true);
              setModalError('');
              try {
                await adminCreateUser({
                  username: newUsername.trim().toLowerCase(),
                  password: newPassword,
                  role: newRole,
                  quota_bytes: Number.isFinite(gbVal) && gbVal > 0 ? Math.round(gbVal * GB) : 0,
                });
                setCreateOpen(false);
                await onRefresh();
              } catch (err) {
                setModalError(err instanceof Error ? err.message : 'Gagal membuat user.');
              } finally {
                setBusy(false);
              }
            }}
          >
            <div>
              <label htmlFor="u-name" className="mb-1.5 block text-sm font-medium">
                Username
              </label>
              <input
                id="u-name"
                name="new_account_username"
                className="input"
                autoComplete="off"
                autoCapitalize="none"
                autoCorrect="off"
                spellCheck={false}
                placeholder="contoh: budi"
                value={newUsername}
                onChange={(ev) => setNewUsername(ev.target.value)}
                required
                autoFocus
              />
            </div>
            <div>
              <label htmlFor="u-pass" className="mb-1.5 block text-sm font-medium">
                Password awal (minimal 8 karakter)
              </label>
              <input
                id="u-pass"
                name="new_account_password"
                type="password"
                className="input"
                autoComplete="new-password"
                value={newPassword}
                onChange={(ev) => setNewPassword(ev.target.value)}
                required
                minLength={8}
              />
            </div>
            <div>
              <label htmlFor="u-role" className="mb-1.5 block text-sm font-medium">
                Peran
              </label>
              <CustomSelect<'user' | 'superadmin'>
                id="u-role"
                value={newRole}
                onChange={setNewRole}
                ariaLabel="Peran"
                options={[
                  { value: 'user', label: 'User (ruang terpisah users/nama)' },
                  { value: 'superadmin', label: 'Super Admin' },
                ]}
              />
            </div>
            <div>
              <label htmlFor="u-quota" className="mb-1.5 block text-sm font-medium">
                Kuota penyimpanan (GB)
              </label>
              <input
                id="u-quota"
                type="number"
                step="0.5"
                min={newRole === 'user' ? '0.5' : '0'}
                className="input"
                value={newQuotaGB}
                onChange={(ev) => setNewQuotaGB(ev.target.value)}
                required={newRole === 'user'}
              />
              <p className="mt-1 mb-0 text-xs text-[var(--text-muted)]">
                User biasa hanya melihat ukuran kuota ini di Web UI dan Windows Explorer (E:).
              </p>
            </div>
            {modalError && <p className="m-0 text-xs text-[var(--danger)]">{modalError}</p>}
            <div className="mt-2 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
              <button type="button" className="btn" onClick={() => setCreateOpen(false)} disabled={busy}>
                Batal
              </button>
              <button type="submit" className="btn btn-primary" disabled={busy}>
                {busy ? 'Membuat...' : 'Buat user'}
              </button>
            </div>
          </form>
        </ModalFrame>
      )}

      {quotaTarget && (
        <ModalFrame title={`Ubah kuota: ${quotaTarget.username}`} onClose={() => setQuotaTarget(null)}>
          <form
            className="flex flex-col gap-3.5"
            onSubmit={async (ev) => {
              ev.preventDefault();
              const gbVal = parseFloat(editQuotaGB);
              if (quotaTarget.role === 'user' && (!Number.isFinite(gbVal) || gbVal <= 0)) {
                setModalError('Kuota user biasa wajib lebih dari 0 GB.');
                return;
              }
              setBusy(true);
              setModalError('');
              try {
                await adminUpdateUserQuota(
                  quotaTarget.user_id,
                  Number.isFinite(gbVal) && gbVal > 0 ? Math.round(gbVal * GB) : 0,
                );
                setQuotaTarget(null);
                await onRefresh();
              } catch (err) {
                setModalError(err instanceof Error ? err.message : 'Gagal mengubah kuota.');
              } finally {
                setBusy(false);
              }
            }}
          >
            <div>
              <label htmlFor="q-gb" className="mb-1.5 block text-sm font-medium">
                Batas penyimpanan baru (GB)
              </label>
              <input
                id="q-gb"
                type="number"
                step="0.5"
                min={quotaTarget.role === 'user' ? '0.5' : '0'}
                className="input"
                value={editQuotaGB}
                onChange={(ev) => setEditQuotaGB(ev.target.value)}
                required
                autoFocus
              />
              <p className="mt-1 mb-0 text-xs text-[var(--text-muted)]">
                Saat ini terpakai {formatBytes(quotaTarget.used_bytes)}.
                {quotaTarget.role === 'superadmin' ? ' Isi 0 untuk mengikuti disk hosting.' : ''}
              </p>
            </div>
            {modalError && <p className="m-0 text-xs text-[var(--danger)]">{modalError}</p>}
            <div className="mt-2 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
              <button type="button" className="btn" onClick={() => setQuotaTarget(null)} disabled={busy}>
                Batal
              </button>
              <button type="submit" className="btn btn-primary" disabled={busy}>
                {busy ? 'Menyimpan...' : 'Simpan kuota'}
              </button>
            </div>
          </form>
        </ModalFrame>
      )}

      {resetTarget && (
        <ModalFrame title={`Reset password: ${resetTarget.username}`} onClose={() => setResetTarget(null)}>
          <form
            className="flex flex-col gap-3.5"
            autoComplete="off"
            onSubmit={async (ev) => {
              ev.preventDefault();
              setBusy(true);
              setModalError('');
              try {
                await adminResetUserPassword(resetTarget.user_id, resetPassword);
                setResetTarget(null);
              } catch (err) {
                setModalError(err instanceof Error ? err.message : 'Gagal reset password.');
              } finally {
                setBusy(false);
              }
            }}
          >
            <p className="m-0 text-xs text-[var(--text-muted)]">
              Semua sesi dan token perangkat lama milik {resetTarget.username} akan dicabut sehingga wajib login ulang.
            </p>
            <div>
              <label htmlFor="rp-pass" className="mb-1.5 block text-sm font-medium">
                Password baru (minimal 8 karakter)
              </label>
              <input
                id="rp-pass"
                name="reset_account_password"
                type="password"
                className="input"
                autoComplete="new-password"
                value={resetPassword}
                onChange={(ev) => setResetPassword(ev.target.value)}
                required
                minLength={8}
                autoFocus
              />
            </div>
            {modalError && <p className="m-0 text-xs text-[var(--danger)]">{modalError}</p>}
            <div className="mt-2 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
              <button type="button" className="btn" onClick={() => setResetTarget(null)} disabled={busy}>
                Batal
              </button>
              <button type="submit" className="btn btn-primary" disabled={busy}>
                {busy ? 'Menyimpan...' : 'Reset password'}
              </button>
            </div>
          </form>
        </ModalFrame>
      )}

      {deleteTarget && (
        <ModalFrame title={`Hapus user: ${deleteTarget.username}`} onClose={() => setDeleteTarget(null)}>
          <p className="mt-0 mb-3 text-sm text-[var(--text-muted)]">
            Akun <strong className="text-[var(--text)]">{deleteTarget.username}</strong> akan dihapus dan semua sesi perangkatnya dicabut.
          </p>
          {deleteTarget.root_prefix && (
            <label className="mb-3 flex min-h-[44px] items-center gap-2.5 text-sm">
              <input
                type="checkbox"
                className="h-4 w-4"
                checked={deleteFiles}
                onChange={(ev) => setDeleteFiles(ev.target.checked)}
              />
              <span>Pindahkan juga semua file di {deleteTarget.root_prefix} ke Sampah</span>
            </label>
          )}
          {modalError && <p className="mb-3 mt-0 text-xs text-[var(--danger)]">{modalError}</p>}
          <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
            <button type="button" className="btn" onClick={() => setDeleteTarget(null)} disabled={busy}>
              Batal
            </button>
            <button
              type="button"
              className="btn btn-danger"
              disabled={busy}
              onClick={async () => {
                setBusy(true);
                setModalError('');
                try {
                  await adminDeleteUser(deleteTarget.user_id, deleteFiles);
                  setDeleteTarget(null);
                  await onRefresh();
                } catch (err) {
                  setModalError(err instanceof Error ? err.message : 'Gagal menghapus user.');
                } finally {
                  setBusy(false);
                }
              }}
            >
              {busy ? 'Menghapus...' : 'Hapus user'}
            </button>
          </div>
        </ModalFrame>
      )}
    </div>
  );
}
