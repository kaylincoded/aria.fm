import { plural } from "../lib/plural";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Heart, Loader2, Search as SearchIcon, SearchX, Shuffle, X } from "lucide-react";
import * as backend from "../lib/backend";
import { formatError } from "../lib/format";
import {
  albumMatches,
  artistMatches,
  normQuery,
  playlistMatches,
  trackMatches,
} from "../lib/libraryFilter";
import {
  isSaved as libIsSaved,
  preloadAsSaved,
  subscribe as subscribeLibrary,
} from "../lib/librarySet";
import {
  ensureAllSavedTracks,
  ensureFollowedArtists,
  ensureSavedAlbums,
  ensureUserPlaylists,
  type ListSnapshot,
  peekAllSavedTracks,
  peekFollowedArtists,
  peekSavedAlbums,
  peekUserPlaylistsSnapshot,
  subscribe as subscribeUser,
} from "../lib/userContext";
import { EmptyState } from "../components/EmptyState";
import { KeyCaps } from "../components/KeyCaps";
import {
  LibraryAlbums,
  LibraryArtists,
  LibraryPlaylists,
} from "../components/LibraryGrids";
import { SkeletonRows } from "../components/Skeleton";
import { Virtuoso } from "react-virtuoso";
import { TrackRow } from "../components/TrackRow";
import { useToast } from "../components/Toast";
import type { SavedTrack } from "../types/spotify";

type LibraryTab = "songs" | "albums" | "artists" | "playlists";

const LIBRARY_TABS: { tab: LibraryTab; label: string }[] = [
  { tab: "songs", label: "Songs" },
  { tab: "albums", label: "Albums" },
  { tab: "artists", label: "Artists" },
  { tab: "playlists", label: "Playlists" },
];

interface Props {
  scrollRoot: React.RefObject<HTMLElement | null>;
  // True when nav.current.kind === "library". LibraryPage stays
  // mounted across navigation (display:none) to preserve scroll
  // position + pagination, so we use this transition to know when
  // to refetch the top of the list and pick up tracks the user has
  // saved since they last visited.
  visible: boolean;
  // Current session lifecycle state. The initial library fetch can race
  // session bring-up at cold start (the web API token isn't ready yet) and
  // fail; when the session reaches "connected" we retry a failed initial
  // load so the list recovers without a restart.
  sessionState: string;
  currentTrackUri?: string;
  isCurrentTrackPlaying?: boolean;
  pendingPlayUri?: string | null;
  onPlay: (uri: string) => void;
  onTogglePlayback?: () => void;
  onAddToQueue: (uri: string) => void;
  // Shuffle-play the whole Liked Songs collection. Returns a promise so
  // the button can show a brief spinner while the play call lands.
  onShuffle: () => Promise<void>;
  // Play an explicit URI list (used by "Shuffle matches" — the filtered
  // set has no context URI, so the list itself becomes the context).
  onPlayUris: (uris: string[]) => Promise<void> | void;
  // Jump to the Search page with the query carried over — the filter's
  // zero-match escape hatch ("Search the catalog instead").
  onSearchCatalog: (query: string) => void;
}

const PAGE_SIZE = 50;

// react-virtuoso keeps its size/key cache keyed by each item's *logical*
// index (firstItemIndex + array position). Prepending freshly-saved tracks in
// refreshTop shifts every existing item's array position, so firstItemIndex
// must drop by the number prepended to hold those logical indices steady —
// otherwise the cache desyncs and rows duplicate (aria.fm-tvt). Start high so
// there's always headroom to decrement.
const VIRTUOSO_START_INDEX = 100_000;

export function LibraryPage({
  scrollRoot,
  visible,
  sessionState,
  currentTrackUri,
  isCurrentTrackPlaying,
  pendingPlayUri,
  onPlay,
  onTogglePlayback,
  onAddToQueue,
  onShuffle,
  onPlayUris,
  onSearchCatalog,
}: Props) {
  const [items, setItems] = useState<SavedTrack[]>([]);
  // Logical index of items[0] for Virtuoso; decremented on each prepend so the
  // list survives refreshTop merging freshly-saved tracks in (aria.fm-tvt).
  const [firstItemIndex, setFirstItemIndex] = useState(VIRTUOSO_START_INDEX);
  const [total, setTotal] = useState(0);
  const [shuffling, setShuffling] = useState(false);
  const [tab, setTab] = useState<LibraryTab>("songs");
  // Bump on userContext changes so the per-tab count caption (and the
  // filter's match pools) track the caches' loading.
  const [libTick, setLibTick] = useState(0);
  useEffect(() => subscribeUser(() => setLibTick((n) => n + 1)), []);

  // ---- Library filter (aria.fm-m9v.7.7) ----
  // filterText is the raw input value; filterQ is the debounced (120ms),
  // normalized query the match pools run on. Empty filterQ = not filtering.
  const [filterText, setFilterText] = useState("");
  const [filterQ, setFilterQ] = useState("");
  // Focus drives the "/" hint chip: it fades out the moment the field is
  // focused (a hint for a thing you're already doing is noise) and fades
  // back on blur.
  const [filterFocused, setFilterFocused] = useState(false);
  const filterRef = useRef<HTMLInputElement>(null);
  useEffect(() => {
    const q = normQuery(filterText.trim());
    if (!q) {
      setFilterQ("");
      return;
    }
    // The filter matches against the WHOLE collection, not just the pages
    // the list has streamed — kick the one-shot full fetch on first use.
    ensureAllSavedTracks();
    const t = window.setTimeout(() => setFilterQ(q), 120);
    return () => window.clearTimeout(t);
  }, [filterText]);
  const [loading, setLoading] = useState(false);
  const [loaded, setLoaded] = useState(false);
  // True when the most recent fetch errored. Distinguishes a genuinely
  // empty library (show the empty state) from a load that failed (show a
  // retry affordance + auto-recover) — without it, a cold-start fetch
  // failure left "No saved tracks yet" stuck until the app was restarted.
  const [failed, setFailed] = useState(false);
  const failedRef = useRef(false);
  const toast = useToast();

  // Refs let loadMore stay stable across renders (no items.length in deps,
  // which would re-create the function and re-fire the observer on every
  // page append).
  const offsetRef = useRef(0);
  const totalRef = useRef(0);
  const inFlightRef = useRef(false);
  // Virtuoso virtualizes against the shared <main> scroller. The parent ref is
  // only attached after commit, so capture it into state via an effect to
  // trigger the Virtuoso mount once the element actually exists.
  const [scrollEl, setScrollEl] = useState<HTMLElement | null>(null);
  useEffect(() => {
    setScrollEl(scrollRoot.current);
  }, [scrollRoot]);
  // itemsRef shadows items[] so the librarySet subscriber below can
  // diff the current list without re-binding when items changes.
  const itemsRef = useRef<SavedTrack[]>([]);
  useEffect(() => {
    itemsRef.current = items;
  }, [items]);

  const loadMore = useCallback(async () => {
    if (inFlightRef.current) return;
    if (totalRef.current > 0 && offsetRef.current >= totalRef.current) return;
    inFlightRef.current = true;
    setLoading(true);
    try {
      const page = await backend.GetSavedTracks(PAGE_SIZE, offsetRef.current);
      offsetRef.current += page.items.length;
      totalRef.current = page.total;
      // De-dupe by id before appending. Liked Songs is ordered newest-first,
      // so saving a track shifts everything down a server-offset and the next
      // offset-paged fetch re-returns a boundary track we already hold; without
      // this filter that duplicate reaches items[], collides on the uri key,
      // and react-virtuoso renders it repeating (aria.fm-tvt). Mirrors the
      // dedupe refreshTop already does on prepend. Offset still advances by the
      // raw page size so the fetch cursor keeps moving forward.
      setItems((prev) => {
        const existing = new Set(prev.map((it) => it.track.id));
        const fresh = page.items.filter((it) => !existing.has(it.track.id));
        return fresh.length > 0 ? [...prev, ...fresh] : prev;
      });
      // Every track returned from /v1/me/tracks is by definition Liked,
      // so seed the librarySet cache up-front. Without this, the right-
      // click menu on a Liked Songs row would label the toggle "Save to
      // Liked Songs" until the per-id contains roundtrip resolves.
      preloadAsSaved(
        "track",
        page.items.map((it) => it.track.id),
      );
      setTotal(page.total);
      failedRef.current = false;
      setFailed(false);
    } catch (e) {
      failedRef.current = true;
      setFailed(true);
      // A paging failure (the list is already on screen) gets a toast; an
      // initial-load failure surfaces as the inline retry block instead, so
      // it isn't double-reported and the user has an obvious way to recover.
      if (offsetRef.current > 0) toast.push(formatError(e));
    } finally {
      inFlightRef.current = false;
      setLoading(false);
      setLoaded(true);
    }
  }, [toast]);

  // Warm the other tabs' caches only after the first Songs page settles.
  // Firing them in the same commit as the visible fetch put ~9-10 requests
  // (albums + playlists each fan out at concurrency 4) into the same rate
  // window — and, on cold boots, the same token-refresh chain — as the one
  // request the user is watching. The ensure* caches dedupe, and each grid
  // re-ensures on tab mount, so tabs stay lazy-safe if clicked first.
  useEffect(() => {
    loadMore().finally(() => {
      ensureSavedAlbums();
      ensureFollowedArtists();
      ensureUserPlaylists();
    });
  }, [loadMore]);

  // refreshTop pulls the first page of /v1/me/tracks and merges any
  // ids we don't already have into the top of items[]. Used when the
  // page becomes visible again — Spotify orders Liked Songs by
  // date-saved-desc so anything the user saved while elsewhere in
  // the app lives at offset 0..49. Errors are logged, not toasted —
  // this runs in the background and shouldn't interrupt the user.
  const refreshTop = useCallback(async () => {
    try {
      const page = await backend.GetSavedTracks(PAGE_SIZE, 0);
      preloadAsSaved(
        "track",
        page.items.map((it) => it.track.id),
      );
      const prev = itemsRef.current;
      const existing = new Set(prev.map((it) => it.track.id));
      const fresh = page.items.filter((it) => !existing.has(it.track.id));
      if (fresh.length > 0) {
        // Decrement firstItemIndex by the prepend count in the same commit as
        // the setItems, so Virtuoso's per-index size/key cache stays aligned.
        // Without this the freshly-saved tracks desync the cache and the list
        // duplicates rows (aria.fm-tvt).
        setFirstItemIndex((i) => i - fresh.length);
        setItems([...fresh, ...prev]);
      }
      totalRef.current = page.total;
      setTotal(page.total);
    } catch (e) {
      console.warn(
        "LibraryPage refreshTop:",
        e instanceof Error ? e.message : e,
      );
    }
  }, []);

  // When the Library tab becomes visible after being hidden (page
  // stays mounted via display:none for scroll-position preservation),
  // refetch the top page so freshly-saved tracks show up. Initial
  // mount is covered by loadMore(); guard skips the duplicate fetch.
  useEffect(() => {
    if (!visible) return;
    if (offsetRef.current === 0) {
      // Nothing loaded yet. If the initial load failed, retry it now that
      // the user is back on the page; otherwise the mount effect owns it.
      if (failedRef.current) loadMore();
      return;
    }
    refreshTop();
  }, [visible, refreshTop, loadMore]);

  // Auto-recover a failed initial load when the session comes up. The cold-
  // start fetch can fire before the web API token is ready; once the session
  // reaches "connected" the token is available, so retry on that transition.
  const prevSessionRef = useRef(sessionState);
  useEffect(() => {
    const prev = prevSessionRef.current;
    prevSessionRef.current = sessionState;
    if (
      sessionState === "connected" &&
      prev !== "connected" &&
      failedRef.current &&
      offsetRef.current === 0
    ) {
      loadMore();
    }
  }, [sessionState, loadMore]);

  // Drop rows from the visible list the moment librarySet emits that
  // they've been unsaved (right-click → Remove from Liked Songs).
  // Without this, the row stays in items[] until the user navigates
  // away and back to force a re-fetch. Total counter is decremented
  // by the same delta so the header stays in sync.
  useEffect(() => {
    return subscribeLibrary(() => {
      const prev = itemsRef.current;
      const filtered = prev.filter(
        (it) => libIsSaved("track", it.track.id) !== false,
      );
      if (filtered.length === prev.length) return;
      const removed = prev.length - filtered.length;
      setItems(filtered);
      totalRef.current = Math.max(0, totalRef.current - removed);
      setTotal(totalRef.current);
    });
  }, []);

  // Infinite scroll is now driven by Virtuoso's endReached (see render);
  // the old sentinel IntersectionObserver is gone with virtualization.

  // "/" focuses the filter while Library is the visible view (kbd chip in
  // the idle input is the discovery hint). Skips editable targets so the
  // filter never steals a keystroke from another input (or the command
  // palette, whose own input is editable).
  useEffect(() => {
    if (!visible) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "/" || e.metaKey || e.ctrlKey || e.altKey) return;
      const t = e.target as HTMLElement | null;
      if (
        t &&
        (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.isContentEditable)
      )
        return;
      e.preventDefault();
      filterRef.current?.focus();
      filterRef.current?.select();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [visible]);

  const clearFilter = useCallback(() => {
    setFilterText("");
    setFilterQ("");
  }, []);

  // Esc in the input is two-stage: first press clears the query (results
  // snap back), second returns focus to the page.
  const onFilterKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key !== "Escape") return;
    e.preventDefault();
    e.stopPropagation();
    if (filterText) clearFilter();
    else filterRef.current?.blur();
  };

  const filtering = filterQ.length > 0;

  // Songs match pool: the whole-library cache once it lands, unioned with
  // the paged list (which holds anything saved since — refreshTop prepends
  // there first). Rows the user just unsaved are dropped via the same
  // librarySet check the visible list uses. No loading state: matches from
  // the streamed pages show immediately and the pool silently widens when
  // the full fetch lands (libTick re-renders us).
  const songMatches = useMemo(() => {
    if (!filtering) return [];
    const all = peekAllSavedTracks();
    const seen = new Set<string>();
    const pool: SavedTrack[] = [];
    for (const it of [...items, ...all.items]) {
      if (seen.has(it.track.id)) continue;
      seen.add(it.track.id);
      if (libIsSaved("track", it.track.id) === false) continue;
      pool.push(it);
    }
    return pool.filter((it) => trackMatches(it, filterQ));
    // libTick: peekAllSavedTracks isn't reactive; the subscribe above bumps it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [filtering, filterQ, items, libTick]);

  // Match counts for the other tabs — drives the zero-match tab dimming
  // (the non-numeric cross-section cue; the only *count* shown lives in
  // the header subtitle, scoped to the active tab).
  const gridCounts = useMemo(() => {
    if (!filtering) return { albums: 0, artists: 0, playlists: 0 };
    return {
      albums: peekSavedAlbums().items.filter((a) => albumMatches(a, filterQ))
        .length,
      artists: peekFollowedArtists().items.filter((a) =>
        artistMatches(a, filterQ),
      ).length,
      playlists: peekUserPlaylistsSnapshot().items.filter((p) =>
        playlistMatches(p, filterQ),
      ).length,
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [filtering, filterQ, libTick]);

  const matchCount = (t: LibraryTab): number =>
    t === "songs" ? songMatches.length : gridCounts[t];

  const showInitialSkeleton = !filtering && items.length === 0 && loading;
  const showFailed = !filtering && items.length === 0 && loaded && !loading && failed;
  const showEmpty = !filtering && items.length === 0 && loaded && !loading && !failed;

  const handleShuffle = async () => {
    if (shuffling) return;
    setShuffling(true);
    try {
      if (filtering) {
        // Shuffle matches: Fisher–Yates over the filtered set, then play the
        // list as its own context. Capped at 100 URIs — /v1/me/player/play
        // takes the list in the request body, documents no max, and large
        // lists fail unpredictably. 100 is a defensive floor until the real
        // limit is measured (aria.fm-vg8).
        const uris = songMatches.map((it) => it.track.uri);
        for (let i = uris.length - 1; i > 0; i--) {
          const j = Math.floor(Math.random() * (i + 1));
          [uris[i], uris[j]] = [uris[j], uris[i]];
        }
        await onPlayUris(uris.slice(0, 100));
      } else {
        await onShuffle();
      }
    } finally {
      setShuffling(false);
    }
  };

  return (
    <div className="pb-6">
      {/* The hero: title and Shuffle sitting on the backdrop at full
          strength (aria.fm-vq11). NOT sticky and NOT frosted — nothing
          overlays the photo here, which is both why the image finally reads
          and why there is no frosted edge stopping short of the scrollbar
          gutter. PrimaryBackdrop measures this block for its crisp band.

          Only the tab strip below stays pinned. It has to be a surface
          because rows scroll under it; the title does not, so it no longer
          pretends to be one. */}
      <div data-primary-hero className="px-4 sm:px-6 pt-10 pb-5">
        <header className="flex items-end justify-between gap-4">
          <div>
            {/* hero-text-shadow, the same treatment AlbumPage and ArtistPage
                use over their heroes: wide soft radii, no tight edge. A
                scrim heavy enough to carry this text unaided would bury the
                photo, which is the trade the first two attempts kept
                losing. */}
            <h1 className="hero-text-shadow text-2xl font-light">Library</h1>
            <p className="hero-text-shadow text-xs text-foreground/70 mt-1 tabular-nums">
              {filtering
                ? filterCaption(
                    tab,
                    matchCount(tab),
                    total,
                    peekSavedAlbums(),
                    peekFollowedArtists(),
                    peekUserPlaylistsSnapshot(),
                  )
                : tabCaption(
                    tab,
                    total,
                    peekSavedAlbums(),
                    peekFollowedArtists(),
                    peekUserPlaylistsSnapshot(),
                  )}
            </p>
          </div>
          {tab === "songs" &&
            (filtering ? songMatches.length > 0 : items.length > 0) && (
              <button
                onClick={handleShuffle}
                disabled={shuffling}
                className="flex flex-shrink-0 items-center gap-2 px-4 py-2 text-sm bg-primary hover:bg-primary/90 text-primary-foreground rounded-full transition disabled:opacity-60"
              >
                {shuffling ? (
                  <Loader2 size={14} className="animate-spin" />
                ) : (
                  <Shuffle size={14} />
                )}
                {filtering ? "Shuffle matches" : "Shuffle"}
              </button>
            )}
        </header>
      </div>

      {/* The one pinned surface. Frosted rather than opaque so the backdrop
          carries through it, and the rows scrolling under still separate. */}
      <div
        data-primary-header
        // The frost CANNOT reach the scrollbar gutter from in here, and a
        // negative margin only looks like it does: <main> is the scroll
        // container, so it clips its own overflow, and the gutter is outside
        // its content box. The bleed that was here extended the bar's
        // rectangle — getBoundingClientRect duly reported the full width —
        // while the paint stopped dead at the same place as before.
        // PrimaryHeaderGutter continues the frost from outside main instead.
        className="sticky top-0 z-10 bg-background/70 backdrop-blur-md px-4 sm:px-6 py-3"
      >
        {/* Below sm the tabs and the filter stop sharing a row: four
            uppercase tabs plus a 208px input don't fit, and ml-auto pushed
            the tabs off the edge rather than wrapping (aria.fm-b0a4). The
            tab row scrolls horizontally on its own; the filter goes full
            width underneath. */}
        <nav className="flex flex-col gap-2 sm:flex-row sm:items-center sm:gap-1">
          {/* Four short labels fit on one line at every width the app
              supports — they only stopped fitting because each carried
              desktop-sized padding and letter-spacing into a phone-width
              window (aria.fm-b0a4). Tightening those is enough; wrapping or
              scrolling would both be answers to a problem that shouldn't
              exist. */}
          <div className="flex items-center gap-1">
          {LIBRARY_TABS.map(({ tab: t, label }) => (
            <button
              key={t}
              onClick={() => setTab(t)}
              className={`flex-shrink-0 px-2 sm:px-3 py-1 text-xs uppercase tracking-wide sm:tracking-widest rounded transition ${
                tab === t
                  ? "bg-secondary text-foreground"
                  : "text-muted-foreground/80 hover:text-foreground/90"
              } ${filtering && matchCount(t) === 0 ? "opacity-40" : ""}`}
            >
              {label}
            </button>
          ))}
          </div>

          {/* The filter: a quiet pill sharing the row with the tabs it
              scopes. Search (sidebar) asks the catalog; this asks your
              shelves. */}
          <div className="relative sm:ml-auto">
            <SearchIcon
              size={13}
              className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted-foreground/80"
            />
            <input
              ref={filterRef}
              type="text"
              value={filterText}
              onChange={(e) => setFilterText(e.target.value)}
              onKeyDown={onFilterKeyDown}
              onFocus={() => setFilterFocused(true)}
              onBlur={() => setFilterFocused(false)}
              placeholder="Filter library"
              aria-label="Filter library"
              autoComplete="off"
              spellCheck={false}
              className="w-full sm:w-52 rounded-full bg-card border border-border pl-8 pr-8 py-1.5 text-[13px] placeholder:text-muted-foreground/60 focus:border-muted-foreground/40"
            />
            {filterText ? (
              <button
                onClick={() => {
                  clearFilter();
                  filterRef.current?.focus();
                }}
                aria-label="Clear filter"
                className="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
              >
                <X size={13} />
              </button>
            ) : (
              // Shared KeyCaps: same cap styling as every other hint, and it
              // follows the hotkey-hints preference for free. Fades out on
              // focus regardless — a hint for the thing you're doing is noise.
              <span
                className={`pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 transition-opacity duration-150 ${
                  filterFocused ? "opacity-0" : "opacity-100"
                }`}
              >
                <KeyCaps keys={["/"]} chordless />
              </span>
            )}
          </div>
        </nav>
      </div>

      <div className="px-4 sm:px-6 pt-1">
      {tab === "songs" && filtering && (
        <>
          {songMatches.length === 0 ? (
            <NoMatches
              query={filterText.trim()}
              onSearchCatalog={onSearchCatalog}
            />
          ) : (
            scrollEl && (
              <Virtuoso
                key="filtered"
                customScrollParent={scrollEl}
                data={songMatches}
                computeItemKey={(_, it) => it.track.uri}
                increaseViewportBy={{ top: 600, bottom: 600 }}
                itemContent={(_, it) => (
                  <div className="pb-0.5">
                    <TrackRow
                      track={it.track}
                      isCurrent={currentTrackUri === it.track.uri}
                      isPlaying={
                        currentTrackUri === it.track.uri &&
                        !!isCurrentTrackPlaying
                      }
                      isPending={pendingPlayUri === it.track.uri}
                      onPlay={onPlay}
                      onTogglePlayback={onTogglePlayback}
                      onAddToQueue={onAddToQueue}
                      highlight={filterQ}
                    />
                  </div>
                )}
              />
            )
          )}
        </>
      )}

      {tab === "songs" && !filtering && (
        <>
          {showInitialSkeleton && <SkeletonRows count={8} />}
          {showFailed && (
            <div className="flex flex-col items-center gap-3 py-16 text-center">
              <p className="text-sm text-muted-foreground">
                Couldn't load your library.
              </p>
              <p className="text-xs text-muted-foreground/70">
                {sessionState === "connected"
                  ? "Something went wrong fetching your saved tracks."
                  : "Waiting for the connection — this will retry on its own."}
              </p>
              <button
                onClick={() => loadMore()}
                className="px-4 py-2 text-sm bg-secondary hover:bg-secondary/80 text-foreground rounded-full transition"
              >
                Try again
              </button>
            </div>
          )}
          {showEmpty && (
            <EmptyState
              icon={<Heart size={40} strokeWidth={1.25} />}
              title="No saved tracks yet"
              hint="Tap the heart on any track and it'll show up here."
            />
          )}
          {items.length > 0 && scrollEl && (
            <Virtuoso
              key="paged"
              customScrollParent={scrollEl}
              firstItemIndex={firstItemIndex}
              data={items}
              computeItemKey={(_, it) => it.track.uri}
              increaseViewportBy={{ top: 600, bottom: 600 }}
              endReached={() => loadMore()}
              itemContent={(_, it) => (
                <div className="pb-0.5">
                  <TrackRow
                    track={it.track}
                    isCurrent={currentTrackUri === it.track.uri}
                    isPlaying={
                      currentTrackUri === it.track.uri &&
                      !!isCurrentTrackPlaying
                    }
                    isPending={pendingPlayUri === it.track.uri}
                    onPlay={onPlay}
                    onTogglePlayback={onTogglePlayback}
                    onAddToQueue={onAddToQueue}
                  />
                </div>
              )}
            />
          )}
          {loading && items.length > 0 && (
            <p className="text-xs text-muted-foreground/80 text-center py-3">
              Loading…
            </p>
          )}
        </>
      )}

      {tab === "albums" && (
        <>
          <LibraryAlbums filter={filterQ || undefined} />
          {filtering && gridCounts.albums === 0 && (
            <NoMatches
              query={filterText.trim()}
              onSearchCatalog={onSearchCatalog}
            />
          )}
        </>
      )}
      {tab === "artists" && (
        <>
          <LibraryArtists filter={filterQ || undefined} />
          {filtering && gridCounts.artists === 0 && (
            <NoMatches
              query={filterText.trim()}
              onSearchCatalog={onSearchCatalog}
            />
          )}
        </>
      )}
      {tab === "playlists" && (
        <>
          <LibraryPlaylists filter={filterQ || undefined} />
          {filtering && gridCounts.playlists === 0 && (
            <NoMatches
              query={filterText.trim()}
              onSearchCatalog={onSearchCatalog}
            />
          )}
        </>
      )}
      </div>
    </div>
  );
}

// Zero matches is a fork, not a dead end: hand the query to the catalog
// Search page so the user never retypes what the library didn't have.
function NoMatches({
  query,
  onSearchCatalog,
}: {
  query: string;
  onSearchCatalog: (q: string) => void;
}) {
  return (
    <EmptyState
      icon={<SearchX size={40} strokeWidth={1.25} />}
      title={`Nothing in your library for “${query}”`}
      hint="It might still be out there — the catalog is a bigger room."
      action={
        <button
          onClick={() => onSearchCatalog(query)}
          className="px-4 py-2 text-sm bg-card border border-border hover:border-muted-foreground/40 text-foreground rounded-full transition"
        >
          Search the catalog instead
        </button>
      }
    />
  );
}

// Subtitle while the filter is live: the result quantity, shown exactly
// ONCE, scoped to the active tab. No per-tab counts anywhere else — the
// tabs carry the non-numeric dim instead (design D3, revised 2026-07-11).
function filterCaption(
  tab: LibraryTab,
  matches: number,
  trackTotal: number,
  albums: ListSnapshot<unknown>,
  artists: ListSnapshot<unknown>,
  playlists: ListSnapshot<unknown>,
): string {
  const of = (total: number, noun: string) =>
    total > 0
      ? `${matches.toLocaleString()} of ${total.toLocaleString()} ${noun}`
      : `${matches.toLocaleString()} matches`;
  switch (tab) {
    case "songs":
      return of(trackTotal, "tracks");
    case "albums":
      return of(albums.total, "albums");
    case "artists":
      return of(artists.total, "artists");
    case "playlists":
      return of(playlists.total, "playlists");
  }
}

// Per-tab subtitle. Always returns a non-empty string so the header
// keeps a constant height across tabs. Counts use the API's `total`
// (known from the first page), shown only once that page has arrived —
// so the number is correct + stable from the start instead of climbing
// as the remaining pages stream in. Until the first page lands, a plain
// label holds the line.
function tabCaption(
  tab: LibraryTab,
  trackTotal: number,
  albums: ListSnapshot<unknown>,
  artists: ListSnapshot<unknown>,
  playlists: ListSnapshot<unknown>,
): string {
  // A list's total is trustworthy once its first page is in: either it
  // finished loading, or it already has items.
  const ready = (s: ListSnapshot<unknown>) => s.loaded || s.items.length > 0;
  switch (tab) {
    case "songs":
      return trackTotal > 0
        ? `Liked Songs · ${plural(trackTotal, "track")}`
        : "Liked Songs";
    case "albums":
      return ready(albums)
        ? plural(albums.total, "album")
        : "Saved albums";
    case "artists":
      return ready(artists)
        ? plural(artists.total, "artist")
        : "Following";
    case "playlists":
      return ready(playlists)
        ? plural(playlists.total, "playlist")
        : "Playlists";
  }
}
