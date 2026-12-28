import type {
  AuditLogItem,
  DeviceItem,
  FileItem,
  ManagedUser,
  ReceivedShareItem,
  ShareBootstrap,
  ShareLinkItem,
  StorageQuota,
  TrashItem,
  UserProfile,
} from './types';

const TOKEN_KEY = 'cd_token';

export class ApiError extends Error {
  status: number;
  code?: string;
  constructor(status: number, message: string, code?: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

export function getToken(): string {
  try {
    return localStorage.getItem(TOKEN_KEY) || '';
  } catch {
    return '';
  }
}

export function setToken(token: string) {
  try {
    if (token) {
      localStorage.setItem(TOKEN_KEY, token);
    } else {
      localStorage.removeItem(TOKEN_KEY);
    }
  } catch {
    // Ignore storage errors in restricted contexts.
  }
}

async function parseErrorInfo(res: Response): Promise<{ message: string; code?: string }> {
  const ct = res.headers.get('content-type') || '';
  if (ct.includes('application/json')) {
    const data = await res.json().catch(() => null);
    if (data?.error?.message) {
      return { message: String(data.error.message), code: data?.error?.code ? String(data.error.code) : undefined };
    }
    if (data?.message) return { message: String(data.message) };
  }
  const text = await res.text().catch(() => '');
  return { message: text.trim() || `HTTP ${res.status}` };
}

async function request<T>(path: string, init: RequestInit = {}, auth = true): Promise<T> {
  const headers = new Headers(init.headers);
  if (auth) {
    const token = getToken();
    if (token) headers.set('Authorization', `Bearer ${token}`);
  }
  const res = await fetch(path, { ...init, headers });
  if (!res.ok) {
    const info = await parseErrorInfo(res);
    throw new ApiError(res.status, info.message, info.code);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

// XHR is used instead of fetch because upload byte progress events require XMLHttpRequest.
export function uploadWithProgress(
  url: string,
  formData: FormData,
  opts: {
    auth?: boolean;
    onProgress?: (loaded: number, total: number) => void;
  } = {},
): { promise: Promise<unknown>; abort: () => void } {
  const xhr = new XMLHttpRequest();
  const promise = new Promise<unknown>((resolve, reject) => {
    xhr.open('POST', url, true);
    if (opts.auth) {
      const token = getToken();
      if (token) xhr.setRequestHeader('Authorization', `Bearer ${token}`);
    }
    xhr.upload.onprogress = (ev) => {
      if (ev.lengthComputable && opts.onProgress) {
        opts.onProgress(ev.loaded, ev.total);
      }
    };
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        try {
          resolve(xhr.responseText ? JSON.parse(xhr.responseText) : null);
        } catch {
          resolve(null);
        }
        return;
      }
      let msg = xhr.responseText || `HTTP ${xhr.status}`;
      try {
        const parsed = JSON.parse(xhr.responseText);
        if (parsed?.error?.message) msg = parsed.error.message;
      } catch {
        // Keep raw response text.
      }
      reject(new ApiError(xhr.status, msg));
    };
    xhr.onerror = () => reject(new ApiError(0, 'Koneksi upload terputus.'));
    xhr.onabort = () => reject(new ApiError(0, 'Upload dibatalkan.'));
    xhr.send(formData);
  });
  return { promise, abort: () => xhr.abort() };
}

function getWebClientId(username: string): string {
  const key = `cd_client_id:${username.trim().toLowerCase()}`;
  try {
    const existing = localStorage.getItem(key);
    if (existing && existing.startsWith('web-')) return existing;
    const raw =
      typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
        ? crypto.randomUUID().replace(/-/g, '').slice(0, 12)
        : Math.random().toString(36).slice(2, 14);
    const id = `web-${raw}`;
    localStorage.setItem(key, id);
    return id;
  } catch {
    return `web-${Math.random().toString(36).slice(2, 14)}`;
  }
}

function detectWebDeviceName(): string {
  const ua = typeof navigator !== 'undefined' ? navigator.userAgent : '';
  const browser = ua.includes('Edg/')
    ? 'Edge'
    : ua.includes('Chrome/') && !ua.includes('Edg/')
      ? 'Chrome'
      : ua.includes('Firefox/')
        ? 'Firefox'
        : ua.includes('Safari/') && !ua.includes('Chrome/')
          ? 'Safari'
          : 'Browser';
  const os = ua.includes('Windows')
    ? 'Windows'
    : ua.includes('Android')
      ? 'Android'
      : /iPhone|iPad|iPod/.test(ua)
        ? 'iOS'
        : ua.includes('Mac OS X')
          ? 'macOS'
          : ua.includes('Linux')
            ? 'Linux'
            : 'Web';
  return `${browser} di ${os}`;
}

export async function loginAdmin(username: string, password: string, totpCode?: string): Promise<string> {
  const data = await request<{ access_token: string }>(
    '/api/v1/auth/login',
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        username,
        password,
        client_id: getWebClientId(username),
        device_name: detectWebDeviceName(),
        totp_code: totpCode || undefined,
      }),
    },
    false,
  );
  setToken(data.access_token);
  return data.access_token;
}

export async function fetchDevices(): Promise<DeviceItem[]> {
  const data = await request<{ devices?: DeviceItem[] }>('/api/v1/devices');
  return Array.isArray(data.devices) ? data.devices : [];
}

export async function revokeDevice(clientId: string): Promise<void> {
  await request(`/api/v1/devices/${encodeURIComponent(clientId)}`, { method: 'DELETE' });
}

export async function fetchAuditLogs(limit = 200): Promise<AuditLogItem[]> {
  const data = await request<{ logs?: AuditLogItem[] }>(`/api/v1/admin/audit?limit=${limit}`);
  return Array.isArray(data.logs) ? data.logs : [];
}

export async function fetchTOTPStatus(): Promise<boolean> {
  const data = await request<{ enabled: boolean }>('/api/v1/auth/2fa/status');
  return Boolean(data.enabled);
}

export async function setupTOTP(): Promise<{ secret: string; otpauth_uri: string }> {
  return request('/api/v1/auth/2fa/setup', { method: 'POST' });
}

export async function enableTOTP(code: string): Promise<void> {
  await request('/api/v1/auth/2fa/enable', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ code }),
  });
}

export async function disableTOTP(password: string): Promise<void> {
  await request('/api/v1/auth/2fa/disable', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ password }),
  });
}

export async function logoutAdmin(): Promise<void> {
  try {
    await request('/api/v1/auth/logout', { method: 'POST' });
  } catch {
    // Clear local token even if server session already expired.
  } finally {
    setToken('');
  }
}

export async function fetchMe(): Promise<UserProfile> {
  return request<UserProfile>('/api/v1/auth/me');
}

export async function changeOwnPassword(currentPassword: string, newPassword: string): Promise<void> {
  await request('/api/v1/auth/change-password', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
  });
}

export async function fetchAdminUsers(): Promise<ManagedUser[]> {
  const data = await request<{ users?: ManagedUser[] }>('/api/v1/admin/users');
  return Array.isArray(data.users) ? data.users : [];
}

export async function adminCreateUser(payload: {
  username: string;
  password: string;
  role: 'superadmin' | 'user';
  quota_bytes: number;
}): Promise<UserProfile> {
  return request<UserProfile>('/api/v1/admin/users', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
}

export async function adminUpdateUserQuota(userId: string, quotaBytes: number): Promise<void> {
  await request(`/api/v1/admin/users/${encodeURIComponent(userId)}/quota`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ quota_bytes: quotaBytes }),
  });
}

export async function adminResetUserPassword(userId: string, password: string): Promise<void> {
  await request(`/api/v1/admin/users/${encodeURIComponent(userId)}/password`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ password }),
  });
}

export async function adminDeleteUser(userId: string, deleteFiles: boolean): Promise<void> {
  const q = deleteFiles ? '?delete_files=1' : '';
  await request(`/api/v1/admin/users/${encodeURIComponent(userId)}${q}`, {
    method: 'DELETE',
  });
}

export interface AdminOverview {
  total_users: number;
  suspended_users: number;
  active_files: number;
  active_devices: number;
  disk_total: number;
  disk_used: number;
  disk_free: number;
}

export async function fetchAdminOverview(): Promise<AdminOverview> {
  return request<AdminOverview>('/api/v1/admin/overview');
}

export async function adminSetUserSuspended(userId: string, suspended: boolean): Promise<void> {
  await request(`/api/v1/admin/users/${encodeURIComponent(userId)}/suspend`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ suspended }),
  });
}

export async function adminUpdateUsername(userId: string, username: string): Promise<void> {
  await request(`/api/v1/admin/users/${encodeURIComponent(userId)}/username`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username }),
  });
}

export async function downloadAdminBackupDB(): Promise<void> {
  const url = await fetchAuthenticatedBlobUrl('/api/v1/admin/backup-db');
  const stamp = new Date().toISOString().replace(/[-:T]/g, '').slice(0, 14);
  const a = document.createElement('a');
  a.href = url;
  a.download = `clouddrive-backup-${stamp}.db`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export interface FileCommentItem {
  comment_id: string;
  file_id: string;
  user_id: string;
  username: string;
  body: string;
  created_at: string;
}

export async function fetchFileComments(fileId: string): Promise<FileCommentItem[]> {
  const data = await request<{ comments?: FileCommentItem[] }>(
    `/api/v1/files/${encodeURIComponent(fileId)}/comments`,
  );
  return Array.isArray(data.comments) ? data.comments : [];
}

export async function addFileComment(fileId: string, body: string): Promise<FileCommentItem> {
  return request<FileCommentItem>(`/api/v1/files/${encodeURIComponent(fileId)}/comments`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ body }),
  });
}

export async function deleteFileComment(fileId: string, commentId: string): Promise<void> {
  await request(
    `/api/v1/files/${encodeURIComponent(fileId)}/comments/${encodeURIComponent(commentId)}`,
    { method: 'DELETE' },
  );
}

export async function fetchQuota(): Promise<StorageQuota> {
  return request<StorageQuota>('/api/v1/storage/quota');
}

export async function fetchFiles(): Promise<FileItem[]> {
  const data = await request<{ files?: FileItem[] }>('/api/v1/files');
  return Array.isArray(data.files) ? data.files : [];
}

export async function fetchTrash(): Promise<TrashItem[]> {
  const data = await request<{ files?: TrashItem[] }>('/api/v1/files/trash');
  return Array.isArray(data.files) ? data.files : [];
}

export async function createFile(relPath: string, content = ''): Promise<FileItem> {
  return request<FileItem>('/api/v1/files/create', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ rel_path: relPath, content }),
  });
}

export async function saveFileContent(
  fileId: string,
  content: string,
  baseVersion: number,
): Promise<{ file_id: string; size_bytes: number; version: number }> {
  return request(`/api/v1/files/${encodeURIComponent(fileId)}/content`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ content, base_version: baseVersion }),
  });
}

export async function renameFile(fileId: string, newRelPath: string, baseVersion: number) {
  return request('/api/v1/files/rename', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      file_id: fileId,
      new_rel_path: newRelPath,
      base_version: baseVersion,
    }),
  });
}

export async function deleteFile(fileId: string, baseVersion: number) {
  return request(
    `/api/v1/files/${encodeURIComponent(fileId)}?base_version=${baseVersion}`,
    { method: 'DELETE' },
  );
}

export async function restoreFile(fileId: string) {
  return request(`/api/v1/files/${encodeURIComponent(fileId)}/restore`, { method: 'POST' });
}

export async function purgeFile(fileId: string) {
  return request(`/api/v1/files/${encodeURIComponent(fileId)}/purge`, { method: 'DELETE' });
}

export async function emptyTrash(): Promise<{ purged: number }> {
  return request<{ purged: number }>('/api/v1/files/trash', { method: 'DELETE' });
}

export async function copyFile(fileId: string, destFolder: string) {
  return request('/api/v1/files/copy', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ file_id: fileId, dest_folder: destFolder }),
  });
}

export async function moveFolder(folderPath: string, destFolder: string) {
  return request('/api/v1/folders/move', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ folder_path: folderPath, dest_folder: destFolder }),
  });
}

export async function copyFolder(folderPath: string, destFolder: string) {
  return request('/api/v1/folders/copy', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ folder_path: folderPath, dest_folder: destFolder }),
  });
}

export async function renameFolder(folderPath: string, newName: string) {
  return request<{ renamed: number; folder_path: string }>('/api/v1/folders/rename', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ folder_path: folderPath, new_name: newName }),
  });
}

export async function deleteFolder(folderPath: string) {
  return request<{ deleted: number }>(
    `/api/v1/folders?path=${encodeURIComponent(folderPath)}`,
    { method: 'DELETE' },
  );
}

export async function fetchDocxPreview(fileId: string): Promise<string> {
  const data = await request<{ text: string }>(
    `/api/v1/files/${encodeURIComponent(fileId)}/preview-docx`,
  );
  return data.text || '';
}

export interface ZipEntryItem {
  name: string;
  size_bytes: number;
  is_dir: boolean;
}

export async function fetchZipPreview(fileId: string): Promise<{ entries: ZipEntryItem[]; total: number; truncated: boolean }> {
  return request(`/api/v1/files/${encodeURIComponent(fileId)}/preview-zip`);
}

export async function extractZipFile(fileId: string, destFolder?: string): Promise<{ extracted: number; dest_folder: string }> {
  return request(`/api/v1/files/${encodeURIComponent(fileId)}/extract-zip`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ dest_folder: destFolder || '' }),
  });
}

export async function fetchXlsxPreview(fileId: string): Promise<{ sheet_name: string; rows: string[][] }> {
  return request(`/api/v1/files/${encodeURIComponent(fileId)}/preview-xlsx`);
}

export async function fetchStarred(): Promise<string[]> {
  const data = await request<{ file_ids?: string[] }>('/api/v1/files/stars');
  return Array.isArray(data.file_ids) ? data.file_ids : [];
}

export async function starFile(fileId: string): Promise<void> {
  await request(`/api/v1/files/${encodeURIComponent(fileId)}/star`, { method: 'POST' });
}

export async function unstarFile(fileId: string): Promise<void> {
  await request(`/api/v1/files/${encodeURIComponent(fileId)}/star`, { method: 'DELETE' });
}

export interface FileVersionItem {
  version: number;
  size_bytes: number;
  modified_at: string;
}

export async function fetchFileVersions(fileId: string): Promise<FileVersionItem[]> {
  const data = await request<{ versions?: FileVersionItem[] }>(
    `/api/v1/files/${encodeURIComponent(fileId)}/versions`,
  );
  return Array.isArray(data.versions) ? data.versions : [];
}

export async function restoreFileVersion(
  fileId: string,
  version: number,
): Promise<{ file_id: string; size_bytes: number; version: number }> {
  return request(`/api/v1/files/${encodeURIComponent(fileId)}/versions/${version}/restore`, {
    method: 'POST',
  });
}

export function adminDownloadUrl(fileId: string, inline = false): string {
  const q = new URLSearchParams({ file_id: fileId });
  if (inline) q.set('inline', '1');
  return `/api/v1/files/download?${q.toString()}`;
}

export async function fetchAuthenticatedBlobUrl(url: string): Promise<string> {
  const headers = new Headers();
  const token = getToken();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const res = await fetch(url, { headers, cache: 'no-store' });
  if (!res.ok) throw new ApiError(res.status, (await parseErrorInfo(res)).message);
  const blob = await res.blob();
  return URL.createObjectURL(blob);
}

export async function fetchMediaStreamUrl(fileId: string): Promise<string> {
  const data = await request<{ url: string }>(
    `/api/v1/files/${encodeURIComponent(fileId)}/media-token`,
    { method: 'POST' },
  );
  return data.url;
}

const UPLOAD_SESSIONS_KEY = 'cd_upload_sessions';
const CHUNK_SIZE_BYTES = 4 * 1024 * 1024; // 4 MB

interface StoredUploadSession {
  uploadId: string;
  relPath: string;
  size: number;
  lastModified: number;
  chunkSize: number;
  totalChunks: number;
  savedAt: number;
}

function loadStoredSessions(): Record<string, StoredUploadSession> {
  try {
    const raw = localStorage.getItem(UPLOAD_SESSIONS_KEY);
    if (!raw) return {};
    const parsed = JSON.parse(raw) as Record<string, StoredUploadSession>;
    const cutoff = Date.now() - 24 * 3600 * 1000;
    const kept: Record<string, StoredUploadSession> = {};
    for (const [k, v] of Object.entries(parsed)) {
      if (v && v.savedAt > cutoff) kept[k] = v;
    }
    return kept;
  } catch {
    return {};
  }
}

function saveStoredSession(fp: string, sess: StoredUploadSession | null) {
  try {
    const all = loadStoredSessions();
    if (sess) all[fp] = sess;
    else delete all[fp];
    localStorage.setItem(UPLOAD_SESSIONS_KEY, JSON.stringify(all));
  } catch {
    // Ignore storage quota errors.
  }
}

export function uploadFileResumable(
  file: File,
  targetFolder: string,
  opts: {
    onProgress?: (info: {
      loaded: number;
      total: number;
      percent: number;
      speedBps: number;
      etaSeconds: number;
      resumed: boolean;
    }) => void;
  } = {},
): { promise: Promise<unknown>; abort: () => void } {
  const cleanFolder = targetFolder.replace(/^\/+|\/+$/g, '');
  const relPath = cleanFolder ? `${cleanFolder}/${file.name}` : file.name;
  const fp = `${relPath}|${file.size}|${file.lastModified}`;
  let aborted = false;
  let activeXhr: XMLHttpRequest | null = null;

  const run = async () => {
    const stored = loadStoredSessions()[fp];
    let uploadId = '';
    let chunkSize = CHUNK_SIZE_BYTES;
    let totalChunks = Math.max(1, Math.ceil(file.size / CHUNK_SIZE_BYTES));
    const received = new Set<number>();
    let resumed = false;

    if (stored) {
      try {
        const st = await request<{
          status: string;
          chunk_size?: number;
          total_chunks?: number;
          received_chunks?: number[];
        }>(`/api/v1/upload/status/${encodeURIComponent(stored.uploadId)}`);
        if (st.status === 'in_progress') {
          uploadId = stored.uploadId;
          chunkSize = st.chunk_size || stored.chunkSize;
          totalChunks = st.total_chunks || stored.totalChunks;
          for (const idx of st.received_chunks || []) received.add(idx);
          resumed = received.size > 0;
        } else {
          saveStoredSession(fp, null);
        }
      } catch {
        saveStoredSession(fp, null);
      }
    }

    if (!uploadId) {
      const init = await request<{
        status: string;
        upload_id?: string;
        chunk_size?: number;
        total_chunks?: number;
      }>('/api/v1/upload/init', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          rel_path: relPath,
          expected_size: file.size,
          base_version: 0,
          chunk_size: CHUNK_SIZE_BYTES,
        }),
      });
      if (init.status === 'already_exists') {
        opts.onProgress?.({
          loaded: file.size,
          total: file.size,
          percent: 100,
          speedBps: 0,
          etaSeconds: 0,
          resumed: false,
        });
        return init;
      }
      uploadId = init.upload_id || '';
      chunkSize = init.chunk_size || CHUNK_SIZE_BYTES;
      totalChunks = init.total_chunks || Math.max(1, Math.ceil(file.size / chunkSize));
      saveStoredSession(fp, {
        uploadId,
        relPath,
        size: file.size,
        lastModified: file.lastModified,
        chunkSize,
        totalChunks,
        savedAt: Date.now(),
      });
    }

    let baseBytes = 0;
    for (const idx of received) {
      const start = idx * chunkSize;
      const end = Math.min(file.size, start + chunkSize);
      baseBytes += Math.max(0, end - start);
    }

    const startTime = Date.now();
    let sessionSent = 0;

    const emit = (currentChunkLoaded: number) => {
      const totalLoaded = Math.min(file.size, baseBytes + sessionSent + currentChunkLoaded);
      const elapsedSec = Math.max(0.25, (Date.now() - startTime) / 1000);
      const speedBps = (sessionSent + currentChunkLoaded) / elapsedSec;
      const remaining = Math.max(0, file.size - totalLoaded);
      const etaSeconds = speedBps > 0 ? Math.ceil(remaining / speedBps) : 0;
      const percent = file.size > 0 ? Math.min(99, Math.round((totalLoaded / file.size) * 100)) : 100;
      opts.onProgress?.({ loaded: totalLoaded, total: file.size, percent, speedBps, etaSeconds, resumed });
    };

    emit(0);

    for (let idx = 0; idx < totalChunks; idx++) {
      if (aborted) throw new ApiError(0, 'Upload dibatalkan.');
      if (received.has(idx)) continue;

      const start = idx * chunkSize;
      const end = Math.min(file.size, start + chunkSize);
      const slice = file.slice(start, end);

      await new Promise<void>((resolve, reject) => {
        const xhr = new XMLHttpRequest();
        activeXhr = xhr;
        xhr.open(
          'PUT',
          `/api/v1/upload/chunk/${encodeURIComponent(uploadId)}?index=${idx}`,
          true,
        );
        const token = getToken();
        if (token) xhr.setRequestHeader('Authorization', `Bearer ${token}`);
        xhr.upload.onprogress = (ev) => {
          if (ev.lengthComputable) emit(ev.loaded);
        };
        xhr.onload = () => {
          activeXhr = null;
          if (xhr.status >= 200 && xhr.status < 300) {
            sessionSent += slice.size;
            emit(0);
            resolve();
            return;
          }
          let msg = xhr.responseText || `HTTP ${xhr.status}`;
          try {
            const parsed = JSON.parse(xhr.responseText);
            if (parsed?.error?.message) msg = parsed.error.message;
          } catch {
            // Keep raw response text.
          }
          reject(new ApiError(xhr.status, msg));
        };
        xhr.onerror = () => {
          activeXhr = null;
          reject(new ApiError(0, 'Koneksi terputus. Pilih ulang file yang sama untuk melanjutkan.'));
        };
        xhr.onabort = () => {
          activeXhr = null;
          reject(new ApiError(0, 'Upload dibatalkan.'));
        };
        xhr.send(slice);
      });
    }

    const done = await request('/api/v1/upload/complete', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        upload_id: uploadId,
        total_chunks: totalChunks,
      }),
    });
    saveStoredSession(fp, null);
    opts.onProgress?.({
      loaded: file.size,
      total: file.size,
      percent: 100,
      speedBps: 0,
      etaSeconds: 0,
      resumed,
    });
    return done;
  };

  return {
    promise: run(),
    abort: () => {
      aborted = true;
      activeXhr?.abort();
    },
  };
}

export async function downloadSelectedZip(fileIds: string[]): Promise<void> {
  const headers = new Headers({ 'Content-Type': 'application/json' });
  const token = getToken();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const res = await fetch('/api/v1/files/download-zip', {
    method: 'POST',
    headers,
    body: JSON.stringify({ file_ids: fileIds }),
  });
  if (!res.ok) throw new ApiError(res.status, (await parseErrorInfo(res)).message);
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = 'clouddrive-selected.zip';
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export async function fetchAuthenticatedText(url: string): Promise<string> {
  const headers = new Headers();
  const token = getToken();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const res = await fetch(url, { headers, cache: 'no-store' });
  if (!res.ok) throw new ApiError(res.status, (await parseErrorInfo(res)).message);
  return res.text();
}

export async function fetchShares(): Promise<ShareLinkItem[]> {
  const data = await request<{ shares?: ShareLinkItem[] }>('/api/v1/shares');
  return Array.isArray(data.shares) ? data.shares : [];
}

export async function createShare(payload: {
  file_id?: string;
  folder_path?: string;
  permission: 'viewer' | 'editor';
  allow_upload: boolean;
  password?: string;
  expires_in_hours?: number;
  max_downloads?: number;
}): Promise<ShareLinkItem> {
  return request<ShareLinkItem>('/api/v1/shares', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
}

export async function updateShare(
  shareId: string,
  payload: { permission?: 'viewer' | 'editor'; password?: string; remove_password?: boolean },
): Promise<void> {
  await request(`/api/v1/shares/${encodeURIComponent(shareId)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
}

export async function revokeShare(shareId: string): Promise<void> {
  await request(`/api/v1/shares/${encodeURIComponent(shareId)}`, { method: 'DELETE' });
}

export async function claimShare(cfg: ShareBootstrap): Promise<{ saved: boolean; reason?: string }> {
  const params = new URLSearchParams(cfg.query);
  return request('/api/v1/shares/claim', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      token: cfg.token,
      exp: params.get('exp') || '',
      sig: params.get('sig') || '',
    }),
  });
}

export async function fetchReceivedShares(): Promise<ReceivedShareItem[]> {
  const data = await request<{ shares?: ReceivedShareItem[] }>('/api/v1/shares/received');
  return Array.isArray(data.shares) ? data.shares : [];
}

export async function removeReceivedShare(shareId: string): Promise<void> {
  await request(`/api/v1/shares/received/${encodeURIComponent(shareId)}`, { method: 'DELETE' });
}

export function shareUrl(cfg: ShareBootstrap, suffix: string, extra?: Record<string, string>): string {
  const params = new URLSearchParams(cfg.query);
  if (extra) {
    Object.entries(extra).forEach(([k, v]) => {
      if (v) params.set(k, v);
    });
  }
  return `/s/${encodeURIComponent(cfg.token)}${suffix}?${params.toString()}`;
}

export async function fetchShareData(cfg: ShareBootstrap): Promise<{
  is_folder: boolean;
  permission: 'viewer' | 'editor';
  name?: string;
  owner_username?: string;
  updated_by?: string;
  updated_at?: string;
  folders?: string[];
  file?: FileItem;
  files?: FileItem[];
}> {
  return request(shareUrl(cfg, '/data'), {}, false);
}

export async function shareCreateFile(cfg: ShareBootstrap, relPath: string, content = '') {
  return request<FileItem>(
    shareUrl(cfg, '/create'),
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ rel_path: relPath, content }),
    },
    false,
  );
}

export async function shareSaveContent(
  cfg: ShareBootstrap,
  fileId: string,
  content: string,
  baseVersion: number,
): Promise<{ file_id: string; size_bytes: number; version: number }> {
  return request(
    shareUrl(cfg, '/content'),
    {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ file_id: fileId, content, base_version: baseVersion }),
    },
    false,
  );
}

export async function shareRenameFile(
  cfg: ShareBootstrap,
  fileId: string,
  newRelPath: string,
  baseVersion: number,
) {
  return request(
    shareUrl(cfg, '/rename'),
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        file_id: fileId,
        new_rel_path: newRelPath,
        base_version: baseVersion,
      }),
    },
    false,
  );
}

export async function shareDeleteFile(cfg: ShareBootstrap, fileId: string) {
  return request(shareUrl(cfg, '/delete', { file_id: fileId }), { method: 'DELETE' }, false);
}

export async function shareRenameFolder(cfg: ShareBootstrap, folderPath: string, newName: string) {
  return request(
    shareUrl(cfg, '/rename-folder'),
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ folder_path: folderPath, new_name: newName }),
    },
    false,
  );
}

export async function shareDeleteFolder(cfg: ShareBootstrap, folderPath: string) {
  return request(shareUrl(cfg, '/delete-folder', { sub: folderPath }), { method: 'DELETE' }, false);
}

export async function shareFetchDocxPreview(cfg: ShareBootstrap, fileId?: string): Promise<string> {
  const data = await request<{ text: string }>(
    shareUrl(cfg, '/preview-docx', fileId ? { file_id: fileId } : undefined),
    {},
    false,
  );
  return data.text || '';
}

export interface InsightFileItem {
  file_id: string;
  rel_path: string;
  size_bytes: number;
  version: number;
  updated_at?: string;
}

export interface CategoryStatItem {
  key: 'video' | 'image' | 'doc' | 'other';
  label: string;
  count: number;
  size_bytes: number;
}

export interface DuplicateGroupItem {
  sha256: string;
  size_bytes: number;
  wasted_bytes: number;
  files: InsightFileItem[];
}

export interface StorageInsightsResponse {
  total_files: number;
  total_bytes: number;
  total_wasted_bytes: number;
  breakdown: CategoryStatItem[];
  largest_files: InsightFileItem[];
  duplicates: DuplicateGroupItem[];
}

export function adminThumbUrl(fileId: string): string {
  return `/api/v1/files/${encodeURIComponent(fileId)}/thumb`;
}

export async function fetchStorageInsights(): Promise<StorageInsightsResponse> {
  return request<StorageInsightsResponse>('/api/v1/storage/insights', {}, true);
}

export interface ClientReleaseInfo {
  version: string;
  release_url: string;
  installer_url: string;
  installer_name: string;
  installer_size: number;
}

export async function fetchClientLatest(): Promise<ClientReleaseInfo> {
  return request<ClientReleaseInfo>('/api/v1/client/latest', {}, true);
}
