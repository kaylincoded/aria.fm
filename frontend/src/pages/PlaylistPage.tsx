import { plural } from "../lib/plural";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Loader2, ListMusic, Play } from "lucide-react";
import * as backend from "../lib/backend";
import { getPlaylistCached, peekPlaylist } from "../lib/entityCache";
import { peekPlaylistHint } from "../lib/hints";
import { useContextMenu } from "../lib/contextMenu";
import { useTrackArt } from "../lib/imageCache";
import { buildPlaylistMenu } from "../lib/menus/playlist";
import { useNav } from "../lib/nav";
import {
  PLAYLIST_CHANGED,
  PLAYLIST_DELETED,
  usePlaylistOps,
  type PlaylistChangedDetail,
} from "../lib/playlistOps";
import {
  ensureCurrentUserID,
  peekCurrentUserID,
} from "../lib/userContext";
import { EmptyState } from "../components/EmptyState";
import { SkeletonRows } from "../components/Skeleton";
import { TrackRow } from "../components/TrackRow";
import { useToast } from "../components/Toast";
import { formatError } from "../lib/format";
import type { Playlist, PlaylistTrack, Track } from "../types/spotify";
import { FadeImg } from "../components/FadeImg";
import { sdkPlaylist, sdkTrack } from "../lib/legacy";

interface Props {
  id: string;
  currentTrackUri?: string;
  isCurrentTrackPlaying?: boolean;
  pendingPlayUri?: string | null;
  onPlayInContext: (contextUri: string, trackUri?: string) => void;
  onTogglePlayback?: () => void;
  onAddToQueue: (uri: string) => void;
}

export function PlaylistPage({
  id,
  currentTrackUri,
  isCurrentTrackPlaying,
  pendingPlayUri,
  onPlayInContext,
  onTogglePlayback,
  onAddToQueue,
}: Props) {
  const toast = useToast();
  const ctxMenu = useContextMenu();
  const nav = useNav();
  const playlistOps = usePlaylistOps();

  // Lazy init prefers the resolved entity, falls back to a hint stashed
  // by the previous page (search card click). Mirrors AlbumPage so the
  // hero name + cover paint instantly on first frame instead of flashing
  // a skeleton.
  const [playlist, setPlaylist] = useState<Playlist | null>(
    () => peekPlaylist(id) ?? peekPlaylistHint(id) ?? null,
  );
  const [items, setItems] = useState<PlaylistTrack[]>(
    () => peekPlaylist(id)?.tracks?.items ?? [],
  );
  const [loading, setLoading] = useState(true);
  const [paging, setPaging] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Initial fetch — GetPlaylist returns metadata + inline first 100
  // items. tracks.total tells us whether the rest still need loading
  // (see the GetPlaylistTracksAll effect below). Routed through
  // entityCache for back-button / re-visit free of round-trip.
  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setItems([]);
    setError(null);
    getPlaylistCached(id)
      .then((p) => {
        if (cancelled) return;
        setPlaylist(p);
        setItems(p.tracks?.items ?? []);
      })
      .catch((e: unknown) => {
        if (cancelled) return;
        setError(formatError(e));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [id]);

  // Resolve the signed-in user id so the menu can tell whether this
  // playlist is owned (→ Edit / Delete instead of Save).
  useEffect(() => {
    ensureCurrentUserID();
  }, []);

  // Reflect edit / delete done from the context menu without a refetch —
  // the event detail carries the new values.
  useEffect(() => {
    const onChanged = (e: Event) => {
      const d = (e as CustomEvent<PlaylistChangedDetail>).detail;
      if (d.id !== id) return;
      setPlaylist((prev) =>
        prev
          ? { ...prev, name: d.name, description: d.description, public: d.public }
          : prev,
      );
    };
    const onDeleted = (e: Event) => {
      const d = (e as CustomEvent<{ id: string }>).detail;
      if (d.id === id) nav.back();
    };
    window.addEventListener(PLAYLIST_CHANGED, onChanged);
    window.addEventListener(PLAYLIST_DELETED, onDeleted);
    return () => {
      window.removeEventListener(PLAYLIST_CHANGED, onChanged);
      window.removeEventListener(PLAYLIST_DELETED, onDeleted);
    };
  }, [id, nav]);

  // Playlists can be much longer than albums (1k+ items is common). Pull
  // the rest in a single backend call once the inline first page is in;
  // the backend fetches the remaining pages concurrently. restLoadedRef
  // gates it to one fire per id (replaces the old per-page chain).
  const restLoadedRef = useRef<string | null>(null);
  useEffect(() => {
    if (!playlist?.tracks) return;
    if (restLoadedRef.current === id) return;
    const have = playlist.tracks.items?.length ?? 0;
    const total = playlist.tracks.total;
    if (have >= total) {
      restLoadedRef.current = id;
      return;
    }
    restLoadedRef.current = id;
    let cancelled = false;
    setPaging(true);
    backend
      .GetPlaylistTracksAll(id, have, total)
      .then((rest) => {
        if (!cancelled) setItems((prev) => [...prev, ...rest]);
      })
      .catch((e: unknown) => {
        if (!cancelled) toast.push(formatError(e));
      })
      .finally(() => {
        if (!cancelled) setPaging(false);
      });
    return () => {
      cancelled = true;
    };
  }, [playlist?.tracks, id, toast]);

  const cover = useTrackArt(playlist?.images?.[0]?.url);

  // Strip Spotify's HTML-flavoured description into plain text. The
  // API hands back &amp; etc + occasional <a> tags; rendering raw is
  // an XSS risk and we want a single-line truncate-on-overflow anyway.
  // Memoized so re-renders don't reparse on every paint.
  const description = useMemo(
    () => decodePlaylistDescription(playlist?.description),
    [playlist?.description],
  );

  // Drop items where Spotify returned track=null (removed by uploader,
  // pulled from catalog, etc). Compute totals against the surviving
  // tracks so the duration matches what we'll actually render.
  const visible = useMemo(
    () => items.filter((it): it is PlaylistTrackWithTrack => it.track != null),
    [items],
  );
  const totalMs = visible.reduce(
    (acc, it) => acc + (it.track.duration_ms ?? 0),
    0,
  );

  // Stable per-playlist play handler so the memoized TrackRows don't all
  // re-render on each playback tick. TrackRow invokes it with the row's uri.
  const playInPlaylist = useCallback(
    (uri: string) => {
      if (playlist) onPlayInContext(playlist.uri, uri);
    },
    [playlist, onPlayInContext],
  );

  if (!playlist) {
    if (loading) {
      return (
        <div className="px-4 sm:px-6 py-6">
          <div className="flex gap-4 sm:gap-6 mb-8">
            <div className="w-28 h-28 sm:w-48 sm:h-48 rounded bg-secondary animate-pulse flex-shrink-0" />
            <div className="flex flex-col justify-end gap-3 flex-1 min-w-0">
              <div className="h-3 w-20 bg-secondary/60 rounded animate-pulse" />
              <div className="h-8 w-2/3 bg-secondary rounded animate-pulse" />
              <div className="h-3 w-1/3 bg-secondary/60 rounded animate-pulse" />
            </div>
          </div>
          <SkeletonRows count={10} />
        </div>
      );
    }
    return (
      <div className="px-4 sm:px-6 py-6">
        <EmptyState
          title="Couldn't load playlist"
          hint={error ?? "Unknown error"}
        />
      </div>
    );
  }

  const totalTracks = playlist.tracks?.total ?? visible.length;
  const ownerName = playlist.owner?.display_name || playlist.owner?.id || "—";

  const openPlaylistMenu = (e: React.MouseEvent) =>
    ctxMenu.open(e, () =>
      buildPlaylistMenu(sdkPlaylist(playlist, peekCurrentUserID()), {
        navRadio: (seed) => nav.navigate({ kind: "station", seed }),
        toast: (msg, kind, icon) => toast.push(msg, kind, icon),
        onEdit: playlistOps.editPlaylist,
        onDelete: playlistOps.deletePlaylist,
      }),
    );

  return (
    <div className="px-4 sm:px-6 py-6">
      <header className="flex gap-4 sm:gap-6 mb-8" onContextMenu={openPlaylistMenu}>
        <div className="w-28 h-28 sm:w-48 sm:h-48 rounded overflow-hidden flex-shrink-0 shadow-2xl bg-secondary flex items-center justify-center">
          {cover ? (
            <FadeImg src={cover} className="w-full h-full object-cover" />
          ) : (
            <ListMusic
              size={48}
              strokeWidth={1.25}
              className="text-muted-foreground/40"
            />
          )}
        </div>
        <div className="flex flex-col justify-end gap-2 min-w-0 flex-1">
          {/* hero-text-shadow + foreground-alpha, matching AlbumPage
              (aria.fm-jwpx): this header sits in the hero's least-scrimmed
              band, where the muted token and no shadow left the metadata
              unreadable over light cover photos. */}
          <p className="hero-text-shadow text-[10px] uppercase tracking-widest text-foreground/55">
            {playlist.public ? "playlist" : "private playlist"}
          </p>
          <h1 className="hero-text-shadow text-2xl sm:text-4xl font-light leading-tight line-clamp-2 sm:line-clamp-none sm:truncate">
            {playlist.name}
          </h1>
          {description && (
            <p className="hero-text-shadow text-sm text-foreground/75 line-clamp-2">
              {description}
            </p>
          )}
          <div className="hero-text-shadow text-xs text-foreground/65 tabular-nums">
            {[
              `by ${ownerName}`,
              plural(totalTracks, "track"),
              fmtPlaylistDuration(totalMs),
            ]
              .filter(Boolean)
              .join(" · ")}
          </div>
          <div className="mt-3 flex items-center gap-2">
            <button
              onClick={() => onPlayInContext(playlist.uri)}
              className="flex items-center gap-2 px-4 py-2 text-sm bg-primary hover:bg-primary/90 text-primary-foreground rounded-full transition"
            >
              {pendingPlayUri === playlist.uri ? (
                <Loader2 size={14} className="animate-spin" />
              ) : (
                <Play size={14} fill="currentColor" />
              )}
              Play
            </button>
          </div>
        </div>
      </header>

      <div className="flex flex-col gap-0.5">
        {visible.length === 0 && loading && <SkeletonRows count={8} />}
        {visible.map((it, i) => (
          <TrackRow
            wrapTitle
            // Playlists may legitimately contain the same track twice, so
            // the position index stays in the key for uniqueness.
            key={`${it.track.uri}-${i}`}
            track={sdkTrack(it.track)}
            isCurrent={currentTrackUri === it.track.uri}
            isPlaying={
              currentTrackUri === it.track.uri && !!isCurrentTrackPlaying
            }
            isPending={pendingPlayUri === it.track.uri}
            onPlay={playInPlaylist}
            onTogglePlayback={onTogglePlayback}
            onAddToQueue={onAddToQueue}
            lazyOffscreen
          />
        ))}
        {paging && (
          <p className="text-xs text-muted-foreground/80 text-center py-3">
            Loading…
          </p>
        )}
      </div>
    </div>
  );
}

// Narrowed PlaylistTrack where .track is guaranteed non-null. Used after
// the visible[] filter so downstream code doesn't need to keep null-
// guarding every reference.
type PlaylistTrackWithTrack = Omit<PlaylistTrack, "track"> & { track: Track };

// Spotify playlist descriptions are HTML-flavoured (entities + the
// occasional anchor tag). Parse and pull out plain text rather than
// trust the source enough to render — descriptions show up in a
// limited single-line slot anyway, so anchor links would be lost
// regardless.
function decodePlaylistDescription(raw: string | undefined): string {
  if (!raw) return "";
  if (typeof DOMParser === "undefined") return raw;
  // DOMParser parses inertly — it never runs scripts or loads resources — so
  // decoding entities and stripping tags out of Spotify's HTML-flavoured
  // description carries no injection risk, unlike assigning to innerHTML
  // (aria.fm-nq0).
  const doc = new DOMParser().parseFromString(raw, "text/html");
  return (doc.body.textContent || "").trim();
}

// Playlist total length: "1h 23m" / "42m" / "0:48" forms. Mirrors
// AlbumPage's fmtAlbumDuration so detail pages format alike.
function fmtPlaylistDuration(ms: number): string {
  const total = Math.floor(ms / 1000);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m ${s.toString().padStart(2, "0")}s`;
  return `${s}s`;
}
