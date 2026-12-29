import { useEffect, useState } from 'react';

const SPLASH_KEY = 'cd_splash_shown';
const CLOUD_PATH = 'M6.5 18h11a4 4 0 0 0 .5-7.97A5.5 5.5 0 0 0 7.3 8.5 3.75 3.75 0 0 0 6.5 18Z';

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
    const fadeTimer = setTimeout(() => {
      try {
        sessionStorage.setItem(SPLASH_KEY, '1');
      } catch {
        // Ignore storage errors.
      }
      setPhase('fading');
    }, 4300);
    const doneTimer = setTimeout(() => setPhase('done'), 4750);
    return () => {
      clearTimeout(fadeTimer);
      clearTimeout(doneTimer);
    };
  }, [phase]);

  if (phase === 'done') return null;

  return (
    <div
      aria-hidden="true"
      className={`fixed inset-0 z-[100] flex flex-col items-center justify-center gap-0 bg-[var(--bg)] text-[var(--text)] transition-opacity duration-[450ms] ease-out ${
        phase === 'fading' ? 'pointer-events-none opacity-0' : 'opacity-100'
      }`}
    >
      <svg
        width={120}
        height={120}
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth={1.6}
        strokeLinecap="round"
        strokeLinejoin="round"
        className="text-[var(--accent)]"
        aria-hidden="true"
      >
        <path d={CLOUD_PATH} pathLength={100} className="splash-cloud-path" />
      </svg>

      <span className="splash-wordmark -mt-4 text-xl font-semibold tracking-tight text-[var(--text)]">
        CloudDrive
      </span>
    </div>
  );
}
