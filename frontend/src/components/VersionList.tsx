import type { Version } from "../api/client";
import { usePlayer } from "../context/PlayerContext";
import { formatBytes, formatDateTime, formatTime, relativeTime } from "../lib/format";
import { PauseIcon, PlayIcon, SpeakerIcon, Spinner } from "./Icons";
import { VersionBadge } from "./VersionBadge";

interface VersionListProps {
  /** Newest first, as the API returns them. */
  versions: Version[];
  /** The version whose waveform and notes are on screen. */
  viewedId: string | null;
  onView(versionId: string): void;
  onPlay(version: Version): void;
}

/**
 * Every bounce of the demo. Two things are marked separately:
 * the VIEWED version (raised row, "Viewing") is what the page below shows;
 * the version IN THE PLAYER (lamp yellow) is what you hear. They differ
 * while you read one version's notes with another still playing.
 */
export function VersionList({ versions, viewedId, onView, onPlay }: VersionListProps) {
  const { track, isPlaying, isLoading, toggle } = usePlayer();

  return (
    <ul className="border-t border-line">
      {versions.map((version) => {
        const viewed = version.id === viewedId;
        const inPlayer = track?.versionId === version.id;
        const playing = inPlayer && isPlaying;
        const playLabel = `${playing ? "Pause" : "Play"} version ${version.version_number}`;

        return (
          <li
            key={version.id}
            className={`flex items-center gap-2 border-b border-line pr-1 ${
              viewed ? "bg-surface shadow-[inset_3px_0_0_var(--color-chalk)]" : ""
            }`}
          >
            <button
              type="button"
              onClick={() => onView(version.id)}
              aria-current={viewed ? "true" : undefined}
              className="min-w-0 flex-1 rounded-sm py-2.5 pl-3.5 pr-1 text-left hover:bg-raised/60"
            >
              <span className="flex min-w-0 items-center gap-2">
                <VersionBadge
                  number={version.version_number}
                  className={inPlayer ? "border-lamp text-lamp" : viewed ? "border-muted text-chalk" : ""}
                />
                <span className={`truncate ${version.label ? "" : "text-faint"}`}>
                  {version.label || "No label"}
                </span>
              </span>
              <span className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-0.5 text-sm text-muted">
                {version.duration_sec !== null && (
                  <span className="tabular-nums">{formatTime(version.duration_sec)}</span>
                )}
                <span className="tabular-nums">{formatBytes(version.size_bytes)}</span>
                <time dateTime={version.created_at} title={formatDateTime(version.created_at)}>
                  {relativeTime(version.created_at)}
                </time>
                {version.note_count > 0 && (
                  <span className="tabular-nums">
                    {version.note_count} {version.note_count === 1 ? "note" : "notes"}
                  </span>
                )}
                {viewed && <span className="font-medium text-chalk">Viewing</span>}
                {inPlayer && (
                  <span className="inline-flex items-center gap-1 font-medium text-lamp">
                    <SpeakerIcon size={15} />
                    {playing ? "Playing" : "Paused"}
                  </span>
                )}
              </span>
            </button>

            <button
              type="button"
              onClick={() => (inPlayer ? toggle() : onPlay(version))}
              aria-label={playLabel}
              title={playLabel}
              className={`grid size-11 shrink-0 place-items-center rounded-full border transition-colors ${
                inPlayer
                  ? "border-lamp bg-lamp text-ink hover:bg-lamp-bright"
                  : "border-line text-chalk hover:border-muted hover:bg-raised"
              }`}
            >
              {inPlayer && isLoading ? (
                <Spinner size={18} />
              ) : playing ? (
                <PauseIcon size={18} />
              ) : (
                <PlayIcon size={18} />
              )}
            </button>
          </li>
        );
      })}
    </ul>
  );
}
