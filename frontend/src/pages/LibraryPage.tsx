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
  scrollRoot: React.RefObject<HTMLElement>;
  // True when nav.current.kind === "library". LibraryPage stays
  // mounted across navigation (display:none) to preserve scroll
  // position + pagination, so we use this transition to know when
  // to refetch the top of the list and pick up tracks the user has
  // saved since they last visited.
  visible: boolean;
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

export function LibraryPage({
  scrollRoot,
  visible,
  currentTrackUri,
  isCurrentTrackPlaying,
  pendingPlayUri,
  onPlay,
  onTogglePlayback,
  onAddToQueue,
  onShuffle,
}: Props) {
  const [items, setItems] = useState<SavedTrack[]>([]);
  const [total, setTotal] = useState(0);
  const [shuffling, setShuffling] = useState(false);
  const [tab, setTab] = useState<LibraryTab>("songs");
  // Bump on userContext changes so the per-tab count caption tracks the
  // grids' incremental loading.
  const [, forceCount] = useState(0);
  useEffect(() => subscribeUser(() => forceCount((n) => n + 1)), []);
  const [loading, setLoading] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const toast = useToast();

  // Refs let loadMore stay stable across renders (no items.length in deps,
  // which would re-create the function and re-fire the observer on every
  // page append).
  const offsetRef = useRef(0);
  const totalRef = useRef(0);
  const inFlightRef = useRef(false);
  const sentinelRef = useRef<HTMLDivElement | null>(null);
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
      setItems((prev) => [...prev, ...page.items]);
      // Every track returned from /v1/me/tracks is by definition Liked,
      // so seed the librarySet cache up-front. Without this, the right-
      // click menu on a Liked Songs row would label the toggle "Save to
      // Liked Songs" until the per-id contains roundtrip resolves.
      preloadAsSaved(
        "track",
        page.items.map((it) => it.track.id),
      );
      setTotal(page.total);
    } catch (e) {
      toast.push(formatError(e));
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
      setItems((prev) => {
        const existing = new Set(prev.map((it) => it.track.id));
        const fresh = page.items.filter((it) => !existing.has(it.track.id));
        if (fresh.length === 0) return prev;
        return [...fresh, ...prev];
      });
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
    if (offsetRef.current === 0) return;
    refreshTop();
  }, [visible, refreshTop]);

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

  useEffect(() => {
    const sentinel = sentinelRef.current;
    const root = scrollRoot.current;
    if (!sentinel) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting) loadMore();
      },
      { root, rootMargin: "500px" },
    );
    observer.observe(sentinel);
    return () => observer.disconnect();
  }, [loadMore, scrollRoot]);

  const showInitialSkeleton = items.length === 0 && loading;
  const showEmpty = items.length === 0 && loaded && !loading;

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
          {showEmpty && (
            <EmptyState
              icon={<Heart size={40} strokeWidth={1.25} />}
              title="No saved tracks yet"
              hint="Tap the heart on any track and it'll show up here."
            />
          )}
          {items.length > 0 && (
            <div className="flex flex-col gap-0.5">
              {items.map((it) => (
                <TrackRow
                  key={it.track.uri}
                  track={it.track}
                  isCurrent={currentTrackUri === it.track.uri}
                  isPlaying={
                    currentTrackUri === it.track.uri && !!isCurrentTrackPlaying
                  }
                  isPending={pendingPlayUri === it.track.uri}
                  onPlay={onPlay}
                  onTogglePlayback={onTogglePlayback}
                  onAddToQueue={onAddToQueue}
                  lazyOffscreen
                />
              ))}
            </div>
          )}
          <div ref={sentinelRef} className="h-8" />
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
