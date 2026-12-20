import { useCallback, useEffect, useRef, useState, type CSSProperties } from "react";
import { Link } from "react-router-dom";
import { downloadUrl } from "../api/client";
import { usePlayer, usePlayerProgress } from "../context/PlayerContext";
import { formatTime } from "../lib/format";
import { CoverArt } from "./CoverArt";
import { DownloadIcon, PauseIcon, PlayIcon, Spinner } from "./Icons";
import { VersionBadge } from "./VersionBadge";

/**
 * The docked player bar. It is rendered once, outside the routes, so it and
 * the <audio> element behind it survive every navigation. Hidden until a
 * track is loaded.
 *
 * It publishes its height as --player-height on <html>; page layouts add
 * that to their bottom padding so nothing is hidden behind the bar.
 */
export function AudioPlayer() {
  const { track, isPlaying, isLoading, error, toggle } = usePlayer();
  const barRef = useRef<HTMLDivElement>(null);
  const visible = track !== null;

  useEffect(() => {
    const bar = barRef.current;
    const root = document.documentElement;
    if (!visible || !bar) return;
    const publish = () => root.style.setProperty("--player-height", `${bar.offsetHeight}px`);
    publish();
    const observer = new ResizeObserver(publish);
    observer.observe(bar);
    return () => {
      observer.disconnect();
      root.style.removeProperty("--player-height");
    };
  }, [visible]);

  if (!track) return null;

  const playLabel = isPlaying ? "Pause" : "Play";

  return (
    <div
      ref={barRef}
      role="region"
      aria-label="Player"
      className="fixed inset-x-0 bottom-0 z-20 border-t border-line bg-surface/95 pb-[var(--safe-bottom)] backdrop-blur-md"
    >
      <div className="page-x mx-auto grid max-w-3xl grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-3 pt-2.5 md:grid-cols-[auto_minmax(0,13rem)_minmax(0,1fr)_auto] md:gap-x-4 md:py-2.5">
        <button
          type="button"
          onClick={toggle}
          aria-label={playLabel}
          title={playLabel}
          className="relative grid size-12 place-items-center rounded-full bg-lamp text-ink transition-colors hover:bg-lamp-bright"
        >
          {isLoading ? <Spinner size={22} /> : isPlaying ? <PauseIcon size={22} /> : <PlayIcon size={22} />}
        </button>

        <div className="flex min-w-0 items-center gap-3">
          <CoverArt
            demoId={track.demoId}
            coverUrl={track.coverUrl}
            className="hidden size-11 rounded sm:block"
          />
          <div className="min-w-0">
            <div className="flex min-w-0 items-center gap-2">
              <Link
                to={`/demos/${track.demoId}`}
                className="truncate font-semibold font-stretch-semi-condensed hover:underline"
              >
                {track.demoTitle}
              </Link>
              <VersionBadge number={track.versionNumber} />
            </div>
            {error && (
              <p role="alert" className="mt-0.5 text-sm leading-snug text-danger">
                {error}
              </p>
            )}
          </div>
        </div>

        <a
          href={downloadUrl(track.versionId)}
          download
          aria-label={`Download ${track.demoTitle}, version ${track.versionNumber}`}
          title="Download this version"
          className="grid size-11 place-items-center rounded-md text-muted hover:bg-raised hover:text-chalk md:order-last"
        >
          <DownloadIcon />
        </a>

        <SeekBar />
      </div>
    </div>
  );
}

/**
 * Elapsed time, seek slider, total time. Dragging only moves the handle;
 * the audio seeks once on release, so a drag over a 100MB WAV does not fire
 * a burst of Range requests.
 */
function SeekBar() {
  const { seek } = usePlayer();
  const { currentTime, duration } = usePlayerProgress();
  const inputRef = useRef<HTMLInputElement>(null);
  // Position under the thumb while dragging; null when not scrubbing.
  const [scrub, setScrub] = useState<number | null>(null);
  const scrubRef = useRef<number | null>(null);

  const commit = useCallback(() => {
    const target = scrubRef.current;
    if (target === null) return;
    scrubRef.current = null;
    setScrub(null);
    seek(target);
  }, [seek]);

  // React's onChange fires on every movement. The native "change" event is
  // the one that fires when the drag or key press is finished.
  useEffect(() => {
    const input = inputRef.current;
    if (!input) return;
    input.addEventListener("change", commit);
    return () => input.removeEventListener("change", commit);
  }, [commit]);

  const shown = scrub ?? currentTime;
  const fill = duration > 0 ? Math.min(100, (shown / duration) * 100) : 0;

  return (
    <div className="col-span-full flex items-center gap-3 md:col-span-1">
      <span className="w-11 text-right text-sm tabular-nums text-muted">{formatTime(shown)}</span>
      <input
        ref={inputRef}
        type="range"
        className="seek min-w-0 flex-1"
        style={{ "--fill": `${fill}%` } as CSSProperties}
        min={0}
        max={duration > 0 ? duration : 1}
        step="any"
        value={duration > 0 ? Math.min(shown, duration) : 0}
        disabled={duration <= 0}
        aria-label="Seek"
        aria-valuetext={`${formatTime(shown)} of ${formatTime(duration)}`}
        onChange={(event) => {
          const value = Number(event.currentTarget.value);
          scrubRef.current = value;
          setScrub(value);
        }}
        // Safety nets for the cases where "change" does not fire, such as a
        // drag that ends on the value it started from.
        onPointerUp={commit}
        onPointerCancel={commit}
        onKeyUp={commit}
        onBlur={commit}
      />
      <span className="w-11 text-sm tabular-nums text-muted">{duration > 0 ? formatTime(duration) : "–:––"}</span>
    </div>
  );
}
