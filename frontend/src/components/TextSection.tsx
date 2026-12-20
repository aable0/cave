import { useId, useState, type FormEvent } from "react";
import { errorMessage } from "../api/client";
import { PencilIcon, PlusIcon } from "./Icons";
import { button } from "./ui";

/** The server's limit for lyrics and general notes. */
const MAX_TEXT_LENGTH = 100_000;

interface TextSectionProps {
  title: string;
  text: string;
  /** The button shown while there is no text, e.g. "Add lyrics". */
  addLabel: string;
  placeholder: string;
  /** Stores the text; a rejection is shown under the editor. */
  onSave(text: string): Promise<void>;
}

/**
 * A long free-text field of a demo (general notes, lyrics): read as plain
 * text with its line breaks, edited in place in a textarea.
 */
export function TextSection({ title, text, addLabel, placeholder, onSave }: TextSectionProps) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(text);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const headingId = useId();

  function open() {
    setDraft(text);
    setError(null);
    setEditing(true);
  }

  async function save(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      // Trailing blank lines are noise; line breaks inside are the content.
      await onSave(draft.trimEnd());
      setEditing(false);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section aria-labelledby={headingId} className="mt-8 border-t border-line pt-4">
      <div className="flex min-h-11 items-center justify-between gap-3">
        <h2 id={headingId} className="text-lg font-semibold font-stretch-semi-condensed">
          {title}
        </h2>
        {!editing && text && (
          <button
            type="button"
            onClick={open}
            aria-label={`Edit ${title.toLowerCase()}`}
            title="Edit"
            className="grid size-11 shrink-0 place-items-center rounded-md text-muted hover:bg-raised hover:text-chalk"
          >
            <PencilIcon size={18} />
          </button>
        )}
      </div>

      {editing ? (
        <form onSubmit={save}>
          <textarea
            value={draft}
            onChange={(event) => setDraft(event.currentTarget.value)}
            aria-labelledby={headingId}
            placeholder={placeholder}
            maxLength={MAX_TEXT_LENGTH}
            // Tall enough to show a short text whole; longer ones scroll.
            rows={Math.min(Math.max(draft.split("\n").length + 1, 5), 18)}
            autoFocus
            disabled={busy}
            className="block w-full resize-y rounded-md border border-line bg-surface px-3.5 py-3 text-base leading-relaxed text-chalk placeholder:text-faint focus:border-lamp focus:outline-none focus-visible:outline-none"
          />
          {error && (
            <p role="alert" className="mt-2 text-sm text-danger">
              {error}
            </p>
          )}
          <div className="mt-3 flex gap-2">
            <button type="submit" disabled={busy} className={button.strong}>
              {busy ? "Saving…" : "Save"}
            </button>
            <button type="button" onClick={() => setEditing(false)} disabled={busy} className={button.quiet}>
              Cancel
            </button>
          </div>
        </form>
      ) : text ? (
        <p className="max-w-[70ch] whitespace-pre-wrap leading-relaxed wrap-break-word text-chalk/90">{text}</p>
      ) : (
        <button type="button" onClick={open} className={`${button.quiet} -ml-4`}>
          <PlusIcon size={18} />
          {addLabel}
        </button>
      )}
    </section>
  );
}
