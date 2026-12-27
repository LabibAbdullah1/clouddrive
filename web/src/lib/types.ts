export type ThemeMode = 'light' | 'dark';
export type ViewMode = 'list' | 'grid';
export type NavSection = 'drive' | 'shared-with-me' | 'shares' | 'trash' | 'security' | 'users' | 'audit';

export interface ReceivedShareItem {
  share_id: string;
  name: string;
  is_folder: boolean;
  permission: 'viewer' | 'editor';
  owner_username: string;
  share_path: string;
  has_password: boolean;
  expires_at?: string | null;
  saved_at: string;
}

export interface DeviceItem {
  client_id: string;
  device_name: string;
  created_at: string;
  last_seen_at?: string;
  is_current: boolean;
}

export interface AuditLogItem {
  log_id: string;
  user_id: string;
  username: string;
  action: string;
  target: string;
  ip_address: string;
  created_at: string;
}

export interface UserProfile {
  user_id: string;
  username: string;
  role: 'superadmin' | 'user';
  root_prefix: string;
  quota_bytes: number;
}

export interface ManagedUser extends UserProfile {
  is_suspended?: boolean;
  file_count: number;
  used_bytes: number;
  created_at: string;
}

export interface FileItem {
  file_id: string;
  rel_path: string;
  name?: string;
  size_bytes: number;
  sha256_hash?: string;
  version: number;
  updated_at?: string;
}

export interface TrashItem {
  file_id: string;
  rel_path: string;
  size_bytes: number;
  version: number;
  deleted_at?: string;
  purge_after?: string;
}

export interface StorageQuota {
  total_bytes: number;
  used_bytes: number;
  free_bytes: number;
}

export interface ShareLinkItem {
  share_id: string;
  file_id: string;
  folder_path: string;
  is_folder: boolean;
  permission: 'viewer' | 'editor';
  allow_upload: boolean;
  rel_path?: string;
  share_path: string;
  token_prefix: string;
  has_password: boolean;
  download_count?: number;
  max_downloads?: number;
  expires_at?: string | null;
  created_at?: string;
}

export interface ShareBootstrap {
  token: string;
  query: string;
  isFolder: boolean;
  permission: 'viewer' | 'editor';
  name: string;
  fileId: string;
  relPath: string;
  sizeBytes: number;
}

export interface UploadProgressItem {
  id: string;
  name: string;
  loaded: number;
  total: number;
  percent: number;
  speedBps?: number;
  etaSeconds?: number;
  resumed?: boolean;
  status: 'uploading' | 'done' | 'error';
  error?: string;
  abort?: () => void;
}

export interface FolderEntry {
  kind: 'folder';
  name: string;
  path: string;
  count: number;
  sizeBytes: number;
}

export interface FileEntry {
  kind: 'file';
  name: string;
  path: string;
  file: FileItem;
}

export type DirEntry = FolderEntry | FileEntry;

declare global {
  interface Window {
    __CLOUDDRIVE_SHARE__?: ShareBootstrap;
  }
}
