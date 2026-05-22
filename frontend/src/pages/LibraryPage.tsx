import { useCallback, useEffect, useRef, useState } from "react";
import { Heart } from "lucide-react";
import * as backend from "../lib/backend";
import {
  isSaved as libIsSaved,
  preloadAsSaved,
  subscribe as subscribeLibrary,
} from "../lib/librarySet";
import { EmptyState } from "../components/EmptyState";
import { SkeletonRows } from "../components/Skeleton";
import { TrackRow } from "../components/TrackRow";
import { useToast } from "../components/Toast";
import type { SavedTrack } from "../types/spotify";

interface Props {
  scrollRoot: React.RefObject<HTMLElement>;
  currentTrackUri?: string;
  isCurrentTrackPlaying?: boolean;
  pendingPlayUri?: string | null;
  onPlay: (uri: string) => void;
  onTogglePlayback?: () => void;
  onAddToQueue: (uri: string) => void;
}

const PAGE_SIZE = 50;

export function LibraryPage({
  scrollRoot,
  currentTrackUri,
  isCurrentTrackPlaying,
  pendingPlayUri,
  onPlay,
  onTogglePlayback,
  onAddToQueue,
}: Props) {
  const [items, setItems] = useState<SavedTrack[]>([]);
  const [total, setTotal] = useState(0);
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
      toast.push(e instanceof Error ? e.message : String(e));
    } finally {
      inFlightRef.current = false;
      setLoading(false);
      setLoaded(true);
    }
  }, [toast]);

  useEffect(() => {
    loadMore();
  }, [loadMore]);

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

  return (
    <div className="px-6 py-6">
      <header className="mb-6">
        <h1 className="text-2xl font-light">Liked Songs</h1>
        {total > 0 && (
          <p className="text-xs text-muted-foreground/80 mt-1 tabular-nums">
            {total.toLocaleString()} tracks
          </p>
        )}
      </header>

      {showInitialSkeleton && <SkeletonRows count={8} />}

      {showEmpty && (
        <EmptyState
          icon={<Heart size={40} strokeWidth={1.25} />}
          title="No saved tracks yet"
          hint="Tap the heart on any track in Spotify and it'll show up here."
        />
      )}

      {items.length > 0 && (
        <div className="flex flex-col gap-0.5">
          {items.map((it, i) => (
            <TrackRow
              key={`${it.track.uri}-${i}`}
              track={it.track}
              isCurrent={currentTrackUri === it.track.uri}
              isPlaying={
                currentTrackUri === it.track.uri && !!isCurrentTrackPlaying
              }
              isPending={pendingPlayUri === it.track.uri}
              onPlay={onPlay}
              onTogglePlayback={onTogglePlayback}
              onAddToQueue={onAddToQueue}
            />
          ))}
        </div>
      )}

      <div ref={sentinelRef} className="h-8" />
      {loading && items.length > 0 && (
        <p className="text-xs text-muted-foreground/80 text-center py-3">Loading…</p>
      )}
    </div>
  );
}
