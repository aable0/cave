import { useCallback, useEffect, useState } from "react";
import {
  api,
  errorMessage,
  isAbort,
  type CreateNoteInput,
  type UpdateNoteInput,
  type VersionNote,
} from "../api/client";

/** The API's order: by timestamp, earliest first; ties by when they were written. */
function sortNotes(notes: VersionNote[]): VersionNote[] {
  return [...notes].sort(
    (a, b) => a.timestamp_sec - b.timestamp_sec || a.created_at.localeCompare(b.created_at),
  );
}

export interface VersionNotes {
  /** null while loading, or after a failed load. */
  notes: VersionNote[] | null;
  /** Why the list could not be loaded. */
  error: string | null;
  reload(): void;
  /** These reject with the API's error; the list is only changed on success. */
  add(input: CreateNoteInput): Promise<void>;
  update(noteId: string, changes: UpdateNoteInput): Promise<void>;
  remove(noteId: string): Promise<void>;
}

/**
 * The timestamped notes of ONE version (notes belong to a version, not to
 * the demo). Changing `versionId` drops the old list at once and
 * loads the new one, so one version's notes never show under another.
 *
 * `onCountChange` reports +1 / -1 so the caller can keep a displayed
 * note count in step without reloading the demo.
 */
export function useVersionNotes(
  versionId: string | null,
  onCountChange: (versionId: string, delta: number) => void,
): VersionNotes {
  // Tagged with the version they belong to: a list for another version is
  // treated as "not loaded", even on the render before the effect runs.
  const [loaded, setLoaded] = useState<{ versionId: string; notes: VersionNote[] } | null>(null);
  const [failed, setFailed] = useState<{ versionId: string; message: string } | null>(null);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!versionId) return;
    const controller = new AbortController();
    setFailed(null);
    api
      .listNotes(versionId, controller.signal)
      .then((notes) => setLoaded({ versionId, notes: sortNotes(notes) }))
      .catch((err: unknown) => {
        if (!isAbort(err)) setFailed({ versionId, message: errorMessage(err) });
      });
    return () => controller.abort();
  }, [versionId, attempt]);

  /** Applies a change only if the list on screen is still the one it was made for. */
  const change = useCallback((forVersion: string, fn: (notes: VersionNote[]) => VersionNote[]) => {
    setLoaded((current) =>
      current && current.versionId === forVersion ? { versionId: forVersion, notes: sortNotes(fn(current.notes)) } : current,
    );
  }, []);

  const add = useCallback(
    async (input: CreateNoteInput) => {
      if (!versionId) return;
      const note = await api.createNote(versionId, input);
      change(versionId, (notes) => [...notes, note]);
      onCountChange(versionId, 1);
    },
    [versionId, change, onCountChange],
  );

  const update = useCallback(
    async (noteId: string, changes: UpdateNoteInput) => {
      if (!versionId) return;
      const note = await api.updateNote(noteId, changes);
      change(versionId, (notes) => notes.map((n) => (n.id === noteId ? note : n)));
    },
    [versionId, change],
  );

  const remove = useCallback(
    async (noteId: string) => {
      if (!versionId) return;
      await api.deleteNote(noteId);
      change(versionId, (notes) => notes.filter((n) => n.id !== noteId));
      onCountChange(versionId, -1);
    },
    [versionId, change, onCountChange],
  );

  const reload = useCallback(() => setAttempt((n) => n + 1), []);

  const current = loaded && loaded.versionId === versionId ? loaded.notes : null;
  const error = !current && failed && failed.versionId === versionId ? failed.message : null;
  return { notes: current, error, reload, add, update, remove };
}
