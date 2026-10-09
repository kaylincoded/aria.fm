// Liked Songs paging for the Library page (aria.fm-br8o).

// Only what paging reads. Any provider's saved-track and page types satisfy
// these structurally, so the store names none of them.
export interface PagedItem {
  track: { id: string };
}

export interface Page<T> {
  items: T[];
  total: number;
}

export type FetchSavedTracks<T> = (limit: number, offset: number) => Promise<Page<T>>;

export type PagerStatus = "idle" | "loading" | "loaded" | "failed";

export interface SavedTracksState<T> {
  items: T[];
  // Virtuoso's logical index of items[0]. Lowered by the prepend count on
  // each refreshTop so Virtuoso's per-index size/key cache stays aligned
  // (aria.fm-tvt).
  firstItemIndex: number;
  total: number;
  status: PagerStatus;
}

// Start high so there is always headroom to lower firstItemIndex.
const VIRTUOSO_START_INDEX = 100_000;

export interface SavedTracksPager<T> {
  loadMore(): Promise<void>;
  // Merge tracks saved since the last fetch in at the top. Background work:
  // a failure is logged and leaves the list as it was.
  refreshTop(): Promise<void>;
  // Drop rows whose track is no longer saved (e.g. right-click → Remove
  // from Liked Songs), keeping the total in step.
  removeUnsaved(isSaved: (trackId: string) => boolean): void;
  getState(): SavedTracksState<T>;
  subscribe(listener: () => void): () => void;
}

export function createSavedTracksPager<T extends PagedItem>(
  fetchPage: FetchSavedTracks<T>,
  opts: {
    pageSize: number;
    // A failed fetch. `initial` is true when nothing has loaded yet: the
    // page shows an inline retry for that, and a toast for a paging failure.
    onError?: (e: unknown, ctx: { initial: boolean }) => void;
    // Every page fetched, for loadMore and refreshTop alike.
    onPage?: (items: T[]) => void;
  },
): SavedTracksPager<T> {
  let state: SavedTracksState<T> = {
    items: [],
    firstItemIndex: VIRTUOSO_START_INDEX,
    total: 0,
    status: "idle",
  };
  let offset = 0;
  let inFlight = false;
  const listeners = new Set<() => void>();

  function set(next: SavedTracksState<T>): void {
    state = next;
    for (const l of listeners) l();
  }

  // Liked Songs is newest-first, so a save shifts everything down one and
  // the next offset-paged fetch re-returns a boundary track already on
  // screen. Letting it into items[] collides on the uri key and Virtuoso
  // renders the row repeating (aria.fm-tvt).
  function notHeld(incoming: T[]): T[] {
    const held = new Set(state.items.map((it) => it.track.id));
    return incoming.filter((it) => !held.has(it.track.id));
  }

  async function loadMore(): Promise<void> {
    if (inFlight) return;
    if (state.status === "loaded" && offset >= state.total) return;
    inFlight = true;
    set({ ...state, status: "loading" });
    try {
      const page = await fetchPage(opts.pageSize, offset);
      // The cursor advances by the raw page size even when some of it was
      // already held, so it keeps moving forward (aria.fm-tvt).
      offset += page.items.length;
      opts.onPage?.(page.items);
      set({
        ...state,
        items: [...state.items, ...notHeld(page.items)],
        total: page.total,
        status: "loaded",
      });
    } catch (e) {
      set({ ...state, status: "failed" });
      opts.onError?.(e, { initial: offset === 0 });
    } finally {
      inFlight = false;
    }
  }

  async function refreshTop(): Promise<void> {
    try {
      const page = await fetchPage(opts.pageSize, 0);
      opts.onPage?.(page.items);
      const fresh = notHeld(page.items);
      set({
        ...state,
        items: fresh.length > 0 ? [...fresh, ...state.items] : state.items,
        firstItemIndex: state.firstItemIndex - fresh.length,
        total: page.total,
      });
    } catch (e) {
      console.warn("savedTracksPager refreshTop:", e instanceof Error ? e.message : e);
    }
  }

  function removeUnsaved(isSaved: (trackId: string) => boolean): void {
    const kept = state.items.filter((it) => isSaved(it.track.id));
    const removed = state.items.length - kept.length;
    if (removed === 0) return;
    // The removed rows were all before the cursor, and the server dropped
    // them too, so the rest of the list slid up by `removed`. Pull the
    // cursor back with it or the next page skips that many tracks.
    offset = Math.max(0, offset - removed);
    set({ ...state, items: kept, total: Math.max(0, state.total - removed) });
  }

  function subscribe(listener: () => void): () => void {
    listeners.add(listener);
    return () => listeners.delete(listener);
  }

  return { loadMore, refreshTop, removeUnsaved, getState: () => state, subscribe };
}
