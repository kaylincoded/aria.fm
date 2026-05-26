import { useCallback, useEffect, useMemo, useState } from "react";
import { Loader2, Play } from "lucide-react";
import * as backend from "../lib/backend";
import {
  getArtistCached,
  peekArtist,
  warmAlbum,
} from "../lib/entityCache";
import { formatError } from "../lib/format";
import { hintAlbum, peekArtistHint } from "../lib/hints";
import { useContextMenu } from "../lib/contextMenu";
import { buildArtistMenu } from "../lib/menus/artist";
import { useNav } from "../lib/nav";
import { prefetchAlbumCovers, useTrackArt } from "../lib/imageCache";
import { EmptyState } from "../components/EmptyState";
import { SkeletonRows } from "../components/Skeleton";
import { TrackRow } from "../components/TrackRow";
import { useToast } from "../components/Toast";
import type { Album, Artist, Track } from "../types/spotify";

interface Props {
  id: string;
  currentTrackUri?: string;
  isCurrentTrackPlaying?: boolean;
  pendingPlayUri?: string | null;
  // Top tracks span multiple albums — no single context URI works, so
  // we send the explicit URI list with offset. Spotify treats the list
  // as the context, so Next advances through the rest of the popular
  // tracks instead of stranding playback after one song.
  onPlayTrackList: (uris: string[], offsetUri?: string) => void;
  onPlayInContext: (contextUri: string, trackUri?: string) => void;
  onTogglePlayback?: () => void;
  onAddToQueue: (uri: string) => void;
}

const ALBUM_PAGE_SIZE = 50;
const TOP_TRACKS_VISIBLE = 5;

export function ArtistPage({
  id,
  currentTrackUri,
  isCurrentTrackPlaying,
  pendingPlayUri,
  onPlayTrackList,
  onPlayInContext,
  onTogglePlayback,
  onAddToQueue,
}: Props) {
  const nav = useNav();
  const toast = useToast();
  const ctxMenu = useContextMenu();
  // Lazy init prefers the fully-resolved entity (warmed on TrackRow
  // mount, so it's usually already there before any click). Falls back
  // to the partial hint stashed by the calling page, then to null
  // (which shows skeleton).
  const [artist, setArtist] = useState<Artist | null>(
    () => peekArtist(id) ?? peekArtistHint(id) ?? null,
  );
  const [topTracks, setTopTracks] = useState<Track[]>([]);
  const [albums, setAlbums] = useState<Album[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [showAllTopTracks, setShowAllTopTracks] = useState(false);

  // Parallel-load the three independent surfaces. Failures on top tracks
  // or albums don't kill the whole page — the artist header alone is
  // enough to confirm the route landed.
  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setTopTracks([]);
    setAlbums([]);
    setError(null);

    Promise.all([
      getArtistCached(id),
      backend.GetArtistTopTracks(id).catch((e) => {
        toast.push(formatError(e, "Top tracks"));
        return [] as Track[];
      }),
      backend
        .GetArtistAlbums(id, "album,single,compilation", ALBUM_PAGE_SIZE, 0)
        .catch((e) => {
          toast.push(formatError(e, "Albums"));
          return { items: [] as Album[], limit: 0, offset: 0, total: 0 };
        }),
    ])
      .then(([a, tracks, albumsPage]) => {
        if (cancelled) return;
        setArtist(a);
        setTopTracks(tracks);
        setAlbums(dedupeAlbums(albumsPage.items));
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
  }, [id, toast]);

  const hero = useTrackArt(artist?.images?.[0]?.url);

  if (!artist) {
    if (loading) {
      return (
        <div>
          <div className="h-64 bg-secondary animate-pulse" />
          <div className="px-6 py-6">
            <div className="h-3 w-32 bg-secondary/60 rounded animate-pulse mb-3" />
            <div className="h-6 w-48 bg-secondary rounded animate-pulse mb-6" />
            <SkeletonRows count={5} />
          </div>
        </div>
      );
    }
    return (
      <div className="px-6 py-6">
        <EmptyState
          title="Couldn't load artist"
          hint={error ?? "Unknown error"}
        />
      </div>
    );
  }

  const followerCount = artist.followers?.total ?? 0;
  // Memoized so a playback tick re-render doesn't allocate new arrays — which
  // would re-render the memoized top-track TrackRows for no reason.
  const topTracksToShow = useMemo(
    () =>
      showAllTopTracks ? topTracks : topTracks.slice(0, TOP_TRACKS_VISIBLE),
    [showAllTopTracks, topTracks],
  );
  const topTrackUris = useMemo(() => topTracks.map((t) => t.uri), [topTracks]);
  const groups = groupAlbums(albums);
  const playTopTracks = () => {
    if (topTrackUris.length === 0) return;
    onPlayTrackList(topTrackUris);
  };
  // Stable per-artist top-track play handler for the memoized TrackRows.
  const playTopTrack = useCallback(
    (uri: string) => onPlayTrackList(topTrackUris, uri),
    [onPlayTrackList, topTrackUris],
  );

  return (
    <div>
      <header
        className="relative h-80 overflow-hidden"
        onContextMenu={(e) => {
          if (!artist) return;
          ctxMenu.open(e, () =>
            buildArtistMenu(artist, {
              toast: (msg, kind) => toast.push(msg, kind),
            }),
          );
        }}
      >
        {/* Pulsing backdrop while the hero loads — covers the gap when
            only the hint Artist (no images) populated the header. */}
        {!hero && (
          <div className="absolute inset-0 bg-secondary/40 animate-pulse" />
        )}
        {hero && (
          <img
            src={hero}
            alt=""
            className="absolute inset-0 w-full h-full object-cover"
            style={{ objectPosition: "center 15%" }}
          />
        )}
        {/* Single linear gradient from solid bg at the bottom (anchoring
            the title block) to transparent at the top. A `via-` middle
            stop is what produced the visible band in the previous pass —
            CSS interpolates color+alpha, and `bg/60` reads as an elbow.
            Two-stop linear gives a smooth fade. */}
        <div className="absolute inset-0 bg-gradient-to-t from-background to-transparent pointer-events-none" />
        <div className="absolute inset-0 flex items-end px-6 pb-5">
          <div>
            <p className="text-[10px] uppercase tracking-widest text-muted-foreground/80">
              artist
            </p>
            <h1 className="text-5xl font-light leading-tight tracking-tight mt-1">
              {artist.name}
            </h1>
            {/* Followers + genres come from the full GetArtist response,
                but the line is always rendered so the title block
                doesn't shrink upward when data lands. While the partial
                hint is on screen (no followers field yet), the content
                is `invisible` — takes the same space, no misleading
                "0 followers" text. */}
            <p
              className={`text-xs mt-2 tabular-nums ${
                artist.followers !== undefined
                  ? "text-muted-foreground/80"
                  : "invisible"
              }`}
            >
              {fmtFollowers(followerCount)} followers
              {artist.genres && artist.genres.length > 0 && (
                <> · {artist.genres.slice(0, 3).join(", ")}</>
              )}
            </p>
          </div>
        </div>
      </header>

      <div className="px-6 py-6 space-y-10">
        {topTracks.length > 0 && (
          <section>
            <div className="flex items-center justify-between mb-4">
              <h2 className="text-lg font-light">Popular</h2>
              <button
                onClick={playTopTracks}
                className="flex items-center gap-2 px-4 py-1.5 text-xs bg-primary hover:bg-primary/90 text-primary-foreground rounded-full transition"
              >
                {/* handlePlayTrackList keys pending on uris[0] when no
                    offset is passed — match that here. */}
                {pendingPlayUri && pendingPlayUri === topTrackUris[0] ? (
                  <Loader2 size={12} className="animate-spin" />
                ) : (
                  <Play size={12} fill="currentColor" />
                )}
                Play
              </button>
            </div>
            <div className="flex flex-col gap-0.5">
              {topTracksToShow.map((t, i) => (
                <TrackRow
                  key={t.uri}
                  track={t}
                  trackNumber={i + 1}
                  hideArtists
                  isCurrent={currentTrackUri === t.uri}
                  isPlaying={
                    currentTrackUri === t.uri && !!isCurrentTrackPlaying
                  }
                  isPending={pendingPlayUri === t.uri}
                  onPlay={playTopTrack}
                  onTogglePlayback={onTogglePlayback}
                  onAddToQueue={onAddToQueue}
                />
              ))}
            </div>
            {topTracks.length > TOP_TRACKS_VISIBLE && (
              <button
                onClick={() => setShowAllTopTracks((v) => !v)}
                className="mt-3 text-xs text-muted-foreground hover:text-foreground transition"
              >
                {showAllTopTracks ? "Show less" : `Show all ${topTracks.length}`}
              </button>
            )}
          </section>
        )}

        {groups.albums.length > 0 && (
          <AlbumSection
            title="Albums"
            albums={groups.albums}
            onAlbumClick={(a) => {
              hintAlbum(a);
              nav.navigate({ kind: "album", id: a.id });
            }}
            onPlay={(albumUri) => onPlayInContext(albumUri)}
            pendingPlayUri={pendingPlayUri}
          />
        )}
        {groups.singles.length > 0 && (
          <AlbumSection
            title="Singles & EPs"
            albums={groups.singles}
            onAlbumClick={(a) => {
              hintAlbum(a);
              nav.navigate({ kind: "album", id: a.id });
            }}
            onPlay={(albumUri) => onPlayInContext(albumUri)}
            pendingPlayUri={pendingPlayUri}
          />
        )}
        {groups.compilations.length > 0 && (
          <AlbumSection
            title="Compilations"
            albums={groups.compilations}
            onAlbumClick={(a) => {
              hintAlbum(a);
              nav.navigate({ kind: "album", id: a.id });
            }}
            onPlay={(albumUri) => onPlayInContext(albumUri)}
            pendingPlayUri={pendingPlayUri}
          />
        )}
      </div>
    </div>
  );
}

function AlbumSection({
  title,
  albums,
  onAlbumClick,
  onPlay,
  pendingPlayUri,
}: {
  title: string;
  albums: Album[];
  onAlbumClick: (album: Album) => void;
  onPlay: (uri: string) => void;
  pendingPlayUri?: string | null;
}) {
  return (
    <section>
      <h2 className="text-lg font-light mb-4">{title}</h2>
      <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 gap-4">
        {albums.map((a) => (
          <AlbumCard
            key={a.id}
            album={a}
            onClick={() => onAlbumClick(a)}
            onPlay={() => onPlay(a.uri)}
            isPending={pendingPlayUri === a.uri}
          />
        ))}
      </div>
    </section>
  );
}

function AlbumCard({
  album,
  onClick,
  onPlay,
  isPending,
}: {
  album: Album;
  onClick: () => void;
  onPlay: () => void;
  isPending?: boolean;
}) {
  const cover = useTrackArt(album.images?.[1]?.url ?? album.images?.[0]?.url);
  const year = album.release_date?.slice(0, 4);
  // Warm the high-res variant during idle time so clicking the card
  // lands on AlbumPage with the hero already in cache. The medium
  // variant rendered above is the listing thumbnail; AlbumPage uses
  // images[0] (640px) which would otherwise be a cold fetch on nav.
  useEffect(() => {
    prefetchAlbumCovers(album);
  }, [album]);
  return (
    <div
      onClick={onClick}
      onMouseEnter={() => warmAlbum(album.id)}
      className="group cursor-pointer p-2 rounded hover:bg-secondary/40 transition"
    >
      <div className="relative aspect-square mb-2 rounded shadow-lg overflow-hidden bg-secondary">
        {cover && (
          <img src={cover} alt="" className="w-full h-full object-cover" />
        )}
        <button
          onClick={(e) => {
            e.stopPropagation();
            onPlay();
          }}
          className={`absolute bottom-2 right-2 w-9 h-9 rounded-full bg-primary text-primary-foreground flex items-center justify-center transition shadow-xl ${
            isPending ? "opacity-100" : "opacity-0 group-hover:opacity-100"
          }`}
          aria-label={`Play ${album.name}`}
        >
          {isPending ? (
            <Loader2 size={14} className="animate-spin" />
          ) : (
            <Play size={14} fill="currentColor" />
          )}
        </button>
      </div>
      <div className="text-sm truncate">{album.name}</div>
      <div className="text-xs text-muted-foreground/80 truncate">
        {year}
        {album.album_type === "single" && " · Single"}
        {album.album_type === "compilation" && " · Compilation"}
      </div>
    </div>
  );
}

interface Groups {
  albums: Album[];
  singles: Album[];
  compilations: Album[];
}

function groupAlbums(items: Album[]): Groups {
  const g: Groups = { albums: [], singles: [], compilations: [] };
  for (const a of items) {
    if (a.album_type === "single") g.singles.push(a);
    else if (a.album_type === "compilation") g.compilations.push(a);
    else g.albums.push(a);
  }
  return g;
}

// Spotify returns duplicate releases for albums available in multiple
// markets (same name, slightly different IDs). Collapse by lowercase
// name keeping the earliest release date.
function dedupeAlbums(items: Album[]): Album[] {
  const byName = new Map<string, Album>();
  for (const a of items) {
    const key = a.name.toLowerCase();
    const existing = byName.get(key);
    if (!existing) {
      byName.set(key, a);
      continue;
    }
    if ((a.release_date ?? "") < (existing.release_date ?? "")) {
      byName.set(key, a);
    }
  }
  return [...byName.values()].sort(
    (a, b) => (b.release_date ?? "").localeCompare(a.release_date ?? ""),
  );
}

function fmtFollowers(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`;
  return n.toLocaleString();
}
