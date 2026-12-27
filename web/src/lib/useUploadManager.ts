import { useCallback, useEffect, useRef, useState } from 'react';
import { uploadFileResumable, uploadWithProgress } from './api';
import { joinRelPath } from './format';
import type { UploadProgressItem } from './types';

const RESUMABLE_THRESHOLD = 8 * 1024 * 1024; // 8 MB

export function useUploadManager(onFileUploaded: () => Promise<void> | void) {
  const [uploads, setUploads] = useState<UploadProgressItem[]>([]);
  const onUploadedRef = useRef(onFileUploaded);
  onUploadedRef.current = onFileUploaded;

  // Keep beforeunload warning active across ALL pages while any upload is running.
  useEffect(() => {
    const hasUploading = uploads.some((u) => u.status === 'uploading');
    if (!hasUploading) return;
    const onBeforeUnload = (ev: BeforeUnloadEvent) => {
      ev.preventDefault();
      ev.returnValue = '';
    };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [uploads]);

  const enqueueUploads = useCallback((fileList: FileList | File[], baseFolder: string) => {
    const arr = Array.from(fileList);
    if (arr.length === 0) return;

    arr.forEach((file) => {
      const id = `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
      const rel = (file as File & { webkitRelativePath?: string }).webkitRelativePath || '';
      const subDir = rel.includes('/') ? rel.slice(0, rel.lastIndexOf('/')) : '';
      const targetFolder = joinRelPath(baseFolder, subDir);

      if (file.size > RESUMABLE_THRESHOLD) {
        const { promise, abort } = uploadFileResumable(file, targetFolder, {
          onProgress: (info) => {
            setUploads((prev) =>
              prev.map((u) =>
                u.id === id
                  ? {
                      ...u,
                      loaded: info.loaded,
                      total: info.total,
                      percent: info.percent,
                      speedBps: info.speedBps,
                      etaSeconds: info.etaSeconds,
                      resumed: info.resumed,
                    }
                  : u,
              ),
            );
          },
        });
        setUploads((prev) => [
          { id, name: file.name, loaded: 0, total: file.size, percent: 0, status: 'uploading', abort },
          ...prev,
        ]);
        promise
          .then(async () => {
            setUploads((prev) =>
              prev.map((u) =>
                u.id === id
                  ? { ...u, status: 'done', percent: 100, speedBps: 0, etaSeconds: 0, abort: undefined }
                  : u,
              ),
            );
            await onUploadedRef.current();
          })
          .catch((err) => {
            setUploads((prev) =>
              prev.map((u) =>
                u.id === id
                  ? {
                      ...u,
                      status: 'error',
                      error: err instanceof Error ? err.message : 'Upload gagal.',
                      abort: undefined,
                    }
                  : u,
              ),
            );
          });
        return;
      }

      const fd = new FormData();
      fd.append('folder', targetFolder);
      fd.append('file', file);
      const startedAt = Date.now();

      const { promise, abort } = uploadWithProgress('/api/v1/files/upload', fd, {
        auth: true,
        onProgress: (loaded, total) => {
          const percent = total > 0 ? Math.round((loaded / total) * 100) : 0;
          const elapsedSec = Math.max(0.25, (Date.now() - startedAt) / 1000);
          const speedBps = loaded / elapsedSec;
          const etaSeconds = speedBps > 0 ? Math.ceil(Math.max(0, total - loaded) / speedBps) : 0;
          setUploads((prev) =>
            prev.map((u) =>
              u.id === id ? { ...u, loaded, total, percent, speedBps, etaSeconds } : u,
            ),
          );
        },
      });

      setUploads((prev) => [
        { id, name: file.name, loaded: 0, total: file.size, percent: 0, status: 'uploading', abort },
        ...prev,
      ]);

      promise
        .then(async () => {
          setUploads((prev) =>
            prev.map((u) =>
              u.id === id ? { ...u, status: 'done', percent: 100, abort: undefined } : u,
            ),
          );
          await onUploadedRef.current();
        })
        .catch((err) => {
          setUploads((prev) =>
            prev.map((u) =>
              u.id === id
                ? {
                    ...u,
                    status: 'error',
                    error: err instanceof Error ? err.message : 'Upload gagal.',
                    abort: undefined,
                  }
                : u,
            ),
          );
        });
    });
  }, []);

  const dismissUpload = useCallback((id: string) => {
    setUploads((prev) => prev.filter((u) => u.id !== id));
  }, []);

  const clearFinished = useCallback(() => {
    setUploads((prev) => prev.filter((u) => u.status === 'uploading'));
  }, []);

  return { uploads, enqueueUploads, dismissUpload, clearFinished };
}
