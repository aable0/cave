import { useEffect, useRef, useState } from "react";
import type { TagCount } from "../api/client";
import type { LibraryFilters as Filters, LibrarySort } from "../lib/useLibrary";
import { CloseIcon, SearchIcon } from "./Icons";

/** How long typing must pause before the search is sent. */
const SEARCH_DELAY_MS = 250;

const SORTS: { value: LibrarySort; label: string }[] = [
  { value: "audio_updated_at", label: "Last audio update" },
  { value: "created_at", label: "Created date" },
];

interface LibraryFiltersProps {
  filters: Filters;
  allTags: TagCount[];
  onChange(change: Partial<Filters>): void;
}

/** Search, order and tag chips above the demo list. */
export function LibraryFilters({ filters, allTags, onChange }: LibraryFiltersProps) {
  function toggleTag(name: string) {
    const selected = filters.tags.includes(name);
    onChange({ tags: selected ? filters.tags.filter((tag) => tag !== name) : [...filters.tags, name] });
  }

  return (
    <div className="mt-5">
      <div className="flex flex-col gap-2.5 sm:flex-row sm:items-center">
        <SearchField value={filters.q} onSearch={(q) => onChange({ q })} />

        <div role="group" aria-label="Order" className="flex shrink-0">
          {SORTS.map((sort) => {
            const active = filters.sort === sort.value;
            return (
              <button
                key={sort.value}
                type="button"
                aria-pressed={active}
                onClick={() => onChange({ sort: sort.value })}
                className={`-ml-px min-h-11 flex-1 border border-line px-3 text-sm font-medium whitespace-nowrap transition-colors first:ml-0 first:rounded-l-md last:rounded-r-md ${
                  active ? "bg-raised text-chalk" : "text-muted hover:text-chalk"
                }`}
              >
                {sort.label}
              </button>
            );
          })}
        </div>
      </div>

      {allTags.length > 0 && (
        // One scrolling row: a long tag list must not push the demos down
        // the screen on a phone. The negative margin lets it run edge to edge.
        <div
          role="group"
          aria-label="Filter by tag"
          className="-mx-4 mt-1.5 flex gap-1.5 overflow-x-auto px-4 [scrollbar-width:none] sm:mx-0 sm:flex-wrap sm:overflow-visible sm:px-0"
        >
          {allTags.map((tag) => {
            const selected = filters.tags.includes(tag.name);
            return (
              // 44px tall for thumbs; the pill drawn inside is smaller.
              <button
                key={tag.name}
                type="button"
                aria-pressed={selected}
                onClick={() => toggleTag(tag.name)}
                className="group flex min-h-11 shrink-0 items-center"
              >
                <span
                  className={`flex items-center gap-1.5 rounded-full border px-3 py-1 text-sm transition-colors ${
                    selected
                      ? "border-chalk bg-chalk font-semibold text-ground"
                      : "border-line text-muted group-hover:border-muted group-hover:text-chalk"
                  }`}
                >
                  {tag.name}
                  <span className={`text-xs tabular-nums ${selected ? "text-ground/70" : "text-faint"}`}>
                    {tag.demo_count}
                  </span>
                </span>
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}

/**
 * The search box. It keeps its own text so typing is never held up, and
 * reports it after a short pause (or at once on Enter or clear).
 */
function SearchField({ value, onSearch }: { value: string; onSearch(q: string): void }) {
  const [text, setText] = useState(value);
  const timer = useRef<number | null>(null);

  // Follows changes made elsewhere, such as "Clear filters".
  useEffect(() => setText(value), [value]);
  useEffect(
    () => () => {
      if (timer.current !== null) window.clearTimeout(timer.current);
    },
    [],
  );

  function report(next: string, delay: number) {
    if (timer.current !== null) window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => {
      timer.current = null;
      onSearch(next);
    }, delay);
  }

  return (
    <form
      role="search"
      className="relative min-w-0 flex-1"
      onSubmit={(event) => {
        event.preventDefault();
        report(text, 0);
      }}
    >
      <SearchIcon size={18} className="pointer-events-none absolute top-1/2 left-3.5 -translate-y-1/2 text-faint" />
      <input
        type="text"
        inputMode="search"
        enterKeyHint="search"
        value={text}
        onChange={(event) => {
          const next = event.currentTarget.value;
          setText(next);
          report(next, SEARCH_DELAY_MS);
        }}
        aria-label="Search demos"
        placeholder="Search titles and notes"
        autoComplete="off"
        autoCorrect="off"
        spellCheck={false}
        className="block min-h-11 w-full rounded-md border border-line bg-surface pr-11 pl-10 text-base text-chalk placeholder:text-faint focus:border-lamp focus:outline-none focus-visible:outline-none"
      />
      {text !== "" && (
        <button
          type="button"
          onClick={() => {
            setText("");
            report("", 0);
          }}
          aria-label="Clear search"
          title="Clear search"
          className="absolute top-0 right-0 grid size-11 place-items-center rounded-md text-muted hover:text-chalk"
        >
          <CloseIcon size={18} />
        </button>
      )}
    </form>
  );
}
