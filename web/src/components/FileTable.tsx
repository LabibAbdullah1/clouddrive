import { formatBytes, formatDate } from '../lib/format';
import {
  IconDownload,
  IconEdit,
  IconFile,
  IconFolder,
  IconShare,
  IconTrash,
} from '../lib/icons';
import type { DirEntry, FileItem } from '../lib/types';

export function FileTable({
  entries,
  canEdit,
  canShare,
  onOpenFolder,
  onOpenFile,
  onDownload,
  onRename,
  onShareFile,
  onShareFolder,
  onDelete,
}: {
  entries: DirEntry[];
  canEdit: boolean;
  canShare: boolean;
  onOpenFolder: (path: string) => void;
  onOpenFile: (file: FileItem) => void;
  onDownload: (file: FileItem) => void;
  onRename?: (file: FileItem) => void;
  onShareFile?: (file: FileItem) => void;
  onShareFolder?: (path: string) => void;
  onDelete?: (file: FileItem) => void;
}) {
  return (
    <div className="surface-card overflow-hidden">
      {/* Desktop & tablet table */}
      <div className="hidden overflow-x-auto sm:block">
        <table className="w-full border-collapse text-left text-sm">
          <thead>
            <tr className="border-b border-[var(--border)] bg-[var(--surface-subtle)] text-xs font-medium text-[var(--text-muted)]">
              <th className="px-4 py-2.5">Nama</th>
              <th className="w-28 px-3 py-2.5">Ukuran</th>
              <th className="hidden w-40 px-3 py-2.5 md:table-cell">Diperbarui</th>
              <th className="w-[260px] px-4 py-2.5 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border)]">
            {entries.map((entry) => {
              if (entry.kind === 'folder') {
                return (
                  <tr
                    key={`dir:${entry.path}`}
                    className="transition-colors hover:bg-[var(--surface-subtle)]"
                  >
                    <td className="px-4 py-2.5">
                      <button
                        type="button"
                        onClick={() => onOpenFolder(entry.path)}
                        className="flex w-full items-center gap-2.5 text-left font-medium text-[var(--text)]"
                      >
                        <IconFolder size={18} className="shrink-0 text-[var(--accent)]" />
                        <span className="truncate">{entry.name}</span>
                      </button>
                    </td>
                    <td className="px-3 py-2.5 text-xs text-[var(--text-muted)]">
                      {entry.count} item
                    </td>
                    <td className="hidden px-3 py-2.5 text-xs text-[var(--text-muted)] md:table-cell">
                      Folder
                    </td>
                    <td className="px-4 py-2.5">
                      <div className="flex items-center justify-end gap-1.5">
                        <button
                          type="button"
                          className="btn min-h-[34px] px-3 text-xs"
                          onClick={() => onOpenFolder(entry.path)}
                        >
                          Buka
                        </button>
                        {canShare && onShareFolder && (
                          <button
                            type="button"
                            className="btn btn-primary min-h-[34px] px-3 text-xs"
                            onClick={() => onShareFolder(entry.path)}
                          >
                            Bagikan
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                );
              }

              const f = entry.file;
              return (
                <tr
                  key={`file:${f.file_id}`}
                  className="transition-colors hover:bg-[var(--surface-subtle)]"
                >
                  <td className="px-4 py-2.5">
                    <button
                      type="button"
                      onClick={() => onOpenFile(f)}
                      className="flex w-full min-w-0 items-center gap-2.5 text-left font-medium text-[var(--text)]"
                    >
                      <IconFile size={18} className="shrink-0 text-[var(--text-muted)]" />
                      <span className="truncate">{entry.name}</span>
                    </button>
                  </td>
                  <td className="px-3 py-2.5 text-xs text-[var(--text-muted)]">
                    {formatBytes(f.size_bytes)}
                  </td>
                  <td className="hidden px-3 py-2.5 text-xs text-[var(--text-muted)] md:table-cell">
                    {formatDate(f.updated_at)}
                  </td>
                  <td className="px-4 py-2.5">
                    <div className="flex items-center justify-end gap-1">
                      <button
                        type="button"
                        className="btn min-h-[34px] px-2.5 text-xs"
                        onClick={() => onOpenFile(f)}
                      >
                        Buka
                      </button>
                      <button
                        type="button"
                        className="btn btn-ghost min-h-[34px] px-2"
                        onClick={() => onDownload(f)}
                        aria-label={`Download ${entry.name}`}
                        title="Download"
                      >
                        <IconDownload size={16} />
                      </button>
                      {canEdit && onRename && (
                        <button
                          type="button"
                          className="btn btn-ghost min-h-[34px] px-2"
                          onClick={() => onRename(f)}
                          aria-label={`Ubah nama ${entry.name}`}
                          title="Ubah nama"
                        >
                          <IconEdit size={16} />
                        </button>
                      )}
                      {canShare && onShareFile && (
                        <button
                          type="button"
                          className="btn btn-ghost min-h-[34px] px-2 text-[var(--accent)]"
                          onClick={() => onShareFile(f)}
                          aria-label={`Bagikan ${entry.name}`}
                          title="Bagikan"
                        >
                          <IconShare size={16} />
                        </button>
                      )}
                      {canEdit && onDelete && (
                        <button
                          type="button"
                          className="btn btn-ghost min-h-[34px] px-2 text-[var(--danger)]"
                          onClick={() => onDelete(f)}
                          aria-label={`Hapus ${entry.name}`}
                          title="Hapus"
                        >
                          <IconTrash size={16} />
                        </button>
                      )}
                    </div>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>

      {/* Mobile stacked cards */}
      <ul className="m-0 divide-y divide-[var(--border)] p-0 list-none sm:hidden">
        {entries.map((entry) => {
          if (entry.kind === 'folder') {
            return (
              <li key={`m-dir:${entry.path}`} className="p-3.5">
                <div className="flex items-start gap-3">
                  <IconFolder size={20} className="mt-0.5 shrink-0 text-[var(--accent)]" />
                  <div className="min-w-0 flex-1">
                    <button
                      type="button"
                      onClick={() => onOpenFolder(entry.path)}
                      className="w-full break-words text-left text-[15px] font-medium text-[var(--text)]"
                    >
                      {entry.name}
                    </button>
                    <p className="mt-0.5 mb-0 text-xs text-[var(--text-muted)]">
                      Folder · {entry.count} item
                    </p>
                  </div>
                </div>
                <div className="mt-3 flex gap-2">
                  <button
                    type="button"
                    className="btn flex-1 text-sm"
                    onClick={() => onOpenFolder(entry.path)}
                  >
                    Buka
                  </button>
                  {canShare && onShareFolder && (
                    <button
                      type="button"
                      className="btn btn-primary flex-1 text-sm"
                      onClick={() => onShareFolder(entry.path)}
                    >
                      Bagikan
                    </button>
                  )}
                </div>
              </li>
            );
          }

          const f = entry.file;
          return (
            <li key={`m-file:${f.file_id}`} className="p-3.5">
              <div className="flex items-start gap-3">
                <IconFile size={20} className="mt-0.5 shrink-0 text-[var(--text-muted)]" />
                <div className="min-w-0 flex-1">
                  <button
                    type="button"
                    onClick={() => onOpenFile(f)}
                    className="w-full break-words text-left text-[15px] font-medium text-[var(--text)]"
                  >
                    {entry.name}
                  </button>
                  <p className="mt-0.5 mb-0 text-xs text-[var(--text-muted)]">
                    {formatBytes(f.size_bytes)}
                    {f.updated_at ? ` · ${formatDate(f.updated_at)}` : ''}
                  </p>
                </div>
              </div>
              <div className="mt-3 flex flex-wrap gap-2">
                <button
                  type="button"
                  className="btn flex-1 text-sm"
                  onClick={() => onOpenFile(f)}
                >
                  Buka
                </button>
                <button
                  type="button"
                  className="btn px-3"
                  onClick={() => onDownload(f)}
                  aria-label={`Download ${entry.name}`}
                >
                  <IconDownload size={17} />
                </button>
                {canEdit && onRename && (
                  <button
                    type="button"
                    className="btn px-3"
                    onClick={() => onRename(f)}
                    aria-label={`Ubah nama ${entry.name}`}
                  >
                    <IconEdit size={17} />
                  </button>
                )}
                {canShare && onShareFile && (
                  <button
                    type="button"
                    className="btn px-3 text-[var(--accent)]"
                    onClick={() => onShareFile(f)}
                    aria-label={`Bagikan ${entry.name}`}
                  >
                    <IconShare size={17} />
                  </button>
                )}
                {canEdit && onDelete && (
                  <button
                    type="button"
                    className="btn btn-danger px-3"
                    onClick={() => onDelete(f)}
                    aria-label={`Hapus ${entry.name}`}
                  >
                    <IconTrash size={17} />
                  </button>
                )}
              </div>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
