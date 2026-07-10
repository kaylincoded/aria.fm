import { useCallback, useEffect, useRef, useState } from "react";
import { Heart, Loader2, Shuffle } from "lucide-react";
import * as backend from "../lib/backend";
import { formatError } from "../lib/format";
import {
  isSaved as libIsSaved,
  preloadAsSaved,
  subscribe as subscribeLibrary,
} from "../lib/librarySet";
import {
  ensureFollowedArtists,
  ensureSavedAlbums,
  ensureUserPlaylists,
  type ListSnapshot,
  peekFollowedArtists,
  peekSavedAlbums,
  peekUserPlaylistsSnapshot,
  subscribe as subscribeUser,
} from "../lib/userContext";
import { EmptyState } from "../components/EmptyState";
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
}: Props) {
  const [items, setItems] = useState<SavedTrack[]>([]);
  // Logical index of items[0] for Virtuoso; decremented on each prepend so the
  // list survives refreshTop merging freshly-saved tracks in (aria.fm-tvt).
  const [firstItemIndex, setFirstItemIndex] = useState(VIRTUOSO_START_INDEX);
  const [total, setTotal] = useState(0);
  const [shuffling, setShuffling] = useState(false);
  const [tab, setTab] = useState<LibraryTab>("songs");
  // Bump on userContext changes so the per-tab count caption tracks the
  // grids' incremental loading.
  const [, forceCount] = useState(0);
  useEffect(() => subscribeUser(() => forceCount((n) => n + 1)), []);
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

  useEffect(() => {
    loadMore();
  }, [loadMore]);

  // Warm the other tabs' caches as soon as Library mounts, so Albums /
  // Artists / Playlists are already loading (or done) by the time the
  // user clicks their tab — same warm feel as the Songs list. The caches
  // dedupe, so this is a no-op once filled.
  useEffect(() => {
    ensureSavedAlbums();
    ensureFollowedArtists();
    ensureUserPlaylists();
  }, []);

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

  const showInitialSkeleton = items.length === 0 && loading;
  const showFailed = items.length === 0 && loaded && !loading && failed;
  const showEmpty = items.length === 0 && loaded && !loading && !failed;

  const handleShuffle = async () => {
    if (shuffling) return;
    setShuffling(true);
    try {
      await onShuffle();
    } finally {
      setShuffling(false);
    }
  };

  return (
    <div className="px-6 py-6">
      <header className="mb-6 flex items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-light">Library</h1>
          <p className="text-xs text-muted-foreground/80 mt-1 tabular-nums">
            {tabCaption(
              tab,
              total,
              peekSavedAlbums(),
              peekFollowedArtists(),
              peekUserPlaylistsSnapshot(),
            )}
          </p>
        </div>
        {tab === "songs" && items.length > 0 && (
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
            Shuffle
          </button>
        )}
      </header>

      <nav className="flex items-center gap-1 mb-6">
        {LIBRARY_TABS.map(({ tab: t, label }) => (
          <button
            key={t}
            onClick={() => setTab(t)}
            className={`px-3 py-1 text-xs uppercase tracking-widest rounded transition ${
              tab === t
                ? "bg-secondary text-foreground"
                : "text-muted-foreground/80 hover:text-foreground/90"
            }`}
          >
            {label}
          </button>
        ))}
      </nav>

      {tab === "songs" && (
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

      {tab === "albums" && <LibraryAlbums />}
      {tab === "artists" && <LibraryArtists />}
      {tab === "playlists" && <LibraryPlaylists />}
    </div>
  );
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
        ? `Liked Songs · ${trackTotal.toLocaleString()} tracks`
        : "Liked Songs";
    case "albums":
      return ready(albums)
        ? `${albums.total.toLocaleString()} albums`
        : "Saved albums";
    case "artists":
      return ready(artists)
        ? `${artists.total.toLocaleString()} artists`
        : "Following";
    case "playlists":
      return ready(playlists)
        ? `${playlists.total.toLocaleString()} playlists`
        : "Playlists";
  }
}
