import { useEffect, useState } from 'react';

export function NetworkBanner() {
  const [status, setStatus] = useState<'online' | 'offline' | 'back'>(() =>
    typeof navigator !== 'undefined' && !navigator.onLine ? 'offline' : 'online',
  );

  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | null = null;

    const onOffline = () => {
      if (timer) {
        clearTimeout(timer);
        timer = null;
      }
      setStatus('offline');
    };

    const onOnline = () => {
      setStatus('back');
      if (timer) clearTimeout(timer);
      timer = setTimeout(() => setStatus('online'), 3000);
    };

    window.addEventListener('offline', onOffline);
    window.addEventListener('online', onOnline);
    return () => {
      if (timer) clearTimeout(timer);
      window.removeEventListener('offline', onOffline);
      window.removeEventListener('online', onOnline);
    };
  }, []);

  if (status === 'online') return null;

  const isOffline = status === 'offline';
  return (
    <div
      role="status"
      aria-live="polite"
      className={`fixed inset-x-0 top-14 z-20 border-b px-3 py-1.5 text-center text-xs font-medium shadow-xs lg:inset-x-auto lg:top-3 lg:left-1/2 lg:-translate-x-1/2 lg:rounded-full lg:border lg:px-4 lg:py-1.5 ${
        isOffline
          ? 'border-[var(--warn)]/40 bg-[var(--warn-soft)] text-[var(--warn)]'
          : 'border-[var(--ok)]/40 bg-[var(--ok-soft)] text-[var(--ok)]'
      }`}
    >
      {isOffline ? 'Anda sedang offline' : 'Kembali online'}
    </div>
  );
}
