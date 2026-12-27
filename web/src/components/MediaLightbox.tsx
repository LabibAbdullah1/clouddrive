import { useEffect, useRef, useState } from 'react';
import { IconChevronRight, IconClose, IconDownload, IconRotate } from '../lib/icons';
import { useBackToClose } from '../lib/useBackToClose';
import { useBodyScrollLock } from '../lib/useBodyScrollLock';

type OrientationWithLock = ScreenOrientation & {
  lock?: (orientation: 'landscape' | 'portrait' | 'any') => Promise<void>;
  unlock?: () => void;
};

type WebkitVideo = HTMLVideoElement & {
  webkitEnterFullscreen?: () => void;
};

export function MediaLightbox({
  kind,
  src,
  title,
  loading = false,
  galleryLabel,
  onPrev,
  onNext,
  onDownload,
  onClose,
}: {
  kind: 'image' | 'video';
  src: string;
  title: string;
  loading?: boolean;
  galleryLabel?: string;
  onPrev?: () => void;
  onNext?: () => void;
  onDownload: () => void;
  onClose: () => void;
}) {
  const rootRef = useRef<HTMLDivElement | null>(null);
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const touchStartRef = useRef<{ x: number; y: number } | null>(null);
  useBodyScrollLock(true);
  useBackToClose(onClose, true);

  const [chromeVisible, setChromeVisible] = useState(true);
  const [dragX, setDragX] = useState(0);
  const [rotationDeg, setRotationDeg] = useState(0);
  const [landscapeLocked, setLandscapeLocked] = useState(false);

  // Reset image rotation when switching gallery items.
  useEffect(() => {
    setRotationDeg(0);
    setDragX(0);
  }, [src]);

  useEffect(() => {
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') {
        ev.stopPropagation();
        onClose();
      } else if (ev.key === 'ArrowLeft' && onPrev) {
        ev.preventDefault();
        onPrev();
      } else if (ev.key === 'ArrowRight' && onNext) {
        ev.preventDefault();
        onNext();
      }
    };
    window.addEventListener('keydown', onKey, true);
    return () => {
      window.removeEventListener('keydown', onKey, true);
      const orient = screen.orientation as OrientationWithLock | undefined;
      if (orient?.unlock) {
        try {
          orient.unlock();
        } catch {
          // Ignore unlock errors on unsupported browsers.
        }
      }
    };
  }, [onPrev, onNext, onClose]);

  const handleRotate = async () => {
    const orient = screen.orientation as OrientationWithLock | undefined;
    try {
      if (!document.fullscreenElement) {
        if (kind === 'video' && videoRef.current) {
          const v = videoRef.current as WebkitVideo;
          if (v.requestFullscreen) await v.requestFullscreen();
          else if (v.webkitEnterFullscreen) {
            v.webkitEnterFullscreen();
            return;
          }
        } else if (rootRef.current?.requestFullscreen) {
          await rootRef.current.requestFullscreen();
        }
      }
      if (orient?.lock) {
        if (!landscapeLocked) {
          await orient.lock('landscape');
          setLandscapeLocked(true);
          return;
        }
        orient.unlock?.();
        setLandscapeLocked(false);
        return;
      }
    } catch {
      // Fallback below for browsers that disallow orientation.lock (e.g. iOS Safari / desktop).
    }
    if (kind === 'image') {
      setRotationDeg((d) => (d + 90) % 360);
    }
  };

  const handleTouchStart = (ev: React.TouchEvent) => {
    if (ev.touches.length !== 1) return;
    const t = ev.touches[0];
    // For video, ignore touches starting on the bottom native control bar (scrubbing/volume).
    if (kind === 'video' && videoRef.current) {
      const rect = videoRef.current.getBoundingClientRect();
      if (t.clientY >= rect.bottom - 64) {
        touchStartRef.current = null;
        return;
      }
    }
    touchStartRef.current = { x: t.clientX, y: t.clientY };
  };

  const handleTouchMove = (ev: React.TouchEvent) => {
    if (!touchStartRef.current || ev.touches.length !== 1) return;
    const dx = ev.touches[0].clientX - touchStartRef.current.x;
    const dy = ev.touches[0].clientY - touchStartRef.current.y;
    const isHorizontal = kind === 'video' ? Math.abs(dx) > Math.abs(dy) * 1.5 : Math.abs(dx) > Math.abs(dy);
    if (isHorizontal) {
      setDragX(dx * 0.45);
    }
  };

  const handleTouchEnd = (ev: React.TouchEvent) => {
    if (!touchStartRef.current) {
      setDragX(0);
      return;
    }
    const endTouch = ev.changedTouches[0];
    const dx = endTouch.clientX - touchStartRef.current.x;
    const dy = endTouch.clientY - touchStartRef.current.y;
    touchStartRef.current = null;
    setDragX(0);

    const minSwipe = kind === 'video' ? 60 : 50;
    const isHorizontal = kind === 'video' ? Math.abs(dx) > Math.abs(dy) * 1.5 : Math.abs(dx) > Math.abs(dy);
    if (Math.abs(dx) >= minSwipe && isHorizontal) {
      if (dx < 0 && onNext) onNext();
      else if (dx > 0 && onPrev) onPrev();
    }
  };

  return (
    <div
      ref={rootRef}
      role="dialog"
      aria-modal="true"
      aria-label={`Tampilan penuh ${title}`}
      className="fixed inset-0 z-[60] flex h-dvh w-dvw flex-col bg-black text-white select-none"
    >
      {/* Top overlay bar */}
      <div
        className={`absolute inset-x-0 top-0 z-20 flex items-center justify-between gap-2 bg-gradient-to-b from-black/80 to-transparent px-3 pt-3 pb-6 transition-opacity duration-150 ${
          chromeVisible ? 'opacity-100' : 'pointer-events-none opacity-0'
        }`}
      >
        <div className="min-w-0 flex-1 pl-1">
          <p className="m-0 truncate text-sm font-medium text-white">{title}</p>
          {galleryLabel && (
            <p className="m-0 tabular-nums text-xs text-white/75">{galleryLabel}</p>
          )}
        </div>
        <div className="flex shrink-0 items-center gap-1">
          <button
            type="button"
            className="inline-flex h-11 w-11 items-center justify-center rounded-full bg-white/10 text-white hover:bg-white/20 active:scale-95"
            onClick={() => void handleRotate()}
            aria-label="Putar ke mode landscape"
            title="Rotasi / Layar penuh"
          >
            <IconRotate size={19} />
          </button>
          <button
            type="button"
            className="inline-flex h-11 w-11 items-center justify-center rounded-full bg-white/10 text-white hover:bg-white/20 active:scale-95"
            onClick={onDownload}
            aria-label="Download file"
            title="Download"
          >
            <IconDownload size={19} />
          </button>
          <button
            type="button"
            className="inline-flex h-11 w-11 items-center justify-center rounded-full bg-white/10 text-white hover:bg-white/20 active:scale-95"
            onClick={onClose}
            aria-label="Tutup tampilan penuh"
            title="Tutup"
          >
            <IconClose size={20} />
          </button>
        </div>
      </div>

      {/* Media stage */}
      <div
        className="relative flex flex-1 items-center justify-center overflow-hidden bg-black"
        onTouchStart={handleTouchStart}
        onTouchMove={handleTouchMove}
        onTouchEnd={handleTouchEnd}
        onClick={(ev) => {
          if (kind === 'image') {
            setChromeVisible((v) => !v);
          } else if (ev.target === ev.currentTarget) {
            setChromeVisible((v) => !v);
          }
        }}
      >
        {src ? (
          kind === 'image' ? (
            <img
              src={src}
              alt={title}
              draggable={false}
              style={{
                transform: `translateX(${dragX}px) rotate(${rotationDeg}deg)`,
                transition: dragX === 0 ? 'transform 180ms ease-out, opacity 150ms ease-out' : 'none',
              }}
              className={`max-h-full max-w-full object-contain ${loading ? 'opacity-40' : 'opacity-100'}`}
            />
          ) : (
            <video
              ref={videoRef}
              src={src}
              controls
              playsInline
              preload="metadata"
              onPlay={() => setChromeVisible(false)}
              onPause={() => setChromeVisible(true)}
              onEnded={() => setChromeVisible(true)}
              style={{
                transform: dragX !== 0 ? `translateX(${dragX}px)` : undefined,
                transition: dragX === 0 ? 'transform 180ms ease-out, opacity 150ms ease-out' : 'none',
              }}
              className={`max-h-full max-w-full bg-black ${loading ? 'opacity-40' : 'opacity-100'}`}
            />
          )
        ) : null}

        {loading && (
          <div
            role="status"
            aria-live="polite"
            className="pointer-events-none absolute inset-0 flex items-center justify-center"
          >
            <span className="inline-flex items-center gap-2 rounded-full bg-black/75 px-3.5 py-2 text-xs font-medium text-white backdrop-blur-xs">
              <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-white/30 border-t-white" />
              Memuat...
            </span>
          </div>
        )}
      </div>

      {/* Desktop navigation arrows (hidden on mobile & auto-fade with chromeVisible) */}
      {onPrev && (
        <button
          type="button"
          onClick={(ev) => {
            ev.stopPropagation();
            onPrev();
          }}
          aria-label="Media sebelumnya"
          className={`hidden sm:inline-flex absolute top-1/2 left-3 z-20 h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full bg-black/55 text-white transition-opacity duration-150 hover:bg-black/80 ${
            chromeVisible ? 'opacity-100' : 'pointer-events-none opacity-0'
          }`}
        >
          <IconChevronRight size={22} className="rotate-180" />
        </button>
      )}
      {onNext && (
        <button
          type="button"
          onClick={(ev) => {
            ev.stopPropagation();
            onNext();
          }}
          aria-label="Media berikutnya"
          className={`hidden sm:inline-flex absolute top-1/2 right-3 z-20 h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full bg-black/55 text-white transition-opacity duration-150 hover:bg-black/80 ${
            chromeVisible ? 'opacity-100' : 'pointer-events-none opacity-0'
          }`}
        >
          <IconChevronRight size={22} />
        </button>
      )}

      {/* Mobile bottom nav bar (outside media frame, auto-hides with chromeVisible) */}
      {(onPrev || onNext) && (
        <div
          className={`sm:hidden absolute inset-x-0 bottom-0 z-20 flex items-center justify-between gap-2 bg-gradient-to-t from-black/80 to-transparent px-4 pt-6 pb-4 transition-opacity duration-150 ${
            chromeVisible ? 'opacity-100' : 'pointer-events-none opacity-0'
          }`}
        >
          <button
            type="button"
            onClick={(ev) => {
              ev.stopPropagation();
              onPrev?.();
            }}
            disabled={!onPrev}
            className="inline-flex min-h-[40px] items-center gap-1 rounded-full bg-white/10 px-3 text-xs font-medium text-white backdrop-blur-[2px] hover:bg-white/20 disabled:opacity-35"
          >
            <IconChevronRight size={15} className="rotate-180" />
            <span>Sebelumnya</span>
          </button>
          {galleryLabel && (
            <span className="tabular-nums text-xs text-white/80">{galleryLabel}</span>
          )}
          <button
            type="button"
            onClick={(ev) => {
              ev.stopPropagation();
              onNext?.();
            }}
            disabled={!onNext}
            className="inline-flex min-h-[40px] items-center gap-1 rounded-full bg-white/10 px-3 text-xs font-medium text-white backdrop-blur-[2px] hover:bg-white/20 disabled:opacity-35"
          >
            <span>Berikutnya</span>
            <IconChevronRight size={15} />
          </button>
        </div>
      )}
    </div>
  );
}
