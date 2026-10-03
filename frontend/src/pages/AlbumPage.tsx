import { plural } from "../lib/plural";
import { useCallback, useEffect, useRef, useState } from "react";
import { Loader2, Play } from "lucide-react";
import * as backend from "../lib/backend";
import { useContextMenu } from "../lib/contextMenu";
import {
  getAlbumCached,
  getArtistCached,
  peekAlbum,
  peekArtist,
  warmArtist,
} from "../lib/entityCache";
import { hintArtist, peekAlbumHint, takeFocusTrack } from "../lib/hints";
import { buildAlbumMenu } from "../lib/menus/album";
import { useNav } from "../lib/nav";
import { useTrackArt } from "../lib/imageCache";
import { formatReleaseDate } from "../lib/releaseDate";
import { EmptyState } from "../components/EmptyState";
import { FrostPanel } from "../components/FrostPanel";
import { useRegisterHeroBackdrop } from "../components/HeroBackdrop";
import { SkeletonRows } from "../components/Skeleton";
import { TrackRow } from "../components/TrackRow";
import { useToast } from "../components/Toast";
import { formatError } from "../lib/format";
import { scrollRowToCenter } from "../lib/scroll";
import type { Album, Track } from "../types/spotify";
import { FadeImg } from "../components/FadeImg";
import { sdkAlbum, sdkTrack } from "../lib/legacy";

interface Props {
  id: string;
  // Route key, used to register this page's hero with the shared backdrop.
  heroKey: string;
  currentTrackUri?: string;
  isCurrentTrackPlaying?: boolean;
  pendingPlayUri?: string | null;
  onPlayInContext: (contextUri: string, trackUri?: string) => void;
  onTogglePlayback?: () => void;
  onAddToQueue: (uri: string) => void;
}

export function AlbumPage({
  id,
  heroKey,
  currentTrackUri,
  isCurrentTrackPlaying,
  pendingPlayUri,
  onPlayInContext,
  onTogglePlayback,
  onAddToQueue,
}: Props) {
  const nav = useNav();
  const toast = useToast();
  const ctxMenu = useContextMenu();
  // Lazy init prefers the fully-resolved entity (warmed eagerly on
  // TrackRow mount, usually already there before any click). Falls back
  // to the partial hint stashed by the calling page, then to null.
  const [album, setAlbum] = useState<Album | null>(
    () => peekAlbum(id) ?? peekAlbumHint(id) ?? null,
  );
  // Tracks live in album.tracks.items once the value is resolved. Lazy
  // init also pulls them from the peeked entity so the body lights up
  // on first paint when the warm path is hot.
  const [tracks, setTracks] = useState<Track[]>(
    () => peekAlbum(id)?.tracks?.items ?? [],
  );
  const [loading, setLoading] = useState(true);
  const [paging, setPaging] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Scroll a target track into view once when the album opens. The target
  // is a pending focus-track hint when a surface navigated to a specific
  // TRACK (palette rows), else the currently-playing track, so landing here
  // from the now-playing bar lands on the track you're hearing (Spotify /
  // Apple Music behaviour). currentRowRef attaches to the matching row;
  // didScrollRef gates it to a single fire per album so it doesn't yank
  // the scroll as playback advances.
  const currentRowRef = useRef<HTMLDivElement | null>(null);
  const didScrollRef = useRef(false);
  // Consumed once per mount — detail pages remount per navigation.
  const [focusUri] = useState(() => takeFocusTrack(id));

  // Initial fetch — GetAlbum returns metadata + the first inline page of
  // tracks (~50 max). album.tracks.total tells us whether more pagination
  // is needed; loadMore() pulls the rest. Routed through entityCache so
  // back-button / re-visit / hover-prefetch all skip the RPC.
  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setTracks([]);
    setError(null);
    getAlbumCached(id)
      .then((a) => {
        if (cancelled) return;
        setAlbum(a);
        setTracks(a.tracks?.items ?? []);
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

  // For albums >50 tracks (rare — usually compilations/box sets), pull the
  // rest in a single backend call once the inline first page is in. The
  // backend fetches the remaining pages concurrently, so this fires once
  // per album instead of the old per-page cascade. restLoadedRef gates it
  // to a single fire per id.
  const restLoadedRef = useRef<string | null>(null);
  useEffect(() => {
    if (!album?.tracks) return;
    if (restLoadedRef.current === id) return;
    const have = album.tracks.items?.length ?? 0;
    if (have >= album.tracks.total) {
      restLoadedRef.current = id;
      return;
    }
    restLoadedRef.current = id;
    let cancelled = false;
    setPaging(true);
    backend
      .GetAlbumTracksAll(id, have)
      .then((rest) => {
        if (!cancelled) setTracks((prev) => [...prev, ...rest]);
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
  }, [album?.tracks, id, toast]);

  // Reset the scroll gate whenever the album changes so a fresh visit
  // re-targets the current track.
  useEffect(() => {
    didScrollRef.current = false;
  }, [id]);

  // Once tracks are in and the target track belongs to this album,
  // scroll its row into view (centered). Fires at most once per album.
  useEffect(() => {
    if (didScrollRef.current) return;
    const target = focusUri ?? currentTrackUri;
    if (!target || tracks.length === 0) return;
    if (!tracks.some((t) => t.uri === target)) return;
    const el = currentRowRef.current;
    if (!el) return;
    didScrollRef.current = true;
    scrollRowToCenter(el, "smooth");
  }, [tracks, currentTrackUri, focusUri]);

  // Stable per-album play handler so the memoized TrackRows below don't all
  // re-render on each playback tick. TrackRow invokes it with the row's uri.
  const playInAlbum = useCallback(
    (uri: string) => {
      if (album) onPlayInContext(album.uri, uri);
    },
    [album, onPlayInContext],
  );

  // Resolve the album's primary artist photo for the page backdrop. Album
  // artist objects come back without images, so fetch (cached) the full
  // artist. Seeds synchronously from the entity cache when it's already warm
  // (e.g. arrived here from the artist page or a warmed track row).
  const primaryArtistId = album?.artists?.[0]?.id;
  const [artistHero, setArtistHero] = useState<string | undefined>(undefined);
  useEffect(() => {
    if (!primaryArtistId) {
      setArtistHero(undefined);
      return;
    }
    const cached = peekArtist(primaryArtistId);
    if (cached?.images?.length) {
      setArtistHero(cached.images[0]?.url);
      return;
    }
    let cancelled = false;
    getArtistCached(primaryArtistId)
      .then((a) => {
        if (!cancelled) setArtistHero(a.images?.[0]?.url);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [primaryArtistId]);

  const cover = useTrackArt(album?.images?.[0]?.url);

  // Feed the album's primary-artist photo to the shared backdrop behind the
  // detail stack (rendered once by PageStack — see HeroBackdrop.tsx). Sharing
  // the artist's hero is what lets artist <-> album navigation keep the
  // backdrop perfectly still. Above the early returns for stable hook order.
  useRegisterHeroBackdrop(heroKey, artistHero);

  // Only show full skeleton when we have zero data — hint cache or
  // entityCache should usually populate `album` on the first render.
  if (!album) {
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
          title="Couldn't load album"
          hint={error ?? "Unknown error"}
        />
      </div>
    );
  }

  const totalMs = tracks.reduce((acc, t) => acc + t.duration_ms, 0);
  const year = formatReleaseDate(album.release_date, album.release_date_precision);

  const openAlbumMenu = (e: React.MouseEvent) =>
    ctxMenu.open(e, () =>
      buildAlbumMenu(sdkAlbum(album), {
        navArtist: (id) => {
          const hit = album.artists?.find((a) => a.id === id);
          if (hit) hintArtist(hit);
          nav.navigate({ kind: "artist", id });
        },
        toast: (msg, kind, icon) => toast.push(msg, kind, icon),
      }),
    );

  return (
    <div className="relative">
      <div className="px-4 sm:px-6 py-6">
        <header
          className="flex gap-4 sm:gap-6 mb-8"
          onContextMenu={openAlbumMenu}
        >
          <div className="w-28 h-28 sm:w-48 sm:h-48 rounded overflow-hidden flex-shrink-0 shadow-2xl bg-secondary">
            {cover && (
              <FadeImg src={cover} className="w-full h-full object-cover" />
            )}
          </div>
          <div className="flex flex-col justify-end gap-2 min-w-0 flex-1">
            {/* Hero secondary text is foreground-alpha, NOT the muted token
                (aria.fm-jwpx): muted-foreground is 60% grey calibrated for the
                near-black page background, and the header sits in the hero's
                least-scrimmed band — over a light cover photo a further /70
                knockdown lands ~42% white on light grey. The shadow does the
                contrast work; alpha only sets hierarchy. */}
            <p className="hero-text-shadow text-[10px] uppercase tracking-widest text-foreground/55">
              {album.album_type ?? "album"}
            </p>
            <h1 className="hero-text-shadow text-2xl sm:text-4xl font-light leading-tight line-clamp-2 sm:line-clamp-none sm:truncate">
              {album.name}
            </h1>
            <div className="hero-text-shadow text-sm text-foreground/85">
              {album.artists?.map((a, i) => (
                <span key={a.id}>
                  {i > 0 && ", "}
                  <button
                    onClick={() => {
                      hintArtist(a);
                      nav.navigate({ kind: "artist", id: a.id });
                    }}
                    onMouseEnter={() => warmArtist(a.id)}
                    className="hover:text-foreground hover:underline transition"
                  >
                    {a.name}
                  </button>
                </span>
              ))}
            </div>
            <div className="hero-text-shadow text-xs text-foreground/65 tabular-nums">
              {[
                year,
                plural(album.tracks?.total ?? tracks.length, "track"),
                fmtAlbumDuration(totalMs),
              ]
                .filter(Boolean)
                .join(" · ")}
            </div>
            <div className="mt-3 flex items-center gap-2">
              <button
                onClick={() => onPlayInContext(album.uri)}
                className="flex items-center gap-2 px-4 py-2 text-sm bg-primary hover:bg-primary/90 text-primary-foreground rounded-full transition"
              >
                {pendingPlayUri === album.uri ? (
                  <Loader2 size={14} className="animate-spin" />
                ) : (
                  <Play size={14} fill="currentColor" />
                )}
                Play
              </button>
            </div>
          </div>
        </header>

        {/* Same translucent panel as ArtistPage's Popular list — track text
          never sits directly on the hero backdrop. artistHero (not the album
          cover) so the frost lines up with the backdrop it echoes. */}
        <FrostPanel heroUrl={artistHero} className="p-2">
          <div className="flex flex-col gap-0.5">
            {tracks.length === 0 && loading && <SkeletonRows count={8} />}
            {tracks.map((t, i) => (
              <div
                key={t.id || t.uri}
                ref={
                  t.uri === (focusUri ?? currentTrackUri)
                    ? currentRowRef
                    : undefined
                }
              >
                <TrackRow
                  wrapTitle
                  track={sdkTrack(t)}
                  trackNumber={t.track_number || i + 1}
                  hideArtists={isSingleArtistAlbum(album, t)}
                  hideAlbum
                  isCurrent={currentTrackUri === t.uri}
                  isPlaying={
                    currentTrackUri === t.uri && !!isCurrentTrackPlaying
                  }
                  isPending={pendingPlayUri === t.uri}
                  onPlay={playInAlbum}
                  onTogglePlayback={onTogglePlayback}
                  onAddToQueue={onAddToQueue}
                  lazyOffscreen
                />
              </div>
            ))}
            {paging && (
              <p className="text-xs text-muted-foreground/80 text-center py-3">
                Loading…
              </p>
            )}
          </div>
        </FrostPanel>
      </div>
    </div>
  );
}

// Hide the artist sub-line on tracks where the artists exactly match the
// album's. Featuring/guest artists on a single track still show — useful
// signal for compilation-style albums.
function isSingleArtistAlbum(album: Album, track: Track): boolean {
  const albumIds = (album.artists ?? []).map((a) => a.id).sort();
  const trackIds = track.artists.map((a) => a.id).sort();
  if (albumIds.length !== trackIds.length) return false;
  return albumIds.every((id, i) => id === trackIds[i]);
}

// Album total length: "1h 23m" / "42m" / "0:48" forms. Mirrors Spotify's
// detail-page convention rather than fmtTime's m:ss (which gets unwieldy
// for hour-long releases).
function fmtAlbumDuration(ms: number): string {
  const total = Math.floor(ms / 1000);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m ${s.toString().padStart(2, "0")}s`;
  return `${s}s`;
}
