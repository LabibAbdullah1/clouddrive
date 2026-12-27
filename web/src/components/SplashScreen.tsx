import { useEffect, useState } from 'react';
import { IconCloud } from '../lib/icons';

const SPLASH_KEY = 'cd_splash_shown';

export function SplashScreen() {
  const [phase, setPhase] = useState<'visible' | 'fading' | 'done'>(() => {
    try {
      return sessionStorage.getItem(SPLASH_KEY) === '1' ? 'done' : 'visible';
    } catch {
      return 'visible';
    }
  });

  useEffect(() => {
    if (phase !== 'visible') return;
    try {
      sessionStorage.setItem(SPLASH_KEY, '1');
    } catch {
      // Ignore storage errors.
    }
    const fadeTimer = setTimeout(() => setPhase('fading'), 2700);
    const doneTimer = setTimeout(() => setPhase('done'), 3000);
    return () => {
      clearTimeout(fadeTimer);
      clearTimeout(doneTimer);
    };
  }, [phase]);

  if (phase === 'done') return null;

  return (
    <div
      aria-hidden="true"
      className={`fixed inset-0 z-[100] flex flex-col items-center justify-center gap-4 bg-[var(--bg)] text-[var(--text)] transition-opacity duration-250 ${
        phase === 'fading' ? 'pointer-events-none opacity-0' : 'opacity-100'
      }`}
    >
      <span className="inline-flex h-14 w-14 items-center justify-center rounded-2xl bg-[var(--accent)] text-[var(--accent-text)] shadow-[var(--shadow-overlay)]">
        <IconCloud size={30} />
      </span>
      <span className="text-base font-semibold tracking-tight">CloudDrive</span>
      <div className="relative h-1 w-28 overflow-hidden rounded-full bg-[var(--border)]">
        <div className="splash-bar absolute inset-y-0 left-0 w-1/2 rounded-full bg-[var(--accent)]" />
      </div>
    </div>
  );
}
