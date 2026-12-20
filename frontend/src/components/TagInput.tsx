import { useState, type KeyboardEvent } from "react";
import { CloseIcon, PlusIcon } from "./Icons";

/** The server's limits (SPEC.md section 6). */
export const MAX_TAGS = 30;
export const MAX_TAG_LENGTH = 50;

/** How many existing tags are offered at once. */
const MAX_SUGGESTIONS = 8;

/** A tag as the server stores it: trimmed and lowercased. */
function normalize(text: string): string {
  return text.trim().toLowerCase().slice(0, MAX_TAG_LENGTH);
}

interface TagInputProps {
  id: string;
  value: string[];
  onChange(tags: string[]): void;
  /** Tags already used on other demos, offered as one-tap additions. */
  suggestions: string[];
  disabled?: boolean;
}

/**
 * Edits a demo's tags: chips that are removed with a tap, and a text field
 * that turns what is typed into a tag on Enter, a comma, or leaving the field.
 */
export function TagInput({ id, value, onChange, suggestions, disabled = false }: TagInputProps) {
  const [text, setText] = useState("");
  const full = value.length >= MAX_TAGS;

  /** Adds every comma-separated name in `raw` that is new. */
  function add(raw: string) {
    const next = [...value];
    for (const part of raw.split(",")) {
      const tag = normalize(part);
      if (tag && !next.includes(tag) && next.length < MAX_TAGS) next.push(tag);
    }
    if (next.length !== value.length) onChange(next);
    setText("");
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === "Enter") {
      // Enter adds the tag; it must not save the whole form mid-word.
      event.preventDefault();
      if (text.trim()) add(text);
    } else if (event.key === "Backspace" && text === "" && value.length > 0) {
      onChange(value.slice(0, -1));
    }
  }

  const typed = normalize(text);
  const offered = suggestions
    .filter((name) => !value.includes(name) && (typed === "" || name.includes(typed)))
    .slice(0, MAX_SUGGESTIONS);

  return (
    <div>
      {value.length > 0 && (
        <ul className="-mt-1 mb-1 flex flex-wrap gap-x-1.5">
          {value.map((tag) => (
            <li key={tag}>
              <button
                type="button"
                disabled={disabled}
                onClick={() => onChange(value.filter((other) => other !== tag))}
                aria-label={`Remove tag ${tag}`}
                title="Remove"
                className="group flex min-h-11 items-center disabled:opacity-50"
              >
                <span className="flex items-center gap-1 rounded-full bg-raised py-1 pr-1.5 pl-3 text-sm text-chalk group-hover:bg-line">
                  <span className="max-w-48 truncate">{tag}</span>
                  <CloseIcon size={14} className="text-muted" />
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}

      <input
        id={id}
        type="text"
        value={text}
        disabled={disabled || full}
        onChange={(event) => {
          const next = event.currentTarget.value;
          // A comma finishes a tag, whether typed or pasted.
          if (next.includes(",")) add(next);
          else setText(next);
        }}
        onKeyDown={onKeyDown}
        onBlur={() => {
          if (text.trim()) add(text);
        }}
        placeholder={full ? `${MAX_TAGS} tags is the limit` : value.length ? "Add another" : "e.g. house, sketch, needs-mix"}
        maxLength={MAX_TAG_LENGTH + 1}
        autoComplete="off"
        autoCapitalize="none"
        autoCorrect="off"
        spellCheck={false}
        enterKeyHint="done"
        className="block min-h-11 w-full rounded-md border border-line bg-surface px-3.5 text-base text-chalk placeholder:text-faint focus:border-lamp focus:outline-none focus-visible:outline-none disabled:opacity-60"
      />

      {offered.length > 0 && !full && (
        <ul aria-label="Tags you already use" className="flex flex-wrap gap-x-1.5">
          {offered.map((name) => (
            <li key={name}>
              <button
                type="button"
                disabled={disabled}
                // Keeps focus (and the phone keyboard) in the text field.
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => add(name)}
                aria-label={`Add tag ${name}`}
                className="group flex min-h-11 items-center disabled:opacity-50"
              >
                <span className="flex items-center gap-1 rounded-full border border-line py-1 pr-3 pl-2 text-sm text-muted group-hover:border-muted group-hover:text-chalk">
                  <PlusIcon size={14} />
                  {name}
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
