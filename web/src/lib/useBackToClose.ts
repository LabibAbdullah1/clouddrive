import { useEffect, useRef } from 'react';

interface OverlayEntry {
  id: string;
  onClose: () => void;
}

const overlayStack: OverlayEntry[] = [];
let seq = 0;
let listenerAttached = false;

function handleGlobalPopState() {
  const top = overlayStack[overlayStack.length - 1];
  if (!top) return;
  const activeId = (window.history.state as { cd_overlay_id?: string } | null)?.cd_overlay_id;
  // Close topmost overlay whenever its history entry is popped.
  if (activeId !== top.id) {
    overlayStack.pop();
    top.onClose();
  }
}

export function useBackToClose(onClose: () => void, enabled = true) {
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  useEffect(() => {
    if (!enabled || typeof window === 'undefined') return;

    if (!listenerAttached) {
      window.addEventListener('popstate', handleGlobalPopState);
      listenerAttached = true;
    }

    const id = `cd-ov-${++seq}`;
    let closedByPop = false;
    const entry: OverlayEntry = {
      id,
      onClose: () => {
        closedByPop = true;
        onCloseRef.current();
      },
    };

    overlayStack.push(entry);
    try {
      const prevState = (window.history.state && typeof window.history.state === 'object')
        ? window.history.state
        : {};
      window.history.pushState({ ...prevState, cd_overlay_id: id }, '');
    } catch {
      // Ignore history API errors in restricted environments.
    }

    return () => {
      const idx = overlayStack.findIndex((item) => item.id === id);
      if (idx !== -1) overlayStack.splice(idx, 1);

      if (!closedByPop) {
        const currentId = (window.history.state as { cd_overlay_id?: string } | null)?.cd_overlay_id;
        if (currentId === id) {
          try {
            window.history.back();
          } catch {
            // Ignore history back errors.
          }
        }
      }
    };
  }, [enabled]);
}
