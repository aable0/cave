// Global playback state, backed by ONE native <audio> element that stays
// mounted for the whole logged-in session.
//
// Playback must go through the <audio> element and never through the Web
// Audio API: iOS suspends Web Audio when the screen locks and mutes it with
// the silent switch. The waveform (components/Waveform.tsx) is a
// <canvas> drawn from precomputed peaks that only calls seek/playTrack here.

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { api, streamUrl } from "../api/client";
import { bindMediaControls, setMediaPlaybackState, setMediaPosition, setMediaTrack } from "../lib/mediaSession";

/** What the player is (or was last) playing: one version of one demo. */
export interface Track {
  demoId: string;
  demoTitle: string;
  coverUrl: string | null;
  versionId: string;
  versionNumber: number;
  /** The version's label ("" when it has none); shown on the lock screen. */
  versionLabel: string;
  /** `duration_sec` from the API, shown until the element reports its own. */
  durationHint: number | null;
}

interface PlayerContextValue {
  track: Track | null;
  /** The element is not paused (it may still be buffering: see isLoading). */
  isPlaying: boolean;
  /** Waiting for audio data after a play, seek or stall. */
  isLoading: boolean;
  /** Why playback failed, in words for the user; cleared by the next play. */
  error: string | null;
  /**
   * Loads the track if it is not the active one, optionally jumps to a
   * position, then plays. Call from a click/tap handler.
   */
  playTrack(track: Track, start?: StartPosition): void;
  play(): void;
  pause(): void;
  toggle(): void;
  seek(seconds: number): void;
  /**
   * The element's position right now, in seconds. More exact than
   * usePlayerProgress (which updates about four times a second) and causes
   * no re-render: use it to stamp a note with the current time.
   */
  getCurrentTime(): number;
  /**
   * Changes what is shown for the loaded track (title, cover, label) after
   * an edit, without touching playback. Return the track unchanged when the
   * edit is about something else.
   */
  updateTrack(change: (track: Track) => Track): void;
  /** Unloads the track and hides the player. */
  stop(): void;
}

/**
 * Where playTrack should start. `fraction` (0 to 1 of the length) is for
 * versions whose duration the API does not know: it is resolved once the
 * element has read the file's metadata.
 */
export type StartPosition = { seconds: number } | { fraction: number };

/** Changes about four times a second while playing, so it has its own context. */
interface PlayerProgress {
  currentTime: number;
  duration: number;
}

const PlayerContext = createContext<PlayerContextValue | null>(null);
const ProgressContext = createContext<PlayerProgress>({ currentTime: 0, duration: 0 });

// Safari's Audio Session API; not in TypeScript's DOM types yet.
type NavigatorWithAudioSession = Navigator & { audioSession?: { type: string } };

function describeMediaError(error: MediaError): string {
  switch (error.code) {
    case MediaError.MEDIA_ERR_NETWORK:
      return "The connection dropped while loading the audio. Press play to try again.";
    case MediaError.MEDIA_ERR_DECODE:
      return "This browser can't decode this audio file.";
    default:
      return "The audio couldn't be loaded. Press play to try again.";
  }
}

function unload(audio: HTMLAudioElement): void {
  audio.pause();
  audio.removeAttribute("src");
  audio.load(); // drops the buffered data and any open stream request
}

export function PlayerProvider({ children }: { children: ReactNode }) {
  const audioRef = useRef<HTMLAudioElement>(null);
  // Mirrors `track` so the stable callbacks below can read it.
  const trackRef = useRef<Track | null>(null);
  // A start position that has to wait for the new source's metadata.
  const pendingStartRef = useRef<StartPosition | null>(null);

  const [track, setTrackState] = useState<Track | null>(null);
  const [isPlaying, setPlaying] = useState(false);
  const [isLoading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [progress, setProgress] = useState<PlayerProgress>({ currentTime: 0, duration: 0 });

  const setTrack = useCallback((next: Track | null) => {
    trackRef.current = next;
    setTrackState(next);
  }, []);

  useEffect(() => {
    // Tells iOS this is media playback: it keeps playing with the silent
    // switch on and when the screen locks.
    const session = (navigator as NavigatorWithAudioSession).audioSession;
    if (session) {
      try {
        session.type = "playback";
      } catch {
        // Older Safari builds expose the property but reject the value.
      }
    }
    const audio = audioRef.current;
    return () => {
      if (audio) unload(audio);
    };
  }, []);

  /** The element's duration, or the API's hint while metadata is still loading. */
  const durationOf = useCallback((audio: HTMLAudioElement): number => {
    if (Number.isFinite(audio.duration) && audio.duration > 0) return audio.duration;
    return trackRef.current?.durationHint ?? 0;
  }, []);

  const syncProgress = useCallback(() => {
    const audio = audioRef.current;
    if (!audio || !trackRef.current) return;
    setProgress({ currentTime: audio.currentTime, duration: durationOf(audio) });
  }, [durationOf]);

  /** A start position in seconds, or null while the length is still unknown. */
  const resolveStart = useCallback(
    (audio: HTMLAudioElement, start: StartPosition): number | null => {
      const duration = durationOf(audio);
      if ("seconds" in start) {
        const seconds = Math.max(0, start.seconds);
        return duration > 0 ? Math.min(seconds, duration) : seconds;
      }
      return duration > 0 ? Math.min(Math.max(start.fraction, 0), 1) * duration : null;
    },
    [durationOf],
  );

  /** Tells the OS media controls where playback is (lock screen scrubber). */
  const publishPosition = useCallback(() => {
    const audio = audioRef.current;
    if (!audio || !trackRef.current) return;
    setMediaPosition(audio.currentTime, audio.duration, audio.playbackRate);
  }, []);

  // Setting currentTime before the metadata has loaded is not honoured by
  // every browser, so a start position is applied (again) here.
  const handleLoadedMetadata = useCallback(() => {
    const audio = audioRef.current;
    const pending = pendingStartRef.current;
    pendingStartRef.current = null;
    if (audio && pending) {
      const target = resolveStart(audio, pending);
      if (target !== null && Math.abs(audio.currentTime - target) > 0.25) audio.currentTime = target;
    }
    syncProgress();
    publishPosition();
  }, [resolveStart, syncProgress, publishPosition]);

  /** Must run synchronously inside the user's click/tap for iOS to allow it. */
  const startPlayback = useCallback((audio: HTMLAudioElement) => {
    audio.play().catch((err: unknown) => {
      const name = err instanceof DOMException ? err.name : "";
      // AbortError: superseded by pause() or another track. Load failures
      // arrive through the element's error event (handleError).
      if (name === "NotAllowedError") {
        setLoading(false);
        setError("The browser blocked playback. Press play again.");
      }
    });
  }, []);

  const playTrack = useCallback(
    (next: Track, start?: StartPosition) => {
      const audio = audioRef.current;
      if (!audio) return;
      const isNewSource = trackRef.current?.versionId !== next.versionId || audio.error !== null;
      setTrack(next);
      if (isNewSource) {
        setError(null);
        setLoading(true);
        audio.src = streamUrl(next.versionId);
        pendingStartRef.current = start ?? null;
      }
      if (start) {
        // Known length: seek now (the display follows at once). Unknown
        // length: handleLoadedMetadata resolves it.
        const target = resolveStart(audio, start);
        if (target !== null) audio.currentTime = target;
        else if (!isNewSource) pendingStartRef.current = start;
        setProgress({ currentTime: target ?? 0, duration: durationOf(audio) });
      } else if (isNewSource) {
        setProgress({ currentTime: 0, duration: next.durationHint ?? 0 });
      }
      startPlayback(audio);
    },
    [setTrack, startPlayback, resolveStart, durationOf],
  );

  const play = useCallback(() => {
    const audio = audioRef.current;
    if (!audio || !trackRef.current) return;
    if (audio.error) {
      // Retry after a failed load, from where playback had got to.
      const resumeAt = audio.currentTime;
      setError(null);
      setLoading(true);
      audio.load();
      if (resumeAt > 0) audio.currentTime = resumeAt;
    }
    startPlayback(audio);
  }, [startPlayback]);

  const pause = useCallback(() => {
    audioRef.current?.pause();
  }, []);

  const toggle = useCallback(() => {
    const audio = audioRef.current;
    if (!audio || !trackRef.current) return;
    if (audio.paused) play();
    else audio.pause();
  }, [play]);

  const seek = useCallback(
    (seconds: number) => {
      const audio = audioRef.current;
      if (!audio || !trackRef.current || !Number.isFinite(seconds)) return;
      const duration = durationOf(audio);
      const target = Math.max(0, duration > 0 ? Math.min(seconds, duration) : seconds);
      audio.currentTime = target;
      setProgress({ currentTime: target, duration });
    },
    [durationOf],
  );

  const getCurrentTime = useCallback(() => audioRef.current?.currentTime ?? 0, []);

  const updateTrack = useCallback(
    (change: (track: Track) => Track) => {
      const current = trackRef.current;
      if (!current) return;
      const next = change(current);
      // The source is decided by versionId; an edit never changes it.
      if (next !== current && next.versionId === current.versionId) setTrack(next);
    },
    [setTrack],
  );

  // Lock screen, headset and keyboard media keys. They call the same
  // play/pause/seek as the on-screen controls: one playback path.
  useEffect(
    () =>
      bindMediaControls({
        play,
        pause,
        seekBy: (delta) => seek((audioRef.current?.currentTime ?? 0) + delta),
        seekTo: seek,
      }),
    [play, pause, seek],
  );

  useEffect(() => {
    setMediaTrack(track);
  }, [track]);

  useEffect(() => {
    setMediaPlaybackState(track === null ? "none" : isPlaying ? "playing" : "paused");
  }, [track, isPlaying]);

  // Logging out unmounts the provider: leave nothing on the lock screen.
  useEffect(
    () => () => {
      setMediaTrack(null);
      setMediaPlaybackState("none");
    },
    [],
  );

  const stop = useCallback(() => {
    const audio = audioRef.current;
    pendingStartRef.current = null;
    setTrack(null); // first, so the events fired by unloading are ignored
    if (audio) unload(audio);
    setPlaying(false);
    setLoading(false);
    setError(null);
    setProgress({ currentTime: 0, duration: 0 });
  }, [setTrack]);

  const handleError = useCallback(() => {
    const audio = audioRef.current;
    if (!audio?.error || !trackRef.current) return;
    if (audio.error.code === MediaError.MEDIA_ERR_ABORTED) return;
    setPlaying(false);
    setLoading(false);
    setError(describeMediaError(audio.error));
    // The stream is authenticated by the session cookie, and <audio> cannot
    // show us a 401. Ask the API: if the session expired, the client's 401
    // handler returns the app to the login screen.
    api.me().catch(() => {});
  }, []);

  const value = useMemo<PlayerContextValue>(
    () => ({
      track,
      isPlaying,
      isLoading,
      error,
      playTrack,
      play,
      pause,
      toggle,
      seek,
      getCurrentTime,
      updateTrack,
      stop,
    }),
    [track, isPlaying, isLoading, error, playTrack, play, pause, toggle, seek, getCurrentTime, updateTrack, stop],
  );

  return (
    <PlayerContext.Provider value={value}>
      <ProgressContext.Provider value={progress}>{children}</ProgressContext.Provider>
      <audio
        ref={audioRef}
        preload="metadata"
        onPlay={(event) => {
          setPlaying(true);
          if (event.currentTarget.readyState < HTMLMediaElement.HAVE_FUTURE_DATA) setLoading(true);
          publishPosition();
        }}
        onPlaying={() => setLoading(false)}
        onCanPlay={() => setLoading(false)}
        onWaiting={() => setLoading(true)}
        onPause={() => {
          setPlaying(false);
          setLoading(false);
          publishPosition();
        }}
        onEnded={() => setPlaying(false)}
        onTimeUpdate={syncProgress}
        onDurationChange={() => {
          syncProgress();
          publishPosition();
        }}
        onRateChange={publishPosition}
        onLoadedMetadata={handleLoadedMetadata}
        onSeeked={() => {
          syncProgress();
          publishPosition();
        }}
        onError={handleError}
      />
    </PlayerContext.Provider>
  );
}

/** Active track, playback status and the player's actions. */
export function usePlayer(): PlayerContextValue {
  const ctx = useContext(PlayerContext);
  if (!ctx) throw new Error("usePlayer must be used inside <PlayerProvider>");
  return ctx;
}

/** Playback position and length in seconds. Re-renders on every time update. */
export function usePlayerProgress(): PlayerProgress {
  return useContext(ProgressContext);
}
