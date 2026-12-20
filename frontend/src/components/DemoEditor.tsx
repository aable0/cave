import { useEffect, useId, useMemo, useState, type FormEvent } from "react";
import { api, errorMessage, type DemoDetail, type UpdateDemoInput } from "../api/client";
import { COVER_ACCEPT, coverFileProblem } from "../lib/coverFile";
import { CoverArt } from "./CoverArt";
import { ImageIcon, TrashIcon } from "./Icons";
import { TagInput } from "./TagInput";
import { button, textInput } from "./ui";

/** The server's limits (SPEC.md section 6). */
const MAX_TITLE_LENGTH = 200;
const MAX_KEY_LENGTH = 32;
const MAX_BPM = 999;

interface DemoEditorProps {
  demo: DemoDetail;
  /** Called after each step the server accepted, with the demo as it now is. */
  onSaved(demo: DemoDetail): void;
  onClose(): void;
}

function sameTags(a: string[], b: string[]): boolean {
  return a.length === b.length && a.every((tag) => b.includes(tag));
}

/** "" clears the tempo; anything else must be a whole number from 1 to 999. */
function readBpm(text: string): { bpm: number | null } | { problem: string } {
  const trimmed = text.trim();
  if (trimmed === "") return { bpm: null };
  const bpm = Number(trimmed);
  if (!Number.isInteger(bpm) || bpm < 1 || bpm > MAX_BPM) {
    return { problem: `BPM is a whole number from 1 to ${MAX_BPM}. Leave it empty if you don't know it.` };
  }
  return { bpm };
}

/**
 * Edits a demo's own details in place of its header: cover, title, tempo,
 * key and tags. Lyrics and general notes have their own editors further
 * down the page (TextSection); versions and their labels are edited where
 * they are listed.
 */
export function DemoEditor({ demo, onSaved, onClose }: DemoEditorProps) {
  const [title, setTitle] = useState(demo.title);
  const [bpm, setBpm] = useState(demo.bpm === null ? "" : String(demo.bpm));
  const [musicalKey, setMusicalKey] = useState(demo.musical_key ?? "");
  const [tags, setTags] = useState(demo.tags);
  const [coverFile, setCoverFile] = useState<File | null>(null);
  const [removeCover, setRemoveCover] = useState(false);
  // Why the last chosen image was refused. A refused file is not kept, so
  // the cover shown stays the one that would be saved.
  const [coverProblem, setCoverProblem] = useState<string | null>(null);
  const [knownTags, setKnownTags] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const titleId = useId();
  const bpmId = useId();
  const keyId = useId();
  const tagsId = useId();
  const coverId = useId();
  const coverHintId = useId();

  // Tags used on other demos, offered as suggestions. Optional: without
  // them the field still works.
  useEffect(() => {
    const controller = new AbortController();
    api
      .listTags(controller.signal)
      .then((list) => setKnownTags(list.map((tag) => tag.name)))
      .catch(() => {});
    return () => controller.abort();
  }, []);

  // A local preview of the chosen image, released when it is replaced.
  const previewUrl = useMemo(() => (coverFile ? URL.createObjectURL(coverFile) : null), [coverFile]);
  useEffect(
    () => () => {
      if (previewUrl) URL.revokeObjectURL(previewUrl);
    },
    [previewUrl],
  );

  const shownCover = previewUrl ?? (removeCover ? null : demo.cover_url);

  async function onSubmit(event: FormEvent) {
    event.preventDefault();
    if (busy) return;

    const nextTitle = title.trim();
    if (nextTitle === "") return setError("A demo needs a title.");
    const tempo = readBpm(bpm);
    if ("problem" in tempo) return setError(tempo.problem);
    const nextKey = musicalKey.trim() || null;

    // Only what changed is sent, so an untouched field is never overwritten.
    const changes: UpdateDemoInput = {};
    if (nextTitle !== demo.title) changes.title = nextTitle;
    if (tempo.bpm !== demo.bpm) changes.bpm = tempo.bpm;
    if (nextKey !== demo.musical_key) changes.musical_key = nextKey;
    if (!sameTags(tags, demo.tags)) changes.tags = tags;

    setBusy(true);
    setError(null);
    try {
      // Two requests: the details, then the cover. Each success is reported
      // at once, so if the second fails the first is already on screen and
      // pressing Save again only retries what is left.
      let latest = demo;
      if (Object.keys(changes).length > 0) {
        latest = await api.updateDemo(demo.id, changes);
        onSaved(latest);
      }
      if (coverFile) {
        latest = await api.putCover(demo.id, coverFile);
        onSaved(latest);
      } else if (removeCover && latest.cover_url !== null) {
        await api.deleteCover(demo.id); // 204: no body to apply
        onSaved({ ...latest, cover_url: null });
      }
      onClose();
    } catch (err) {
      setError(errorMessage(err));
      setBusy(false);
    }
  }

  return (
    <form onSubmit={onSubmit} noValidate aria-label={`Edit ${demo.title}`}>
      <div className="flex flex-col gap-5 sm:flex-row sm:gap-6">
        <div className="shrink-0">
          <div className="flex items-end gap-3 sm:block">
            <CoverArt demoId={demo.id} coverUrl={shownCover} className="size-28 rounded-md sm:size-36" />
            <div className="flex flex-col items-start gap-1 sm:mt-2">
              <label
                htmlFor={coverId}
                className={`${button.secondary} cursor-pointer focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-lamp ${
                  busy ? "pointer-events-none opacity-50" : ""
                }`}
              >
                <ImageIcon size={18} />
                {shownCover ? "Change cover" : "Add cover"}
                <input
                  id={coverId}
                  type="file"
                  accept={COVER_ACCEPT}
                  disabled={busy}
                  aria-describedby={coverHintId}
                  aria-invalid={coverProblem !== null}
                  onChange={(event) => {
                    const file = event.currentTarget.files?.[0] ?? null;
                    event.currentTarget.value = ""; // choosing the same file again still fires
                    if (!file) return;
                    const problem = coverFileProblem(file);
                    setCoverProblem(problem);
                    if (problem) return;
                    setCoverFile(file);
                    setRemoveCover(false);
                    setError(null);
                  }}
                  className="sr-only"
                />
              </label>
              {shownCover && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => {
                    setCoverFile(null);
                    setRemoveCover(true);
                    setCoverProblem(null);
                  }}
                  className={`${button.quiet} px-3`}
                >
                  <TrashIcon size={18} />
                  Remove cover
                </button>
              )}
            </div>
          </div>
          <p id={coverHintId} className={`mt-2 max-w-44 text-sm ${coverProblem ? "text-danger" : "text-faint"}`}>
            {coverProblem ?? "JPEG, PNG or WebP, up to 10 MB."}
          </p>
        </div>

        <div className="min-w-0 flex-1">
          <label htmlFor={titleId} className="mb-1.5 block text-sm font-medium text-muted">
            Title
          </label>
          <input
            id={titleId}
            type="text"
            value={title}
            onChange={(event) => setTitle(event.currentTarget.value)}
            maxLength={MAX_TITLE_LENGTH}
            disabled={busy}
            autoComplete="off"
            autoFocus
            className={textInput}
          />

          <div className="mt-4 flex gap-3">
            <div className="w-24 shrink-0">
              <label htmlFor={bpmId} className="mb-1.5 block text-sm font-medium text-muted">
                BPM
              </label>
              <input
                id={bpmId}
                type="text"
                inputMode="numeric"
                value={bpm}
                onChange={(event) => setBpm(event.currentTarget.value)}
                maxLength={3}
                disabled={busy}
                autoComplete="off"
                className={`${textInput} tabular-nums`}
              />
            </div>
            <div className="min-w-0 flex-1">
              <label htmlFor={keyId} className="mb-1.5 block text-sm font-medium text-muted">
                Key
              </label>
              <input
                id={keyId}
                type="text"
                value={musicalKey}
                onChange={(event) => setMusicalKey(event.currentTarget.value)}
                maxLength={MAX_KEY_LENGTH}
                disabled={busy}
                autoComplete="off"
                autoCorrect="off"
                spellCheck={false}
                className={textInput}
              />
            </div>
          </div>

          <label htmlFor={tagsId} className="mb-1.5 mt-4 block text-sm font-medium text-muted">
            Tags
          </label>
          <TagInput id={tagsId} value={tags} onChange={setTags} suggestions={knownTags} disabled={busy} />
        </div>
      </div>

      {error && (
        <p role="alert" className="mt-4 rounded-md border border-danger/40 bg-danger/10 px-3.5 py-2.5 text-sm text-danger">
          {error}
        </p>
      )}

      <div className="mt-5 flex gap-2 border-b border-line pb-6">
        <button type="submit" disabled={busy} className={`${button.strong} min-w-28`}>
          {busy ? "Saving…" : "Save details"}
        </button>
        <button type="button" onClick={onClose} disabled={busy} className={button.quiet}>
          Cancel
        </button>
      </div>
    </form>
  );
}
