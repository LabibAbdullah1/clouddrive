import { useEffect } from 'react';

let lockCount = 0;
let prevHtmlOverflow = '';
let prevHtmlOverscroll = '';
let prevBodyOverflow = '';
let prevBodyOverscroll = '';

export function useBodyScrollLock(locked: boolean) {
  useEffect(() => {
    if (!locked || typeof document === 'undefined') return;
    const html = document.documentElement;
    const body = document.body;

    if (lockCount === 0) {
      prevHtmlOverflow = html.style.overflow;
      prevHtmlOverscroll = html.style.overscrollBehaviorY;
      prevBodyOverflow = body.style.overflow;
      prevBodyOverscroll = body.style.overscrollBehaviorY;
      html.style.overflow = 'hidden';
      html.style.overscrollBehaviorY = 'none';
      body.style.overflow = 'hidden';
      body.style.overscrollBehaviorY = 'none';
    }
    lockCount += 1;

    return () => {
      lockCount = Math.max(0, lockCount - 1);
      if (lockCount === 0) {
        html.style.overflow = prevHtmlOverflow;
        html.style.overscrollBehaviorY = prevHtmlOverscroll;
        body.style.overflow = prevBodyOverflow;
        body.style.overscrollBehaviorY = prevBodyOverscroll;
      }
    };
  }, [locked]);
}
