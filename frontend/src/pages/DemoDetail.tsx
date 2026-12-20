import { useCallback, useEffect, useMemo, useState, type FormEvent, type ReactNode } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import {
  ApiError,
  api,
  downloadUrl,
  errorMessage,
  isAbort,
  type DemoDetail,
  type Version,
  type VersionNote,
} from "../api/client";
import { CoverArt } from "../components/CoverArt";
import { DemoEditor } from "../components/DemoEditor";
import { TextSection } from "../components/TextSection";
import {
  ArrowLeftIcon,
  DownloadIcon,
  PauseIcon,
  PencilIcon,
  PlayIcon,
  PlusIcon,
  Spinner,
  TrashIcon,
} from "../components/Icons";
import { Modal } from "../components/Modal";
import { MAX_VERSION_LABEL, NewVersionModal } from "../components/NewVersionModal";
import { NotesPanel } from "../components/NotesPanel";
import { VersionBadge } from "../components/VersionBadge";
import { VersionList } from "../components/VersionList";
import { Waveform, type WaveformMarker } from "../components/Waveform";
import { button, textInputCompact } from "../components/ui";
import { usePlayer, usePlayerProgress } from "../context/PlayerContext";
import { formatAudioType, formatBytes, formatDateTime, relativeTime } from "../lib/format";
import { trackFor } from "../lib/track";
import { useDocumentTitle } from "../lib/useDocumentTitle";
import { useVersionNotes } from "../lib/useVersionNotes";

type LoadState =
  | { kind: "loading" }
  | { kind: "ready"; demo: DemoDetail }
  | { kind: "missing" }
  | { kind: "error"; message: string };

/** Changes the demo on screen without reloading it. */
type UpdateDemo = (change: (demo: DemoDetail) => DemoDetail) => void;

/**
 * One demo: its details (editable in place), its versions, and for the
 * version being viewed the waveform, play/download and timestamped notes,
 * then general notes and lyrics.
 */
export function DemoDetailPage({ onDeleted }: { onDeleted(demoId: string): void }) {
  const { id = "" } = useParams();
  const [state, setState] = useState<LoadState>({ kind: "loading" });
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    setState({ kind: "loading" });
    window.scrollTo(0, 0);
    api
      .getDemo(id, controller.signal)
      .then((demo) => setState({ kind: "ready", demo }))
      .catch((err: unknown) => {
        if (isAbort(err)) return;
        if (err instanceof ApiError && err.status === 404) setState({ kind: "missing" });
        else setState({ kind: "error", message: errorMessage(err) });
      });
    return () => controller.abort();
  }, [id, attempt]);

  const updateDemo = useCallback<UpdateDemo>((change) => {
    setState((current) => (current.kind === "ready" ? { kind: "ready", demo: change(current.demo) } : current));
  }, []);

  // After an upload or delete the server's copy is the truth (counts, dates).
  // Fetch it quietly: no spinner, and the view keeps its state.
  const refetch = useCallback(() => {
    api
      .getDemo(id)
      .then((demo) =>
        setState((current) =>
          current.kind === "ready" && current.demo.id === demo.id ? { kind: "ready", demo } : current,
        ),
      )
      .catch(() => {
        // The optimistic copy stays on screen; the next visit reloads it.
      });
  }, [id]);

  useDocumentTitle(state.kind === "ready" ? state.demo.title : null);

  return (
    <>
      <Link
        to="/"
        className="-ml-2.5 inline-flex min-h-11 items-center gap-2 rounded-md px-2.5 font-medium text-muted hover:bg-raised hover:text-chalk"
      >
        <ArrowLeftIcon size={18} />
        Library
      </Link>

      <div className="mt-4">
        {state.kind === "loading" && (
          <div role="status" aria-label="Loading demo" className="py-16 text-muted">
            <Spinner size={26} />
          </div>
        )}

        {state.kind === "missing" && (
          <div className="py-10">
            <h1 className="text-2xl font-semibold font-stretch-semi-condensed">This demo doesn't exist</h1>
            <p className="mt-2 text-muted">It may have been deleted. Your other demos are in the library.</p>
          </div>
        )}

        {state.kind === "error" && (
          <div role="alert" className="py-10">
            <h1 className="text-2xl font-semibold font-stretch-semi-condensed">Couldn't load this demo</h1>
            <p className="mt-2 text-muted">{state.message}</p>
            <button type="button" onClick={() => setAttempt((n) => n + 1)} className={`${button.secondary} mt-5`}>
              Try again
            </button>
          </div>
        )}

        {state.kind === "ready" && (
          // Keyed by demo, so going from one demo to another starts clean.
          <DemoView
            key={state.demo.id}
            demo={state.demo}
            updateDemo={updateDemo}
            refetch={refetch}
            onDeleted={onDeleted}
          />
        )}
      </div>
    </>
  );
}

function DemoView({
  demo,
  updateDemo,
  refetch,
  onDeleted,
}: {
  demo: DemoDetail;
  updateDemo: UpdateDemo;
  refetch(): void;
  onDeleted(demoId: string): void;
}) {
  const { track, playTrack, updateTrack } = usePlayer();
  // The viewed version, by id (numbers are reused after a delete). null
  // means "the latest". Arriving while this demo plays shows what is playing.
  const [selectedId, setSelectedId] = useState<string | null>(() =>
    track && demo.versions.some((v) => v.id === track.versionId) ? track.versionId : null,
  );
  const [editing, setEditing] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [deletingDemo, setDeletingDemo] = useState(false);

  const viewed = demo.versions.find((v) => v.id === selectedId) ?? demo.versions[0] ?? null;
  const newestNumber = demo.versions[0]?.version_number ?? 0;

  const onNoteCountChange = useCallback(
    (versionId: string, delta: number) =>
      updateDemo((d) => ({
        ...d,
        versions: d.versions.map((v) =>
          v.id === versionId ? { ...v, note_count: Math.max(0, v.note_count + delta) } : v,
        ),
      })),
    [updateDemo],
  );
  const notes = useVersionNotes(viewed?.id ?? null, onNoteCountChange);

  function onVersionUploaded(version: Version) {
    setUploading(false);
    // Show it at once, then let the server fill in the demo-level fields.
    updateDemo((d) => ({
      ...d,
      versions: [version, ...d.versions.filter((v) => v.id !== version.id)],
      version_count: d.version_count + 1,
      latest_version: version,
      audio_updated_at: version.created_at,
    }));
    setSelectedId(version.id);
    refetch();
  }

  function onVersionDeleted(versionId: string) {
    updateDemo((d) => {
      const versions = d.versions.filter((v) => v.id !== versionId);
      return { ...d, versions, version_count: versions.length, latest_version: versions[0] ?? null };
    });
    setSelectedId(null);
    refetch();
  }

  /** Puts a saved demo on screen, and in the player if it is loaded there. */
  function onDemoSaved(saved: DemoDetail) {
    updateDemo(() => saved);
    updateTrack((t) => (t.demoId === saved.id ? { ...t, demoTitle: saved.title, coverUrl: saved.cover_url } : t));
  }

  /** Saves one of the long text fields. */
  async function saveText(field: "notes" | "lyrics", text: string) {
    const saved = await api.updateDemo(demo.id, { [field]: text });
    updateDemo(() => saved);
  }

  return (
    <article>
      {editing ? (
        <DemoEditor demo={demo} onSaved={onDemoSaved} onClose={() => setEditing(false)} />
      ) : (
        <header className="flex flex-col gap-5 sm:flex-row sm:items-end sm:gap-6">
          <CoverArt demoId={demo.id} coverUrl={demo.cover_url} className="size-28 rounded-md sm:size-36" />
          <div className="min-w-0 flex-1">
            <h1 className="text-3xl font-bold leading-tight tracking-tight font-stretch-condensed wrap-break-word sm:text-4xl">
              {demo.title}
            </h1>
            <div className="mt-2.5 flex flex-wrap items-center gap-x-3 gap-y-1.5 text-muted">
              {demo.bpm !== null && <span className="tabular-nums">{demo.bpm} BPM</span>}
              {demo.musical_key && <span>{demo.musical_key}</span>}
              {demo.tags.map((tag) => (
                <span key={tag} className="rounded-sm bg-raised px-2 py-0.5 text-sm">
                  {tag}
                </span>
              ))}
              <span className="text-faint">
                Last bounce{" "}
                <time dateTime={demo.audio_updated_at} title={formatDateTime(demo.audio_updated_at)}>
                  {relativeTime(demo.audio_updated_at)}
                </time>
              </span>
            </div>
            <button type="button" onClick={() => setEditing(true)} className={`${button.secondary} mt-3.5`}>
              <PencilIcon size={18} />
              Edit details
            </button>
          </div>
        </header>
      )}

      <section aria-label="Versions" className="mt-8">
        <div className="mb-2 flex items-center justify-between gap-3">
          <h2 className="flex items-baseline gap-2 text-lg font-semibold font-stretch-semi-condensed">
            Versions
            <span className="text-sm font-normal tabular-nums text-faint">{demo.versions.length}</span>
          </h2>
          <button type="button" onClick={() => setUploading(true)} className={button.secondary}>
            <PlusIcon size={18} />
            New version
          </button>
        </div>
        <VersionList
          versions={demo.versions}
          viewedId={viewed?.id ?? null}
          onView={setSelectedId}
          onPlay={(version) => playTrack(trackFor(demo, version))}
        />
      </section>

      {viewed && (
        // Keyed by version: label editing and dialogs reset on a switch.
        <VersionPanel
          key={viewed.id}
          demo={demo}
          version={viewed}
          notes={notes}
          canDelete={demo.versions.length > 1}
          updateDemo={updateDemo}
          onDeleted={onVersionDeleted}
        />
      )}

      <TextSection
        title="General notes"
        text={demo.notes}
        addLabel="Add general notes"
        placeholder="Ideas, references, what this demo still needs"
        onSave={(text) => saveText("notes", text)}
      />
      <TextSection
        title="Lyrics"
        text={demo.lyrics}
        addLabel="Add lyrics"
        placeholder="One line of the song per line"
        onSave={(text) => saveText("lyrics", text)}
      />

      <div className="mt-10 border-t border-line pt-5">
        <button type="button" onClick={() => setDeletingDemo(true)} className={button.danger}>
          <TrashIcon size={18} />
          Delete demo
        </button>
      </div>

      {uploading && (
        <NewVersionModal
          demoId={demo.id}
          demoTitle={demo.title}
          nextNumber={newestNumber + 1}
          onClose={() => setUploading(false)}
          onUploaded={onVersionUploaded}
        />
      )}
      {deletingDemo && (
        <DeleteDemoDialog demo={demo} onClose={() => setDeletingDemo(false)} onDeleted={onDeleted} />
      )}
    </article>
  );
}

/** Everything about the viewed version: label, transport, waveform, notes, file facts. */
function VersionPanel({
  demo,
  version,
  notes,
  canDelete,
  updateDemo,
  onDeleted,
}: {
  demo: DemoDetail;
  version: Version;
  notes: ReturnType<typeof useVersionNotes>;
  canDelete: boolean;
  updateDemo: UpdateDemo;
  onDeleted(versionId: string): void;
}) {
  const { track, isPlaying, isLoading, playTrack, toggle, updateTrack } = usePlayer();
  const [confirmingDelete, setConfirmingDelete] = useState(false);

  const isLoaded = track?.versionId === version.id;
  const playingThis = isLoaded && isPlaying;
  const playFrom = (seconds: number) => playTrack(trackFor(demo, version), { seconds });

  return (
    <section aria-label={`Version ${version.version_number}`} className="mt-8">
      <div className="flex min-h-11 items-center gap-3">
        <VersionBadge number={version.version_number} className="h-7 px-2 text-base text-chalk" />
        <LabelEditor
          version={version}
          onSaved={(label) => {
            updateDemo((d) => ({ ...d, versions: d.versions.map((v) => (v.id === version.id ? { ...v, label } : v)) }));
            updateTrack((t) => (t.versionId === version.id ? { ...t, versionLabel: label } : t));
          }}
        />
      </div>

      <div className="mt-3 flex flex-wrap gap-2.5">
        <button
          type="button"
          onClick={() => (isLoaded ? toggle() : playTrack(trackFor(demo, version)))}
          className={`${button.primary} min-w-32`}
        >
          {isLoaded && isLoading ? <Spinner size={18} /> : playingThis ? <PauseIcon size={18} /> : <PlayIcon size={18} />}
          {playingThis ? "Pause" : "Play"}
        </button>
        <a href={downloadUrl(version.id)} download className={button.secondary}>
          <DownloadIcon size={18} />
          Download
        </a>
        {canDelete && (
          <button type="button" onClick={() => setConfirmingDelete(true)} className={`${button.quiet} sm:ml-auto`}>
            <TrashIcon size={18} />
            Delete version
          </button>
        )}
      </div>

      <div>
        <VersionWaveform demo={demo} version={version} notes={notes.notes} />
      </div>

      <NotesPanel
        versionNumber={version.version_number}
        duration={version.duration_sec}
        isLoaded={isLoaded}
        notes={notes}
        onPlayFrom={playFrom}
      />

      <dl className="mt-8 grid grid-cols-[auto_minmax(0,1fr)] gap-x-6 gap-y-2 border-t border-line pt-5 text-[0.9375rem]">
        <Fact term="File">
          <span className="wrap-break-word">{version.original_name}</span>
        </Fact>
        <Fact term="Format">
          <span className="tabular-nums">
            {formatAudioType(version.mime_type)}, {formatBytes(version.size_bytes)}
          </span>
        </Fact>
        <Fact term="Uploaded">{formatDateTime(version.created_at)}</Fact>
      </dl>

      {confirmingDelete && (
        <DeleteVersionDialog
          demoTitle={demo.title}
          version={version}
          onClose={() => setConfirmingDelete(false)}
          onDeleted={() => onDeleted(version.id)}
        />
      )}
    </section>
  );
}

/**
 * Connects the Waveform to the player. This is the one part of the page
 * that follows playback, so only it re-renders on every time update.
 */
function VersionWaveform({
  demo,
  version,
  notes,
}: {
  demo: DemoDetail;
  version: Version;
  notes: VersionNote[] | null;
}) {
  const { track, playTrack, seek } = usePlayer();
  const progress = usePlayerProgress();

  const isLoaded = track?.versionId === version.id;
  // The element knows the real length once it has loaded; before that, and
  // for a version that is not in the player, use what was stored on upload.
  const duration = isLoaded && progress.duration > 0 ? progress.duration : (version.duration_sec ?? 0);

  const markers = useMemo<WaveformMarker[]>(
    () => (notes ?? []).map((note) => ({ id: note.id, seconds: note.timestamp_sec, text: note.body })),
    [notes],
  );

  function onSeek(fraction: number) {
    if (isLoaded && duration > 0) {
      seek(fraction * duration); // already in the player: move, keep playing or paused
      return;
    }
    // Not in the player: load this version there and start at that spot.
    // Without a stored duration the player resolves the fraction itself.
    playTrack(trackFor(demo, version), duration > 0 ? { seconds: fraction * duration } : { fraction });
  }

  return (
    <Waveform
      peaks={version.peaks}
      duration={duration}
      position={isLoaded ? progress.currentTime : 0}
      markers={markers}
      onSeek={onSeek}
      onMarkerSelect={(marker) => playTrack(trackFor(demo, version), { seconds: marker.seconds })}
      label={`Waveform of version ${version.version_number}`}
    />
  );
}

/** The version's label, with an inline editor behind the pencil. */
function LabelEditor({ version, onSaved }: { version: Version; onSaved(label: string): void }) {
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState(version.label);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  function cancel() {
    setEditing(false);
    setError(null);
  }

  async function save(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const saved = await api.updateVersion(version.id, value.trim());
      onSaved(saved.label);
      setEditing(false);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  if (!editing) {
    return (
      <div className="flex min-w-0 flex-1 items-center gap-1">
        <p className={`min-w-0 wrap-break-word ${version.label ? "" : "text-faint"}`}>{version.label || "No label"}</p>
        <button
          type="button"
          onClick={() => {
            setValue(version.label);
            setEditing(true);
          }}
          aria-label={version.label ? "Edit label" : "Add a label"}
          title={version.label ? "Edit label" : "Add a label"}
          className="grid size-10 shrink-0 place-items-center rounded-md text-muted hover:bg-raised hover:text-chalk"
        >
          <PencilIcon size={18} />
        </button>
      </div>
    );
  }

  return (
    <div className="min-w-0 flex-1">
      <form
        onSubmit={save}
        onKeyDown={(event) => {
          if (event.key === "Escape" && !busy) cancel();
        }}
        className="flex flex-wrap gap-2"
      >
        <input
          type="text"
          value={value}
          onChange={(event) => setValue(event.currentTarget.value)}
          aria-label={`Label of version ${version.version_number}`}
          placeholder="e.g. louder snare, cut intro"
          maxLength={MAX_VERSION_LABEL}
          autoComplete="off"
          autoFocus
          disabled={busy}
          className={`${textInputCompact} w-full min-w-40 flex-1`}
        />
        <div className="flex gap-2">
          <button type="submit" disabled={busy} className={button.secondary}>
            Save
          </button>
          <button type="button" onClick={cancel} disabled={busy} className={button.quiet}>
            Cancel
          </button>
        </div>
      </form>
      {error && (
        <p role="alert" className="mt-1.5 text-sm text-danger">
          {error}
        </p>
      )}
    </div>
  );
}

function Fact({ term, children }: { term: string; children: ReactNode }) {
  return (
    <>
      <dt className="text-faint">{term}</dt>
      <dd className="min-w-0">{children}</dd>
    </>
  );
}

function DeleteVersionDialog({
  demoTitle,
  version,
  onClose,
  onDeleted,
}: {
  demoTitle: string;
  version: Version;
  onClose(): void;
  onDeleted(): void;
}) {
  const { track, stop } = usePlayer();
  const [deleting, setDeleting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function onConfirm() {
    setDeleting(true);
    setError(null);
    try {
      await api.deleteVersion(version.id);
    } catch (err) {
      // Already gone (deleted in another tab) counts as deleted. A 409 means
      // it has become the last version meanwhile: the server's message says so.
      if (!(err instanceof ApiError && err.status === 404)) {
        setError(errorMessage(err));
        setDeleting(false);
        return;
      }
    }
    if (track?.versionId === version.id) stop(); // its audio file no longer exists
    onDeleted();
  }

  const noteCount = version.note_count;

  return (
    <Modal title={`Delete version ${version.version_number}?`} onClose={onClose} busy={deleting}>
      <p className="text-muted">
        <strong className="font-semibold text-chalk">v{version.version_number}</strong> of {demoTitle}, its audio
        file{noteCount > 0 && ` and its ${noteCount === 1 ? "note" : `${noteCount} notes`}`} will be removed from
        the server. The other versions stay. This can't be undone.
      </p>

      {error && (
        <p role="alert" className="mt-4 rounded-md border border-danger/40 bg-danger/10 px-3.5 py-2.5 text-sm text-danger">
          Couldn't delete: {error}
        </p>
      )}

      <div className="mt-6 flex flex-col-reverse gap-2.5 sm:flex-row sm:justify-end">
        <button type="button" onClick={onClose} disabled={deleting} data-autofocus className={button.secondary}>
          Keep version
        </button>
        <button type="button" onClick={onConfirm} disabled={deleting} className={`${button.danger} bg-danger/10`}>
          {deleting ? <Spinner size={18} /> : <TrashIcon size={18} />}
          Delete version
        </button>
      </div>
    </Modal>
  );
}

function DeleteDemoDialog({
  demo,
  onClose,
  onDeleted,
}: {
  demo: DemoDetail;
  onClose(): void;
  onDeleted(demoId: string): void;
}) {
  const navigate = useNavigate();
  const { track, stop } = usePlayer();
  const [deleting, setDeleting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const versions = demo.versions.length;

  async function onConfirm() {
    setDeleting(true);
    setError(null);
    try {
      await api.deleteDemo(demo.id);
    } catch (err) {
      // Already gone (deleted in another tab) counts as deleted.
      if (!(err instanceof ApiError && err.status === 404)) {
        setError(errorMessage(err));
        setDeleting(false);
        return;
      }
    }
    if (track?.demoId === demo.id) stop(); // its audio file no longer exists
    onDeleted(demo.id);
    navigate("/", { replace: true });
  }

  return (
    <Modal title="Delete this demo?" onClose={onClose} busy={deleting}>
      <p className="text-muted">
        <strong className="font-semibold text-chalk">{demo.title}</strong> and{" "}
        {versions === 1 ? "its audio file" : `all ${versions} versions of its audio`}, with their notes, will be
        removed from the server. This can't be undone.
      </p>

      {error && (
        <p role="alert" className="mt-4 rounded-md border border-danger/40 bg-danger/10 px-3.5 py-2.5 text-sm text-danger">
          Couldn't delete: {error}
        </p>
      )}

      <div className="mt-6 flex flex-col-reverse gap-2.5 sm:flex-row sm:justify-end">
        <button type="button" onClick={onClose} disabled={deleting} data-autofocus className={button.secondary}>
          Keep demo
        </button>
        <button type="button" onClick={onConfirm} disabled={deleting} className={`${button.danger} bg-danger/10`}>
          {deleting ? <Spinner size={18} /> : <TrashIcon size={18} />}
          Delete demo
        </button>
      </div>
    </Modal>
  );
}
