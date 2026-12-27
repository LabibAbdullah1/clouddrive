import { useRef } from 'react';

const LONG_PRESS_MS = 280;
const MOVE_TOLERANCE_PX = 10;
const SUPPRESS_CLICK_WINDOW_MS = 350;

export function createLongPressHandlers() {
  return {
    timer: null as ReturnType<typeof setTimeout> | null,
    startX: 0,
    startY: 0,
    firedAt: 0,
    targetKey: '',
  };
}

export function useLongPressController() {
  const stateRef = useRef(createLongPressHandlers());

  const clear = () => {
    if (stateRef.current.timer) {
      clearTimeout(stateRef.current.timer);
      stateRef.current.timer = null;
    }
  };

  const bind = (onLongPress: () => void, enabled = true, targetKey = '') => ({
    onTouchStart: (ev: React.TouchEvent) => {
      if (!enabled || ev.touches.length !== 1) return;
      clear();
      // Always reset any stale fired state on a fresh touch so subsequent taps are never swallowed.
      stateRef.current.firedAt = 0;
      stateRef.current.targetKey = targetKey;
      stateRef.current.startX = ev.touches[0].clientX;
      stateRef.current.startY = ev.touches[0].clientY;
      stateRef.current.timer = setTimeout(() => {
        stateRef.current.firedAt = Date.now();
        stateRef.current.timer = null;
        try {
          navigator.vibrate?.(10);
        } catch {
          // Ignore unsupported vibrate API.
        }
        onLongPress();
      }, LONG_PRESS_MS);
    },
    onTouchMove: (ev: React.TouchEvent) => {
      if (!stateRef.current.timer || ev.touches.length !== 1) return;
      const dx = Math.abs(ev.touches[0].clientX - stateRef.current.startX);
      const dy = Math.abs(ev.touches[0].clientY - stateRef.current.startY);
      if (dx > MOVE_TOLERANCE_PX || dy > MOVE_TOLERANCE_PX) {
        clear();
      }
    },
    onTouchEnd: () => clear(),
    onTouchCancel: () => clear(),
    onContextMenu: (ev: React.MouseEvent) => {
      if (enabled && stateRef.current.firedAt > 0 && Date.now() - stateRef.current.firedAt < SUPPRESS_CLICK_WINDOW_MS) {
        ev.preventDefault();
      }
    },
  });

  const consumeFired = (targetKey = ''): boolean => {
    const { firedAt, targetKey: firedKey } = stateRef.current;
    if (firedAt === 0) return false;
    stateRef.current.firedAt = 0;
    stateRef.current.targetKey = '';
    if (targetKey && firedKey && targetKey !== firedKey) return false;
    return Date.now() - firedAt < SUPPRESS_CLICK_WINDOW_MS;
  };

  return { bind, consumeFired };
}
