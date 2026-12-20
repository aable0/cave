import { useEffect, useRef, useState, type CSSProperties, type KeyboardEvent, type PointerEvent } from "react";
import { formatTime } from "../lib/format";
import { resamplePeaks } from "../lib/waveform";

/** A pin above the waveform, e.g. a timestamped note. */
export interface WaveformMarker {
  id: string;
  seconds: number;
  text: string;
}

interface WaveformProps {
  /** Stored peaks (0 to 1). Null or empty draws a plain progress bar instead. */
  peaks: number[] | null;
  /** Length in seconds; 0 while unknown (times and markers are hidden until it is known). */
  duration: number;
  /** Seconds already played; 0 when this audio is not the one in the player. */
  position: number;
  markers: WaveformMarker[];
  /** Called once per click, drag or key press with the chosen spot as 0 to 1 of the length. */
  onSeek(fraction: number): void;
  onMarkerSelect(marker: WaveformMarker): void;
  /** Accessible name, e.g. "Waveform of version 2". */
  label: string;
}

const clamp01 = (n: number) => Math.min(1, Math.max(0, n));

/**
 * The scrubber of the demo page: the version's waveform on a <canvas>, or a
 * plain bar when the version has no stored peaks. It only reports where the
 * user pointed (onSeek); the single <audio> element in PlayerContext does
 * all the playing.
 *
 * Dragging moves the playhead locally and reports once on release, so a
 * drag is one seek and one Range request. Vertical touch drags scroll the
 * page as usual (touch-action: pan-y); the browser then cancels the pointer
 * and the scrub is dropped.
 */
export function Waveform({ peaks, duration, position, markers, onSeek, onMarkerSelect, label }: WaveformProps) {
  const surfaceRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  // Position under the pointer while dragging (0 to 1); null otherwise.
  const [scrub, setScrub] = useState<number | null>(null);
  const scrubRef = useRef<number | null>(null);
  // Position under a hovering mouse, for the time preview.
  const [hover, setHover] = useState<number | null>(null);
  const [activeMarker, setActiveMarker] = useState<string | null>(null);
  // CSS size of the drawing surface and the device pixel ratio it was measured at.
  const [box, setBox] = useState({ width: 0, height: 0, dpr: 1 });

  const hasPeaks = peaks !== null && peaks.length > 0;
  const played = scrub ?? (duration > 0 ? clamp01(position / duration) : 0);

  // Track the surface's size. A change of zoom or screen changes the pixel
  // ratio without always changing the CSS size, hence the window listener.
  useEffect(() => {
    const surface = surfaceRef.current;
    if (!surface) return;
    const measure = () => {
      const rect = surface.getBoundingClientRect();
      const next = { width: rect.width, height: rect.height, dpr: Math.min(window.devicePixelRatio || 1, 3) };
      setBox((prev) =>
        prev.width === next.width && prev.height === next.height && prev.dpr === next.dpr ? prev : next,
      );
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(surface);
    window.addEventListener("resize", measure);
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", measure);
    };
  }, []);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas || !hasPeaks || box.width === 0) return;
    // The backing store is sized in device pixels so bars land on whole
    // pixels and stay sharp on high-density screens.
    const width = Math.round(box.width * box.dpr);
    const height = Math.round(box.height * box.dpr);
    if (canvas.width !== width) canvas.width = width;
    if (canvas.height !== height) canvas.height = height;
    drawBars(canvas, peaks, played, box.dpr);
  }, [peaks, hasPeaks, played, box]);

  function fractionAt(clientX: number): number {
    const rect = surfaceRef.current?.getBoundingClientRect();
    if (!rect || rect.width === 0) return 0;
    return clamp01((clientX - rect.left) / rect.width);
  }

  function endScrub(commit: boolean) {
    const target = scrubRef.current;
    scrubRef.current = null;
    setScrub(null);
    if (commit && target !== null) onSeek(target);
  }

  function onPointerDown(event: PointerEvent<HTMLDivElement>) {
    if (event.pointerType === "mouse" && event.button !== 0) return;
    // Capture keeps the drag alive when the pointer leaves the waveform.
    try {
      event.currentTarget.setPointerCapture(event.pointerId);
    } catch {
      // The pointer is already gone; the scrub still works inside the bar.
    }
    const fraction = fractionAt(event.clientX);
    scrubRef.current = fraction;
    setScrub(fraction);
  }

  function onPointerMove(event: PointerEvent<HTMLDivElement>) {
    const fraction = fractionAt(event.clientX);
    if (scrubRef.current !== null) {
      scrubRef.current = fraction;
      setScrub(fraction);
    } else if (event.pointerType === "mouse") {
      setHover(fraction);
    }
  }

  function onKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    // Five seconds per arrow press, or 2% while the length is unknown.
    const step = duration > 0 ? 5 / duration : 0.02;
    let target: number;
    if (event.key === "ArrowRight" || event.key === "ArrowUp") target = played + step;
    else if (event.key === "ArrowLeft" || event.key === "ArrowDown") target = played - step;
    else if (event.key === "Home") target = 0;
    else return;
    event.preventDefault();
    onSeek(clamp01(target));
  }

  // The time preview follows the drag, or the hovering mouse.
  const preview = scrub ?? hover;
  const playedSeconds = played * duration;

  return (
    <div className="select-none">
      {/*
        Note pins get their own lane, so pressing one never starts a scrub.
        The lane is 44px tall so a pin is a full-height touch target; pins stay
        narrow because notes a few seconds apart sit side by side.
      */}
      <div className="relative h-11">
        {duration > 0 &&
          markers.map((marker) => {
            const left = clamp01(marker.seconds / duration) * 100;
            const isActive = activeMarker === marker.id;
            return (
              <div key={marker.id} className={`pointer-events-none absolute inset-0 ${isActive ? "z-10" : ""}`}>
                <button
                  type="button"
                  onClick={() => onMarkerSelect(marker)}
                  onPointerEnter={() => setActiveMarker(marker.id)}
                  onPointerLeave={() => setActiveMarker((id) => (id === marker.id ? null : id))}
                  onFocus={() => setActiveMarker(marker.id)}
                  onBlur={() => setActiveMarker((id) => (id === marker.id ? null : id))}
                  aria-label={`Play from note at ${formatTime(marker.seconds)}: ${marker.text}`}
                  className="group pointer-events-auto absolute top-0 flex h-11 w-6 -translate-x-1/2 items-end justify-center rounded-md pb-1.5"
                  style={{ left: `${left}%` }}
                >
                  <span className="block size-2.5 rounded-full bg-chalk ring-2 ring-ground transition-transform group-hover:scale-125 group-focus-visible:scale-125" />
                </button>
                {isActive && (
                  <div
                    role="tooltip"
                    className="pointer-events-none absolute bottom-6 w-max max-w-60 rounded-md border border-line bg-raised px-2.5 py-1.5 text-sm shadow-lg shadow-black/40"
                    style={edgeAwarePosition(left)}
                  >
                    <span className="font-semibold tabular-nums">{formatTime(marker.seconds)}</span>{" "}
                    <span className="line-clamp-3 text-muted wrap-break-word">{marker.text}</span>
                  </div>
                )}
              </div>
            );
          })}
      </div>

      <div
        ref={surfaceRef}
        role="slider"
        tabIndex={0}
        aria-label={label}
        aria-orientation="horizontal"
        aria-valuemin={0}
        aria-valuemax={duration > 0 ? Math.round(duration) : 100}
        aria-valuenow={duration > 0 ? Math.round(playedSeconds) : Math.round(played * 100)}
        aria-valuetext={
          duration > 0 ? `${formatTime(playedSeconds)} of ${formatTime(duration)}` : `${Math.round(played * 100)}%`
        }
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={(event) => {
          // No pointermove follows a release, so place the hover preview
          // where the mouse now is; a finger leaves no hover behind.
          setHover(event.pointerType === "mouse" ? fractionAt(event.clientX) : null);
          endScrub(true);
        }}
        onPointerCancel={() => {
          setHover(null);
          endScrub(false);
        }}
        onPointerLeave={() => setHover(null)}
        onKeyDown={onKeyDown}
        className={`relative cursor-pointer touch-pan-y rounded-sm ${hasPeaks ? "h-24 sm:h-28" : "h-11"}`}
      >
        {hasPeaks ? (
          <canvas ref={canvasRef} aria-hidden="true" className="absolute inset-0 size-full" />
        ) : (
          // No stored peaks (uploaded before waveforms, or the browser could
          // not decode the file): a plain bar with the same behaviour.
          <div className="absolute inset-x-0 top-1/2 h-1.5 -translate-y-1/2 rounded-full bg-line">
            <div className="h-full rounded-full bg-lamp" style={{ width: `${played * 100}%` }} />
            <div
              className="absolute top-1/2 size-3.5 -translate-x-1/2 -translate-y-1/2 rounded-full bg-chalk"
              style={{ left: `${played * 100}%` }}
            />
          </div>
        )}

        {duration > 0 &&
          markers.map((marker) => (
            <div
              key={marker.id}
              aria-hidden="true"
              className={`pointer-events-none absolute inset-y-0 w-px -translate-x-1/2 ${
                activeMarker === marker.id ? "bg-chalk/80" : "bg-chalk/25"
              }`}
              style={{ left: `${clamp01(marker.seconds / duration) * 100}%` }}
            />
          ))}

        {preview !== null && (
          <div aria-hidden="true" className="pointer-events-none absolute inset-0">
            <div className="absolute inset-y-0 w-px -translate-x-1/2 bg-chalk/60" style={{ left: `${preview * 100}%` }} />
            {duration > 0 && (
              <div
                className="absolute top-0 rounded-sm bg-ground/90 px-1.5 py-0.5 text-xs font-medium tabular-nums text-chalk"
                style={edgeAwarePosition(preview * 100)}
              >
                {formatTime(preview * duration)}
              </div>
            )}
          </div>
        )}
      </div>

      <div className="mt-1 flex justify-between text-sm tabular-nums text-muted">
        <span>{formatTime(playedSeconds)}</span>
        <span>{duration > 0 ? formatTime(duration) : "–:––"}</span>
      </div>
    </div>
  );
}

/**
 * Horizontal placement for a label attached to a point at `percent` of the
 * width: centred on the point, but flush with the nearer edge when the
 * point is close to it, so the label never hangs outside the waveform.
 */
function edgeAwarePosition(percent: number): CSSProperties {
  if (percent < 15) return { left: 0 };
  if (percent > 85) return { right: 0 };
  return { left: `${percent}%`, transform: "translateX(-50%)" };
}

/** Bars are 2 CSS px wide with a 1px gap, mirrored around the centre line. */
function drawBars(canvas: HTMLCanvasElement, peaks: readonly number[], played: number, dpr: number): void {
  const context = canvas.getContext("2d");
  if (!context) return;
  const { width, height } = canvas;

  const styles = getComputedStyle(canvas);
  const playedColor = styles.getPropertyValue("--color-lamp").trim() || "#f4b942";
  const restColor = styles.getPropertyValue("--color-wave").trim() || "#566072";

  const barWidth = Math.max(1, Math.round(2 * dpr));
  const gap = Math.max(1, Math.round(dpr));
  const step = barWidth + gap;
  const count = Math.max(1, Math.floor((width + gap) / step));
  const bars = resamplePeaks(peaks, count);
  // Silence still gets a hairline, so the waveform reads as continuous.
  const minHeight = Math.max(1, Math.round(dpr));

  const paint = (color: string) => {
    context.fillStyle = color;
    for (let i = 0; i < bars.length; i++) {
      const barHeight = Math.max(minHeight, Math.round((bars[i] ?? 0) * height));
      context.fillRect(i * step, Math.round((height - barHeight) / 2), barWidth, barHeight);
    }
  };

  context.clearRect(0, 0, width, height);
  paint(restColor);

  // The played part is the same bars again in lamp yellow, clipped at the
  // playhead, so progress moves smoothly instead of a bar at a time.
  const playedWidth = Math.round(clamp01(played) * width);
  if (playedWidth > 0) {
    context.save();
    context.beginPath();
    context.rect(0, 0, playedWidth, height);
    context.clip();
    paint(playedColor);
    context.restore();
  }
}
