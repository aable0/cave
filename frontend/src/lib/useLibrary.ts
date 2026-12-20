import { useCallback, useMemo, useRef, useState } from "react";
import { api, errorMessage, isAbort, type DemoSummary, type TagCount } from "../api/client";

export type LibrarySort = "audio_updated_at" | "created_at";

/** What the library list is narrowed and ordered by. */
export interface LibraryFilters {
  /** Search text, matched by the server against title and general notes. */
  q: string;
  sort: LibrarySort;
  /** Demos must carry every one of these tags. */
  tags: string[];
}

/**
 * The demo list with its filters, held above the routes so returning to the
 * library is instant and shows the same search, tags and order.
 */
export interface LibraryState {
  /** null until the first load finishes. */
  demos: DemoSummary[] | null;
  loading: boolean;
  error: string | null;
  filters: LibraryFilters;
  /** True when search text or tags hide part of the library. */
  isFiltered: boolean;
  /** Every tag in use, for the filter chips; empty until loaded. */
  allTags: TagCount[];
  /** Changes take effect on the next refresh (the library page refreshes when `refresh` changes). */
  setFilters(change: Partial<LibraryFilters>): void;
  /** Drops the search text and tags; the order stays. */
  clearFilters(): void;
  /** Reloads from the server, keeping the current list on screen meanwhile. */
  refresh(): void;
  /** Drops a demo that was just deleted, without waiting for a reload. */
  remove(demoId: string): void;
}

// The order is a preference, so it outlives the session. Search text and
// tags are about what you are looking for right now, so they do not.
const SORT_KEY = "cave.library.sort";

function storedSort(): LibrarySort {
  try {
    return localStorage.getItem(SORT_KEY) === "created_at" ? "created_at" : "audio_updated_at";
  } catch {
    return "audio_updated_at"; // storage blocked (private mode)
  }
}

function storeSort(sort: LibrarySort): void {
  try {
    localStorage.setItem(SORT_KEY, sort);
  } catch {
    // Not remembered; the choice still applies until the page is closed.
  }
}

export function useLibrary(): LibraryState {
  const [demos, setDemos] = useState<DemoSummary[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [filters, setFilterState] = useState<LibraryFilters>(() => ({ q: "", sort: storedSort(), tags: [] }));
  const [allTags, setAllTags] = useState<TagCount[]>([]);
  const inFlight = useRef<AbortController | null>(null);

  const setFilters = useCallback((change: Partial<LibraryFilters>) => {
    if (change.sort) storeSort(change.sort);
    setFilterState((current) => ({ ...current, ...change }));
  }, []);

  const clearFilters = useCallback(() => {
    setFilterState((current) => (current.q === "" && current.tags.length === 0 ? current : { ...current, q: "", tags: [] }));
  }, []);

  // Depends on the filters, so it changes identity when they do. The library
  // page refreshes whenever it changes.
  const refresh = useCallback(() => {
    inFlight.current?.abort(); // the newest request wins
    const controller = new AbortController();
    inFlight.current = controller;
    setLoading(true);

    api
      .listDemos({ q: filters.q.trim() || undefined, sort: filters.sort, tags: filters.tags }, controller.signal)
      .then((list) => {
        setDemos(list);
        setError(null);
      })
      .catch((err: unknown) => {
        if (!isAbort(err)) setError(errorMessage(err));
      })
      .finally(() => {
        if (inFlight.current === controller) {
          inFlight.current = null;
          setLoading(false);
        }
      });

    // The chips follow edits made on demo pages. A failure only leaves the
    // chips as they were; the list above reports real connection problems.
    api
      .listTags(controller.signal)
      .then((tags) => {
        setAllTags(tags);
        // A selected tag that no longer exists would filter everything out
        // with no chip left to turn it off.
        const names = new Set(tags.map((tag) => tag.name));
        setFilterState((current) => {
          const kept = current.tags.filter((tag) => names.has(tag));
          return kept.length === current.tags.length ? current : { ...current, tags: kept };
        });
      })
      .catch(() => {});
  }, [filters]);

  const remove = useCallback((demoId: string) => {
    setDemos((list) => list?.filter((demo) => demo.id !== demoId) ?? list);
  }, []);

  const isFiltered = filters.q.trim() !== "" || filters.tags.length > 0;

  return useMemo(
    () => ({ demos, loading, error, filters, isFiltered, allTags, setFilters, clearFilters, refresh, remove }),
    [demos, loading, error, filters, isFiltered, allTags, setFilters, clearFilters, refresh, remove],
  );
}
