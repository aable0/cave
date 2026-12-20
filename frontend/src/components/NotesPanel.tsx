import { useId, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { errorMessage, type VersionNote } from "../api/client";
import { usePlayer, usePlayerProgress } from "../context/PlayerContext";
import { formatTime, formatTimestampInput, parseTimestamp } from "../lib/format";
import type { VersionNotes } from "../lib/useVersionNotes";
import { ClockIcon, PencilIcon, Spinner, TrashIcon } from "./Icons";
import { button, textInputCompact as smallInput } from "./ui";

/** The server's limit for a note. */
const MAX_NOTE_LENGTH = 2000;

interface NotesPanelProps {
  versionNumber: number;
  /** The version's length if known, to refuse timestamps beyond its end. */
  duration: number | null;
  /** Whether this version is the one loaded in the player. */
  isLoaded: boolean;
  notes: VersionNotes;
  /** Play this version from a note's timestamp. */
  onPlayFrom(seconds: number): void;
}

/** Why a typed timestamp can't be used, or the seconds it stands for. */
function readTimestamp(text: string, duration: number | null): { seconds: number } | { problem: string } {
  const seconds = parseTimestamp(text);
  if (seconds === null) return { problem: "Enter a time like 1:23." };
  if (duration !== null && seconds > duration) {
    return { problem: `This version is ${formatTime(duration)} long.` };
  }
  return { seconds };
}

const iconButton =
  "grid size-10 shrink-0 place-items-center rounded-md text-muted hover:bg-raised hover:text-chalk disabled:opacity-40";

/**
 * The timestamped notes of the viewed version: the list, and the form that
 * adds one. Notes are tied to a version, so everything here
 * changes when another version is selected.
 */
export function NotesPanel({ versionNumber, duration, isLoaded, notes, onPlayFrom }: NotesPanelProps) {
  const list = notes.notes;

  return (
    <section aria-label={`Notes on version ${versionNumber}`} className="mt-6">
      <h3 className="flex items-baseline gap-2 text-lg font-semibold font-stretch-semi-condensed">
        Notes on v{versionNumber}
        {list && list.length > 0 && <span className="text-sm font-normal tabular-nums text-faint">{list.length}</span>}
      </h3>

      {notes.error && (
        <div role="alert" className="mt-3 flex flex-wrap items-center justify-between gap-3 rounded-md border border-danger/40 bg-danger/10 px-3.5 py-2.5">
          <p className="text-sm text-danger">Couldn't load the notes: {notes.error}</p>
          <button type="button" onClick={notes.reload} className={button.secondary}>
            Try again
          </button>
        </div>
      )}

      {list === null && !notes.error && (
        <div role="status" aria-label="Loading notes" className="mt-3 text-muted">
          <Spinner size={20} />
        </div>
      )}

      {list !== null && list.length === 0 && (
        <p className="mt-2 text-muted">
          No notes on this version yet. Add one at the moment you want to remember.
        </p>
      )}

      {list !== null && list.length > 0 && (
        <ol className="mt-2 border-t border-line">
          {list.map((note) => (
            <NoteRow key={note.id} note={note} duration={duration} notes={notes} onPlayFrom={onPlayFrom} />
          ))}
        </ol>
      )}

      {list !== null && <AddNoteForm duration={duration} isLoaded={isLoaded} onAdd={notes.add} />}
    </section>
  );
}

function NoteRow({
  note,
  duration,
  notes,
  onPlayFrom,
}: {
  note: VersionNote;
  duration: number | null;
  notes: VersionNotes;
  onPlayFrom(seconds: number): void;
}) {
  const [mode, setMode] = useState<"view" | "edit" | "confirm-delete">("view");
  const [time, setTime] = useState("");
  const [body, setBody] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  function startEdit() {
    setTime(formatTimestampInput(note.timestamp_sec));
    setBody(note.body);
    setError(null);
    setMode("edit");
  }

  function backToView() {
    setError(null);
    setMode("view");
  }

  async function save(event: FormEvent) {
    event.preventDefault();
    const parsed = readTimestamp(time, duration);
    if ("problem" in parsed) return setError(parsed.problem);
    if (body.trim() === "") return setError("Write the note, or delete it instead.");
    setBusy(true);
    setError(null);
    try {
      await notes.update(note.id, { timestamp_sec: parsed.seconds, body: body.trim() });
      setMode("view");
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    setBusy(true);
    setError(null);
    try {
      await notes.remove(note.id); // on success this row unmounts
    } catch (err) {
      setError(errorMessage(err));
      setBusy(false);
    }
  }

  function cancelOnEscape(event: KeyboardEvent) {
    if (event.key === "Escape" && !busy) backToView();
  }

  if (mode === "edit") {
    return (
      <li className="border-b border-line py-2.5">
        <form onSubmit={save} onKeyDown={cancelOnEscape} className="flex flex-wrap items-start gap-2" noValidate>
          <input
            type="text"
            value={time}
            onChange={(event) => setTime(event.currentTarget.value)}
            aria-label="Timestamp"
            inputMode="decimal"
            autoComplete="off"
            disabled={busy}
            className={`${smallInput} w-24 text-center tabular-nums`}
          />
          <input
            type="text"
            value={body}
            onChange={(event) => setBody(event.currentTarget.value)}
            aria-label="Note"
            maxLength={MAX_NOTE_LENGTH}
            autoComplete="off"
            autoFocus
            disabled={busy}
            className={`${smallInput} w-full min-w-40 flex-1`}
          />
          <div className="flex gap-2">
            <button type="submit" disabled={busy} className={button.secondary}>
              Save
            </button>
            <button type="button" onClick={backToView} disabled={busy} className={button.quiet}>
              Cancel
            </button>
          </div>
        </form>
        {error && (
          <p role="alert" className="mt-1.5 text-sm text-danger">
            {error}
          </p>
        )}
      </li>
    );
  }

  if (mode === "confirm-delete") {
    return (
      <li className="border-b border-line py-2.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="min-w-0 text-muted">
            Delete the note at <span className="tabular-nums text-chalk">{formatTime(note.timestamp_sec)}</span>?
          </p>
          <div className="flex gap-2">
            <button type="button" onClick={backToView} disabled={busy} autoFocus className={button.secondary}>
              Keep
            </button>
            <button type="button" onClick={remove} disabled={busy} className={button.danger}>
              Delete note
            </button>
          </div>
        </div>
        {error && (
          <p role="alert" className="mt-1.5 text-sm text-danger">
            Couldn't delete: {error}
          </p>
        )}
      </li>
    );
  }

  return (
    <li className="flex items-start gap-2 border-b border-line py-1.5 sm:gap-3">
      <button
        type="button"
        onClick={() => onPlayFrom(note.timestamp_sec)}
        aria-label={`Play from ${formatTime(note.timestamp_sec)}`}
        title="Play from here"
        className="mt-0.5 inline-flex h-9 min-w-14 shrink-0 items-center justify-center rounded-full border border-line px-2.5 text-sm font-semibold tabular-nums hover:border-muted hover:bg-raised"
      >
        {formatTime(note.timestamp_sec)}
      </button>
      <p className="min-w-0 flex-1 self-center whitespace-pre-wrap py-1.5 leading-snug wrap-break-word">{note.body}</p>
      <div className="flex shrink-0">
        <button type="button" onClick={startEdit} aria-label="Edit note" title="Edit note" className={iconButton}>
          <PencilIcon size={18} />
        </button>
        <button
          type="button"
          onClick={() => setMode("confirm-delete")}
          aria-label="Delete note"
          title="Delete note"
          className={iconButton}
        >
          <TrashIcon size={18} />
        </button>
      </div>
    </li>
  );
}

function AddNoteForm({
  duration,
  isLoaded,
  onAdd,
}: {
  duration: number | null;
  isLoaded: boolean;
  onAdd: VersionNotes["add"];
}) {
  const { getCurrentTime } = usePlayer();
  const [time, setTime] = useState("");
  const [body, setBody] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const bodyRef = useRef<HTMLInputElement>(null);
  const timeId = useId();
  const bodyId = useId();

  /** Whole seconds: a note marks a moment, not a sample. */
  const stampNow = () => setTime(formatTime(Math.floor(getCurrentTime())));

  async function onSubmit(event: FormEvent) {
    event.preventDefault();
    if (busy) return;
    const parsed = readTimestamp(time, duration);
    if ("problem" in parsed) return setError(time.trim() === "" ? "Set the time this note is about." : parsed.problem);
    if (body.trim() === "") return setError("Write the note first.");
    setBusy(true);
    setError(null);
    try {
      await onAdd({ timestamp_sec: parsed.seconds, body: body.trim() });
      // Ready for the next one: an empty time is stamped again on typing.
      setTime("");
      setBody("");
      bodyRef.current?.focus();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form onSubmit={onSubmit} className="mt-3" noValidate>
      <div className="flex flex-wrap items-end gap-2">
        <div>
          <label htmlFor={timeId} className="mb-1 block text-sm font-medium text-muted">
            Time
          </label>
          <div className="flex gap-2">
            <input
              id={timeId}
              type="text"
              value={time}
              onChange={(event) => {
                setTime(event.currentTarget.value);
                setError(null);
              }}
              placeholder="0:00"
              inputMode="decimal"
              autoComplete="off"
              disabled={busy}
              className={`${smallInput} w-24 text-center tabular-nums`}
            />
            {isLoaded && <StampButton onStamp={stampNow} disabled={busy} />}
          </div>
        </div>
        <div className="min-w-48 flex-1">
          <label htmlFor={bodyId} className="mb-1 block text-sm font-medium text-muted">
            Note
          </label>
          <input
            ref={bodyRef}
            id={bodyId}
            type="text"
            value={body}
            onChange={(event) => {
              const next = event.currentTarget.value;
              // Starting to type captures the moment being heard, unless a
              // time was already set by hand or with the button.
              if (isLoaded && body === "" && next !== "" && time.trim() === "") stampNow();
              setBody(next);
              setError(null);
            }}
            maxLength={MAX_NOTE_LENGTH}
            placeholder="e.g. duck the pad on the chorus"
            autoComplete="off"
            disabled={busy}
            className={`${smallInput} w-full`}
          />
        </div>
        <button type="submit" disabled={busy} className={`${button.secondary} w-full sm:w-auto`}>
          {busy && <Spinner size={18} />}
          Add note
        </button>
      </div>
      {error ? (
        <p role="alert" className="mt-1.5 text-sm text-danger">
          {error}
        </p>
      ) : (
        !isLoaded && (
          <p className="mt-1.5 text-sm text-faint">Play this version and the time fills in as you start typing.</p>
        )
      )}
    </form>
  );
}

/** Sets the note's time to where playback is right now; shows that time live. */
function StampButton({ onStamp, disabled }: { onStamp(): void; disabled: boolean }) {
  const { currentTime } = usePlayerProgress();
  const now = formatTime(Math.floor(currentTime));
  return (
    <button
      type="button"
      onClick={onStamp}
      disabled={disabled}
      aria-label={`Use the current time, ${now}`}
      title="Use the current playback time"
      className={`${button.secondary} px-3 tabular-nums`}
    >
      <ClockIcon size={18} />
      {now}
    </button>
  );
}
