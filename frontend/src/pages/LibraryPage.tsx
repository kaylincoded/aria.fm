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
  // Narrow widths only: the filter is an icon until asked for (aria.fm-reop).
  // At sm and up the input is always inline and this does nothing.
  const [filterOpen, setFilterOpen] = useState(false);
  // The field is not in the DOM until filterOpen flips, so focusing it in
  // the same tick as the open (from "/" or the icon) focuses nothing.
  useEffect(() => {
    if (filterOpen) filterRef.current?.focus();
  }, [filterOpen]);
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
      // On a phone the field is not mounted until asked for, so opening it
      // is part of focusing it. The effect below does the focus once it is
      // actually in the DOM.
      setFilterOpen(true);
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

  /**
   * Change tab, and go back to the top.
   *
   * All four tabs share <main> as their scroller, so switching only swapped
   * the content under a scrollTop nobody reset: scrolling deep into
   * Playlists and tapping Albums dropped you at the same pixel offset in a
   * list you had never scrolled. The offset was meaningless in the list it
   * landed in and, past its end, showed nothing at all.
   *
   * Done on the click rather than in an effect on `tab`, so it fires for a
   * deliberate tab change and stays out of the way of the nav's scroll
   * restore, which puts you back where you were when you return to Library.
   */
  const selectTab = (next: LibraryTab) => {
    setTab(next);
    if (next !== tab) scrollEl?.scrollTo({ top: 0 });
  };

  // Songs only, and only when there is something to play.
  const canShuffle =
    tab === "songs" && (filtering ? songMatches.length > 0 : items.length > 0);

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
    // @container, not sm: (aria.fm-reop). Tailwind's sm: asks the VIEWPORT,
    // but the bar's actual room is the window minus the sidebar minus the
    // scrollbar gutter <main> reserves. At 826px wide the viewport said
    // "plenty of space, show the 208px filter field" while the bar had ~710,
    // and the last icon was pushed under the scrollbar. This element's width
    // is the room there really is.
    <div className="@container pb-6">
      {/* The hero: title and Shuffle sitting on the backdrop at full
          strength (aria.fm-vq11). NOT sticky and NOT frosted — nothing
          overlays the photo here, which is both why the image finally reads
          and why there is no frosted edge stopping short of the scrollbar
          gutter. PrimaryBackdrop measures this block for its crisp band.

          Only the tab strip below stays pinned. It has to be a surface
          because rows scroll under it; the title does not, so it no longer
          pretends to be one. */}
      {/* The page's name, in the app's own voice.
 
          Cutting it entirely was a step too far: every other page — Album,
          Artist, Playlist, Station — names itself in font-light at 2xl and
          up, and Library became the only one that did not, which is most of
          why the app stopped looking like one app. The caption and the
          Shuffle pill stay gone; the count lives in the filter placeholder,
          which is a better home for it than a subtitle.

          40px, against the 147 the old hero took. It scrolls away and the
          bar below stays, which PrimaryHeaderGutter already handles: the
          strip spans the top of the stage to the bar's bottom edge in both
          states. */}
      {/* The title bar above is opaque --color-background and the header is
          that colour at 70%, so a flat fill met it as a hard line — two
          distinct strips rather than one falling away into the other.
 
          The fade is SHORT, and that is the whole point. Ramping across the
          full block was the first attempt and it ran the wrong way in
          effect: easing from opaque over 40px did not soften the dark strip,
          it extended it, and the header read as black with the title sitting
          in it. 18px is enough to kill the seam while the header stays the
          frosted surface it is meant to be. */}
      <div
        className="backdrop-blur-md px-4 sm:px-6 pt-4 pb-1"
        style={{
          backgroundImage:
            "linear-gradient(to bottom," +
            " var(--color-background) 0px," +
            " color-mix(in srgb, var(--color-background) 70%, transparent) 18px)",
        }}
      >
        <h1 className="text-xl font-light leading-none">Library</h1>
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
        className="sticky top-0 z-10 bg-background/70 backdrop-blur-md px-4 sm:px-6 py-1.5"
      >
        {/* One row at every width (aria.fm-reop). It used to be two below
            sm — tabs on top, a full-width filter underneath — which with the
            hero above it put ~257px of chrome before the first track. On a
            phone that is a third of the screen spent before any music.

            So the filter earns its space instead of being given it: an icon
            until asked for on narrow widths, an inline field where there is
            room. And the shuffle twin exists because the big pill lives in
            the hero, which scrolls away — the primary action should not go
            with it. */}
        <nav className="flex items-center gap-1">
          {/* Four short labels fit on one line at every width the app
              supports — they only stopped fitting because each carried
              desktop-sized padding and letter-spacing into a phone-width
              window (aria.fm-b0a4). Tightening those is enough; wrapping or
              scrolling would both be answers to a problem that shouldn't
              exist.

              The tightening is on @md, NOT on the @2xl the filter uses. They
              answer different questions — "do four tabs fit" and "is there
              room for a 208px field" — and sharing one threshold made the
              labels jump in size at the moment the field appeared, which is
              a change with no cause the eye can attribute. Above ~448px of
              container the tabs are one fixed size at every width. */}
          <div
            className={`min-w-0 items-center gap-1 ${
              filterOpen ? "hidden @2xl:flex" : "flex"
            }`}
          >
            {LIBRARY_TABS.map(({ tab: t, label }) => (
              <button
                key={t}
                onClick={() => selectTab(t)}
                // Rose, and it does two jobs.
                //
                // Contrast first: bg-secondary was a surface-ramp step at
                // ~1.17:1 against --color-background, and the pill no longer
                // sits on the background — it sits on frosted glass tinted
                // by an uploaded photograph. Measured off one, it INVERTED
                // where the photo was bright. --color-primary is the one
                // token the theme system holds constant at #eb4763 across
                // every theme precisely because it never has to negotiate
                // with a ground, so it cannot invert against one.
                //
                // And identity: cutting the Shuffle pill left Library the
                // only page in aria.fm with no rose on it at all. Putting it
                // on the selection mark is a smaller, better place for it
                // than a button — one mark, where you are.
                className={`flex-shrink-0 px-2 @md:px-3 py-1 text-xs uppercase tracking-wide @md:tracking-widest rounded transition ${
                  tab === t
                    ? "bg-primary text-primary-foreground"
                    : "text-muted-foreground/80 hover:text-foreground/90 hover:bg-foreground/5"
                } ${filtering && matchCount(t) === 0 ? "opacity-40" : ""}`}
              >
                {label}
              </button>
            ))}
          </div>

          {/* The filter: a quiet pill sharing the row with the tabs it
              scopes. Search (sidebar) asks the catalog; this asks your
              shelves. */}
          <div
            className={`relative @2xl:ml-auto ${
              filterOpen ? "flex-1 @2xl:flex-none" : "hidden @2xl:block"
            }`}
          >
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
              placeholder={filterPlaceholder(
                tab,
                total,
                peekSavedAlbums(),
                peekFollowedArtists(),
                peekUserPlaylistsSnapshot(),
              )}
              aria-label="Filter library"
              autoComplete="off"
              spellCheck={false}
              className="w-full @2xl:w-52 rounded-full bg-card border border-border pl-8 pr-8 py-1.5 text-[13px] placeholder:text-muted-foreground/60 focus:border-muted-foreground/40"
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

          {/* Narrow widths: open the field, or put it away again. Clearing
              on close is deliberate — a filter still applied behind a
              collapsed icon is a list lying about what it contains. */}
          {!filterOpen && (
            <button
              onClick={() => setFilterOpen(true)}
              aria-label="Filter library"
              className="icon-press ml-auto shrink-0 @2xl:hidden p-1.5 rounded text-muted-foreground/80 hover:text-foreground transition"
            >
              <span className="press">
                <SearchIcon size={16} />
              </span>
            </button>
          )}
          {filterOpen && (
            <button
              onClick={() => {
                clearFilter();
                setFilterOpen(false);
              }}
              aria-label="Close filter"
              className="icon-press shrink-0 @2xl:hidden p-1.5 rounded text-muted-foreground/80 hover:text-foreground transition"
            >
              <span className="press">
                <X size={16} />
              </span>
            </button>
          )}

          {/* Shuffle. Hidden rather than unmounted on the tabs it does not
              apply to, because unmounting it moved the furniture: the bar
              lost its height and the filter field, right-aligned, slid over
              by the icon's width every time you changed tab. A control that
              is absent on three of four tabs should still not make the other
              three jump. */}
          {!filterOpen && (
            <button
              onClick={handleShuffle}
              disabled={shuffling || !canShuffle}
              aria-label={filtering ? "Shuffle matches" : "Shuffle"}
              aria-hidden={!canShuffle}
              tabIndex={canShuffle ? undefined : -1}
              className={`icon-press shrink-0 p-1.5 rounded text-muted-foreground/80 hover:text-foreground transition disabled:opacity-60 @2xl:ml-1 ${
                canShuffle ? "" : "invisible"
              }`}
            >
              <span className="press">
                {shuffling ? (
                  <Loader2 size={15} className="animate-spin" />
                ) : (
                  <Shuffle size={15} />
                )}
              </span>
            </button>
          )}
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

/**
 * The filter field's placeholder, which is also where the library's size is
 * reported now (aria.fm-reop).
 *
 * It replaced a heading that said "Liked Songs · 800 tracks" above the list.
 * The count is more use here: it sits on the control you reach for when the
 * list is too long to scan, which is exactly when the size matters. Falls
 * back to a plain "Filter library" until the first page lands, so the
 * placeholder never flickers a wrong number on the way up.
 */
function filterPlaceholder(
  tab: LibraryTab,
  trackTotal: number,
  albums: ListSnapshot<unknown>,
  artists: ListSnapshot<unknown>,
  playlists: ListSnapshot<unknown>,
): string {
  const ready = (s: ListSnapshot<unknown>) => s.loaded || s.items.length > 0;
  switch (tab) {
    case "songs":
      return trackTotal > 0
        ? `Filter ${plural(trackTotal, "track")}`
        : "Filter library";
    case "albums":
      return ready(albums)
        ? `Filter ${plural(albums.total, "album")}`
        : "Filter library";
    case "artists":
      return ready(artists)
        ? `Filter ${plural(artists.total, "artist")}`
        : "Filter library";
    case "playlists":
      return ready(playlists)
        ? `Filter ${plural(playlists.total, "playlist")}`
        : "Filter library";
  }
}

