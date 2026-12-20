import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { errorMessage, type DemoSummary } from "../api/client";
import { CoverArt, Strata } from "../components/CoverArt";
import { LogOutIcon, PauseIcon, PlayIcon, PlusIcon, Spinner } from "../components/Icons";
import { LibraryFilters } from "../components/LibraryFilters";
import { UploadModal } from "../components/UploadModal";
import { VersionBadge } from "../components/VersionBadge";
import { button } from "../components/ui";
import { useAuth } from "../context/AuthContext";
import { usePlayer } from "../context/PlayerContext";
import { formatDateTime, relativeTime } from "../lib/format";
import { trackFor } from "../lib/track";
import { useDocumentTitle } from "../lib/useDocumentTitle";
import type { LibrarySort, LibraryState } from "../lib/useLibrary";

export function LibraryPage({ library }: { library: LibraryState }) {
  const { demos, loading, error, refresh, filters, isFiltered, allTags, setFilters, clearFilters } = library;
  const { logout } = useAuth();
  const [uploadOpen, setUploadOpen] = useState(false);
  const [logoutError, setLogoutError] = useState<string | null>(null);
  useDocumentTitle();

  // Reloads on arrival and whenever the filters change (`refresh` is rebuilt
  // with them); the list already on screen shows meanwhile.
  useEffect(refresh, [refresh]);

  // The filter bar stays hidden for a library that has nothing to filter.
  const showFilters = isFiltered || (demos !== null && demos.length > 0);

  function onLogout() {
    setLogoutError(null);
    logout().catch((err: unknown) => setLogoutError(errorMessage(err)));
  }

  return (
    <>
      <header className="flex items-center justify-between gap-3">
        <div className="flex min-w-0 items-baseline gap-3">
          <h1 className="text-3xl font-bold tracking-tight font-stretch-condensed">Cave</h1>
          {demos && demos.length > 0 && (
            <p className="hidden text-sm tabular-nums text-faint sm:block">
              {demos.length} {demos.length === 1 ? "demo" : "demos"}
            </p>
          )}
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          <button type="button" onClick={() => setUploadOpen(true)} className={button.primary}>
            <PlusIcon size={18} />
            Upload demo
          </button>
          <button
            type="button"
            onClick={onLogout}
            aria-label="Log out"
            title="Log out"
            className={`${button.quiet} px-3`}
          >
            <LogOutIcon />
            <span className="hidden sm:inline">Log out</span>
          </button>
        </div>
      </header>

      {logoutError && (
        <p role="alert" className="mt-3 text-sm text-danger">
          Couldn't log out: {logoutError}
        </p>
      )}

      {showFilters && <LibraryFilters filters={filters} allTags={allTags} onChange={setFilters} />}

      <section aria-label="Demos" aria-busy={loading} className={showFilters ? "mt-3" : "mt-6"}>
        {error && (
          <div role="alert" className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-md border border-danger/40 bg-danger/10 px-4 py-3">
            <p className="text-sm text-danger">Couldn't load the library: {error}</p>
            <button type="button" onClick={refresh} className={button.secondary}>
              Try again
            </button>
          </div>
        )}

        {demos === null ? (
          !error && <LibrarySkeleton />
        ) : demos.length === 0 ? (
          isFiltered ? (
            <NoMatches onClear={clearFilters} />
          ) : (
            <EmptyLibrary onUpload={() => setUploadOpen(true)} />
          )
        ) : (
          <ul className="border-t border-line">
            {demos.map((demo) => (
              <DemoRow key={demo.id} demo={demo} sort={filters.sort} />
            ))}
          </ul>
        )}
      </section>

      {uploadOpen && (
        <UploadModal
          onClose={() => setUploadOpen(false)}
          onUploaded={() => {
            setUploadOpen(false);
            // A new demo rarely matches the current search or tags; show it.
            clearFilters();
            refresh();
          }}
        />
      )}
    </>
  );
}

function DemoRow({ demo, sort }: { demo: DemoSummary; sort: LibrarySort }) {
  // The row shows the date the list is ordered by.
  const byCreated = sort === "created_at";
  const shownDate = byCreated ? demo.created_at : demo.audio_updated_at;
  const { track, isPlaying, isLoading, playTrack, toggle } = usePlayer();
  const latest = demo.latest_version;
  const isActive = latest !== null && track?.versionId === latest.id;
  const playingThis = isActive && isPlaying;

  function onPlayClick() {
    if (!latest) return;
    if (isActive) {
      toggle();
      return;
    }
    playTrack(trackFor(demo, latest));
  }

  const playLabel = `${playingThis ? "Pause" : "Play"} ${demo.title}`;

  return (
    <li className="flex items-center gap-3 border-b border-line py-2.5 sm:gap-4">
      {/* The link covers cover + text; the play button is its own target. */}
      <Link
        to={`/demos/${demo.id}`}
        className="group -my-1 flex min-w-0 flex-1 items-center gap-3 rounded-md py-1 sm:gap-4"
      >
        <CoverArt demoId={demo.id} coverUrl={demo.cover_url} className="size-14 rounded" />
        <span className="min-w-0 flex-1">
          <span className="flex min-w-0 items-center gap-2">
            <span
              className={`truncate text-[1.0625rem] font-semibold font-stretch-semi-condensed group-hover:underline ${
                isActive ? "text-lamp" : ""
              }`}
            >
              {demo.title}
            </span>
            {latest && <VersionBadge number={latest.version_number} />}
          </span>
          <span className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted">
            {demo.bpm !== null && <span className="tabular-nums">{demo.bpm} BPM</span>}
            {demo.musical_key && <span>{demo.musical_key}</span>}
            <span className="text-faint">
              {byCreated && "Created "}
              <time dateTime={shownDate} title={formatDateTime(shownDate)}>
                {relativeTime(shownDate)}
              </time>
            </span>
            {demo.tags.map((tag) => (
              <span key={tag} className="rounded-sm bg-raised px-1.5 py-px text-xs text-muted">
                {tag}
              </span>
            ))}
          </span>
        </span>
      </Link>

      <button
        type="button"
        onClick={onPlayClick}
        disabled={!latest}
        aria-label={playLabel}
        title={playLabel}
        className={`grid size-11 shrink-0 place-items-center rounded-full border transition-colors ${
          isActive
            ? "border-lamp bg-lamp text-ink hover:bg-lamp-bright"
            : "border-line text-chalk hover:border-muted hover:bg-raised"
        }`}
      >
        {isActive && isLoading ? (
          <Spinner size={18} />
        ) : playingThis ? (
          <PauseIcon size={18} />
        ) : (
          <PlayIcon size={18} />
        )}
      </button>
    </li>
  );
}

function EmptyLibrary({ onUpload }: { onUpload(): void }) {
  return (
    <div className="mt-[12dvh] flex flex-col items-start gap-5 sm:flex-row sm:items-center sm:gap-7">
      <Strata seed="empty-library" className="size-24 rounded-md opacity-60 grayscale" />
      <div>
        <h2 className="text-xl font-semibold font-stretch-semi-condensed">No demos yet</h2>
        <p className="mt-1.5 max-w-sm text-muted">
          Upload a bounce and it becomes version 1 of a new demo. All it needs is a title.
        </p>
        <button type="button" onClick={onUpload} className={`${button.primary} mt-5`}>
          <PlusIcon size={18} />
          Upload demo
        </button>
      </div>
    </div>
  );
}

function NoMatches({ onClear }: { onClear(): void }) {
  return (
    <div className="border-t border-line py-10">
      <h2 className="text-xl font-semibold font-stretch-semi-condensed">No demos match</h2>
      <p className="mt-1.5 max-w-sm text-muted">
        Nothing in the library fits this search and these tags together. Search looks at titles and general notes.
      </p>
      <button type="button" onClick={onClear} className={`${button.secondary} mt-5`}>
        Clear filters
      </button>
    </div>
  );
}

/** Placeholder rows for the first load, shaped like the real ones. */
function LibrarySkeleton() {
  return (
    <ul className="border-t border-line" aria-label="Loading demos">
      {[52, 38, 64].map((width) => (
        <li key={width} className="flex items-center gap-3 border-b border-line py-2.5 sm:gap-4">
          <div className="size-14 rounded bg-raised" />
          <div className="flex-1">
            <div className="h-4 rounded-sm bg-raised" style={{ width: `${width}%` }} />
            <div className="mt-2.5 h-3 w-28 rounded-sm bg-surface" />
          </div>
          <div className="size-11 rounded-full border border-line" />
        </li>
      ))}
    </ul>
  );
}
