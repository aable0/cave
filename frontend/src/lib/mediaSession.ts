// The Media Session API: what the lock screen, notification shade, headset
// buttons and keyboard media keys show and control. It only describes and
// remote-controls the one <audio> element in PlayerContext; it never plays
// anything itself. Every function is a no-op where the API is missing.

import type { Track } from "../context/PlayerContext";

/** Shown when a demo has no cover of its own. Files live in public/icons. */
const APP_ARTWORK: MediaImage[] = [
  { src: "/icons/icon-192.png", sizes: "192x192", type: "image/png" },
  { src: "/icons/icon-512.png", sizes: "512x512", type: "image/png" },
];

/** Seconds a skip button moves when the system does not say. */
const DEFAULT_SKIP_SECONDS = 10;

function session(): MediaSession | null {
  return typeof navigator !== "undefined" && "mediaSession" in navigator ? navigator.mediaSession : null;
}

/** The lock screen's second line: the version, and its label when it has one. */
function versionLine(track: Track): string {
  const version = `v${track.versionNumber}`;
  return track.versionLabel ? `${version} – ${track.versionLabel}` : version;
}

/** Describes the loaded track to the system, or clears it with null. */
export function setMediaTrack(track: Track | null): void {
  const media = session();
  if (!media) return;
  if (!track || typeof MediaMetadata === "undefined") {
    media.metadata = null;
    return;
  }
  media.metadata = new MediaMetadata({
    title: track.demoTitle,
    artist: versionLine(track),
    album: "Cave",
    // The cover is same-origin, so the browser fetches it with the session
    // cookie. Its stored size is unknown; the system scales what it gets.
    artwork: track.coverUrl ? [{ src: track.coverUrl }] : APP_ARTWORK,
  });
}

export function setMediaPlaybackState(state: MediaSessionPlaybackState): void {
  const media = session();
  if (media) media.playbackState = state;
}

/**
 * Publishes position and length for the system's scrubber. Skipped until the
 * length is known: setPositionState throws on a missing or infinite duration.
 */
export function setMediaPosition(position: number, duration: number, playbackRate: number): void {
  const media = session();
  if (!media || typeof media.setPositionState !== "function") return;
  if (!Number.isFinite(duration) || duration <= 0 || !Number.isFinite(position)) return;
  try {
    media.setPositionState({
      duration,
      position: Math.min(Math.max(position, 0), duration),
      playbackRate: playbackRate > 0 ? playbackRate : 1,
    });
  } catch {
    // A browser that rejects the values keeps its own estimate.
  }
}

export interface MediaControls {
  play(): void;
  pause(): void;
  /** Move by this many seconds (negative is backwards). */
  seekBy(deltaSeconds: number): void;
  seekTo(seconds: number): void;
}

/** Routes the system's transport buttons to the player. Returns the undo. */
export function bindMediaControls(controls: MediaControls): () => void {
  const media = session();
  if (!media) return () => {};

  const handlers: [MediaSessionAction, MediaSessionActionHandler][] = [
    ["play", () => controls.play()],
    ["pause", () => controls.pause()],
    ["seekbackward", (details) => controls.seekBy(-(details.seekOffset ?? DEFAULT_SKIP_SECONDS))],
    ["seekforward", (details) => controls.seekBy(details.seekOffset ?? DEFAULT_SKIP_SECONDS)],
    [
      "seekto",
      (details) => {
        if (typeof details.seekTime === "number") controls.seekTo(details.seekTime);
      },
    ],
  ];

  const set = (action: MediaSessionAction, handler: MediaSessionActionHandler | null) => {
    try {
      media.setActionHandler(action, handler);
    } catch {
      // This browser does not support the action; the others still register.
    }
  };
  for (const [action, handler] of handlers) set(action, handler);
  return () => {
    for (const [action] of handlers) set(action, null);
  };
}
