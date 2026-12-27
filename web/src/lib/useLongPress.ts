import { useRef } from 'react';

const LONG_PRESS_MS = 450;
const MOVE_TOLERANCE_PX = 10;

export function createLongPressHandlers() {
  return {
    timer: null as ReturnType<typeof setTimeout> | null,
    startX: 0,
    startY: 0,
    fired: false,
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

  const bind = (onLongPress: () => void, enabled = true) => ({
    onTouchStart: (ev: React.TouchEvent) => {
      if (!enabled || ev.touches.length !== 1) return;
      clear();
      stateRef.current.fired = false;
      stateRef.current.startX = ev.touches[0].clientX;
      stateRef.current.startY = ev.touches[0].clientY;
      stateRef.current.timer = setTimeout(() => {
        stateRef.current.fired = true;
        stateRef.current.timer = null;
        try {
          navigator.vibrate?.(18);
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
      if (enabled && stateRef.current.fired) ev.preventDefault();
    },
  });

  const consumeFired = (): boolean => {
    if (stateRef.current.fired) {
      stateRef.current.fired = false;
      return true;
    }
    return false;
  };

  return { bind, consumeFired };
}
