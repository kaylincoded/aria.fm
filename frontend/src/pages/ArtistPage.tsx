import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { Loader2, Play } from "lucide-react";
import * as backend from "../lib/backend";
import {
  getArtistCached,
  peekArtist,
  warmAlbum,
  warmArtist,
} from "../lib/entityCache";
import { formatError } from "../lib/format";
import { hintAlbum, hintArtist, peekArtistHint } from "../lib/hints";
import { useContextMenu } from "../lib/contextMenu";
import { buildArtistMenu } from "../lib/menus/artist";
import { useNav } from "../lib/nav";
import {
  prefetchAlbumCovers,
  prefetchArtistImages,
  useTrackArt,
} from "../lib/imageCache";
import { EmptyState } from "../components/EmptyState";
import { FrostPanel } from "../components/FrostPanel";
import { useRegisterHeroBackdrop } from "../components/HeroBackdrop";
import { SkeletonRows } from "../components/Skeleton";
import { TrackRow } from "../components/TrackRow";
import { useToast } from "../components/Toast";
import type { Album, Artist, Track } from "../types/spotify";

interface Props {
  id: string;
  // Route key, used to register this page's hero with the shared backdrop.
  heroKey: string;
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
  // Session lifecycle, so pathfinder-backed sections (related artists,
  // monthly listeners) can retry once the session connects instead of
  // staying silently absent when the page loaded during the launch window.
  sessionState: string;
}

const ALBUM_PAGE_SIZE = 50;
const TOP_TRACKS_VISIBLE = 5;

export function ArtistPage({
  id,
  heroKey,
  currentTrackUri,
  isCurrentTrackPlaying,
  pendingPlayUri,
  onPlayTrackList,
  onPlayInContext,
  onTogglePlayback,
  onAddToQueue,
  sessionState,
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
  const [related, setRelated] = useState<Artist[]>([]);
  // Set when the related fetch rejected (no session yet) — the signal to
  // retry it on the session:connected transition below.
  const [relatedFailed, setRelatedFailed] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [showAllTopTracks, setShowAllTopTracks] = useState(false);
  const [monthlyListeners, setMonthlyListeners] = useState<number | null>(null);

  // Load the four independent surfaces, each committing as soon as it
  // lands — the cached ones (artist from the entity LRU, related from
  // SQLite) must not wait on the always-uncached top-tracks/albums round
  // trips, and on cold navs the REST results must not wait on the slower
  // pathfinder flight behind GetArtistRelated. Loading and error track
  // the artist fetch alone: the header is enough to confirm the route
  // landed, and each section below renders only once its data arrives.
  // Related artists are fail-soft all the way down (GetArtistRelated
  // never rejects; the extra catch covers transport errors): empty just
  // means the "Fans also like" section doesn't render.
  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setTopTracks([]);
    setAlbums([]);
    setRelated([]);
    setRelatedFailed(false);
    setError(null);

    getArtistCached(id)
      .then((a) => {
        if (!cancelled) setArtist(a);
      })
      .catch((e: unknown) => {
        if (!cancelled) setError(formatError(e));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });

    backend
      .GetArtistTopTracks(id)
      .catch((e) => {
        toast.push(formatError(e, "Top tracks"));
        return [] as Track[];
      })
      .then((tracks) => {
        if (!cancelled) setTopTracks(tracks);
      });

    backend
      .GetArtistAlbums(id, "album,single,compilation", ALBUM_PAGE_SIZE, 0)
      .catch((e) => {
        toast.push(formatError(e, "Albums"));
        return { items: [] as Album[], limit: 0, offset: 0, total: 0 };
      })
      .then((albumsPage) => {
        if (!cancelled) setAlbums(dedupeAlbums(albumsPage.items));
      });

    backend
      .GetArtistRelated(id)
      .catch(() => {
        // Rejection means "no session yet" (Go fail-softs everything
        // else) — remember it so the connected transition retries.
        if (!cancelled) setRelatedFailed(true);
        return [] as Artist[];
      })
      .then((rel) => {
        if (!cancelled) setRelated(rel);
      });

    return () => {
      cancelled = true;
    };
  }, [id, toast]);

  // Monthly listeners come from the pathfinder GraphQL (needs a live
  // librespot session). On failure — no session, or a rotated query hash —
  // we silently keep the follower-count fallback. Reset per-artist so a
  // stale value never bleeds across navigation.
  useEffect(() => {
    setMonthlyListeners(null);
    let cancelled = false;
    backend
      .GetArtistMonthlyListeners(id)
      .then((n) => {
        if (!cancelled && n > 0) setMonthlyListeners(n);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [id]);

  // Pathfinder-backed data needs a live librespot session; a page visited
  // in the launch window (or during a reconnect) came up without one.
  // Refetch related + listeners on the session's transition to connected —
  // the same recovery pattern LibraryPage uses for its initial load. Refs
  // keep the transition effect from re-running on unrelated state commits.
  const relatedFailedRef = useRef(relatedFailed);
  relatedFailedRef.current = relatedFailed;
  const monthlyListenersRef = useRef(monthlyListeners);
  monthlyListenersRef.current = monthlyListeners;
  const prevSessionRef = useRef(sessionState);
  useEffect(() => {
    const prev = prevSessionRef.current;
    prevSessionRef.current = sessionState;
    if (sessionState !== "connected" || prev === "connected") return;
    let cancelled = false;
    if (relatedFailedRef.current) {
      backend
        .GetArtistRelated(id)
        .then((rel) => {
          if (cancelled) return;
          setRelated(rel);
          setRelatedFailed(false);
        })
        .catch(() => {});
    }
    if (monthlyListenersRef.current === null) {
      backend
        .GetArtistMonthlyListeners(id)
        .then((n) => {
          if (!cancelled && n > 0) setMonthlyListeners(n);
        })
        .catch(() => {});
    }
    return () => {
      cancelled = true;
    };
  }, [sessionState, id]);

  // Feed this artist's photo to the shared backdrop behind the detail stack
  // (rendered once by PageStack, not per page — see HeroBackdrop.tsx). Kept
  // above the early returns so the hook order is stable across load states.
  useRegisterHeroBackdrop(heroKey, artist?.images?.[0]?.url);

  // These hooks MUST run unconditionally — above the early returns below — so
  // the hook order is identical whether the artist has loaded or not. A cold
  // navigation (e.g. from the command palette) mounts this page with
  // artist=null first, then re-renders once the fetch resolves; if the hooks
  // sat after the `if (!artist) return`, that transition would change the hook
  // count and crash the render (Rules of Hooks).
  //
  // Memoized so a playback tick re-render doesn't allocate new arrays — which
  // would re-render the memoized top-track TrackRows for no reason.
  const topTracksToShow = useMemo(
    () =>
      showAllTopTracks ? topTracks : topTracks.slice(0, TOP_TRACKS_VISIBLE),
    [showAllTopTracks, topTracks],
  );
  const topTrackUris = useMemo(() => topTracks.map((t) => t.uri), [topTracks]);
  // Stable per-artist top-track play handler for the memoized TrackRows.
  const playTopTrack = useCallback(
    (uri: string) => onPlayTrackList(topTrackUris, uri),
    [onPlayTrackList, topTrackUris],
  );

  if (!artist) {
    if (loading) {
      // Mirror the loaded header (label / big name / sub-line) over the
      // backdrop — NOT an opaque gray hero slab, which has no counterpart in
      // the real layout and flashed as a grey block on cold navs (aria.fm-d7z).
      return (
        <div>
          <div className="px-6 pt-11 pb-5">
            <div className="h-2.5 w-14 bg-secondary/50 rounded animate-pulse" />
            <div className="h-11 w-64 bg-secondary/50 rounded animate-pulse mt-2" />
            <div className="h-3 w-40 bg-secondary/40 rounded animate-pulse mt-3" />
          </div>
          <div className="px-6 py-6">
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

  const groups = groupAlbums(albums);
  const playTopTracks = () => {
    if (topTrackUris.length === 0) return;
    onPlayTrackList(topTrackUris);
  };

  return (
    <div className="relative">
      <header
        // Content-sized with matching top/bottom padding so the gap above
        // the title equals the gap below it (pb-5 here + the content's pt-6
        // below ≈ pt-11). Not a fixed-height band, so long/two-line artist
        // names stay balanced too.
        className="relative px-6 pt-11 pb-5"
        onContextMenu={(e) => {
          if (!artist) return;
          ctxMenu.open(e, () =>
            buildArtistMenu(artist, {
              toast: (msg, kind) => toast.push(msg, kind),
            }),
          );
        }}
      >
        {/* hero-text-shadow inherits to the whole title block — the header
            sits on the least-scrimmed part of the hero, where light photos
            otherwise swallow the light text. */}
        <div className="hero-text-shadow">
          <p className="text-[10px] uppercase tracking-widest text-muted-foreground/80">
            artist
          </p>
          <h1 className="text-6xl font-light leading-tight tracking-tight mt-1">
            {artist.name}
          </h1>
          {/* Monthly listeners only — never followers. The line is always
              rendered (so the title block doesn't shift when data lands) but
              stays `invisible` until the listener count resolves, so we never
              flash a follower count or a "0" before the real value arrives.
              Monthly listeners come from the pathfinder query, which needs a
              live session; if it never resolves the line just stays blank. */}
          <p
            className={`text-xs mt-2 tabular-nums ${
              monthlyListeners != null
                ? "text-muted-foreground/80"
                : "invisible"
            }`}
          >
            {fmtFollowers(monthlyListeners ?? 0)} monthly listeners
            {artist.genres && artist.genres.length > 0 && (
              <> · {artist.genres.slice(0, 3).join(", ")}</>
            )}
          </p>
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
            <FrostPanel heroUrl={artist.images?.[0]?.url} className="p-2">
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
            </FrostPanel>
            {topTracks.length > TOP_TRACKS_VISIBLE && (
              // Outline sibling of the Play pill above — a control that
              // looks like one, not bare text (aria.fm-6al). Filled like the
              // track panel so the border doesn't vanish when scroll carries
              // it into the bright zone of the hero backdrop.
              <button
                onClick={() => setShowAllTopTracks((v) => !v)}
                className="mt-3 px-4 py-1.5 text-xs rounded-full border border-border bg-card/25 text-muted-foreground hover:text-foreground hover:border-muted-foreground/60 transition"
              >
                {showAllTopTracks
                  ? "Show less"
                  : `Show all ${topTracks.length}`}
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
        {/* Discovery trailhead — deliberately the LAST section (the "where
            next?" beat lands after the catalog). Keyed by artist id so the
            Show all/less state resets on navigation between artists. Spec:
            docs/planning-artifacts/ux-designs/ux-aria-fm-2026-07-07/. */}
        <RelatedArtistsSection
          key={id}
          artists={related}
          onOpen={(a) => {
            hintArtist(a);
            nav.navigate({ kind: "artist", id: a.id });
          }}
          onMenu={(e, a) =>
            ctxMenu.open(e, () =>
              buildArtistMenu(a, {
                toast: (msg, kind) => toast.push(msg, kind),
              }),
            )
          }
        />
      </div>
    </div>
  );
}

// Tailwind's sm/md/lg breakpoints mirrored in JS so "Fans also like" can
// render complete rows only (visible count = rows × columns — never a
// ragged final row at any width). Widest query first; fall through to the
// 2-column base.
const GRID_BREAKPOINTS: Array<[query: string, cols: number]> = [
  ["(min-width: 1024px)", 5],
  ["(min-width: 768px)", 4],
  ["(min-width: 640px)", 3],
];

function subscribeGridColumns(cb: () => void): () => void {
  const mqls = GRID_BREAKPOINTS.map(([q]) => window.matchMedia(q));
  for (const m of mqls) m.addEventListener("change", cb);
  return () => {
    for (const m of mqls) m.removeEventListener("change", cb);
  };
}

function gridColumnsSnapshot(): number {
  for (const [q, cols] of GRID_BREAKPOINTS) {
    if (window.matchMedia(q).matches) return cols;
  }
  return 2;
}

function useGridColumns(): number {
  return useSyncExternalStore(subscribeGridColumns, gridColumnsSnapshot);
}

// "Fans also like" — the related-artists discovery section. Behavior per
// EXPERIENCE.md: collapsed = exactly two complete rows; Show all reveals
// up to four; fail-soft (renders nothing when the list is empty).
function RelatedArtistsSection({
  artists,
  onOpen,
  onMenu,
}: {
  artists: Artist[];
  onOpen: (artist: Artist) => void;
  onMenu: (e: React.MouseEvent, artist: Artist) => void;
}) {
  const [showAll, setShowAll] = useState(false);
  const cols = useGridColumns();
  if (artists.length === 0) return null;

  const collapsedCount = cols * 2;
  const visible = artists.slice(0, showAll ? cols * 4 : collapsedCount);

  return (
    <section>
      <div className="flex items-center justify-between mb-4">
        <h2 className="text-lg font-light">Fans also like</h2>
        {artists.length > collapsedCount && (
          <button
            onClick={() => setShowAll((v) => !v)}
            className="px-4 py-1.5 text-xs rounded-full border border-border bg-card/25 text-muted-foreground hover:text-foreground hover:border-muted-foreground/60 transition"
          >
            {showAll ? "Show less" : "Show all"}
          </button>
        )}
      </div>
      <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 gap-4">
        {visible.map((a) => (
          <RelatedArtistCard
            key={a.id}
            artist={a}
            onOpen={() => onOpen(a)}
            onMenu={(e) => onMenu(e, a)}
          />
        ))}
      </div>
    </section>
  );
}

function RelatedArtistCard({
  artist,
  onOpen,
  onMenu,
}: {
  artist: Artist;
  onOpen: () => void;
  onMenu: (e: React.MouseEvent) => void;
}) {
  // images[1] is the medium avatar (the backend sorts pathfinder sources
  // largest-first to match the Web API convention); [0] is the hero.
  const cover = useTrackArt(artist.images?.[1]?.url ?? artist.images?.[0]?.url);
  return (
    <button
      onClick={onOpen}
      onContextMenu={onMenu}
      // Warm the entity + hero image during hover so the destination
      // artist page paints instantly (same trick as AlbumCard).
      onMouseEnter={() => {
        warmArtist(artist.id);
        prefetchArtistImages(artist);
      }}
      // min-w-0: grid items default to min-width:auto, so one long name
      // would widen its column and enlarge only that avatar. This keeps
      // every circle identical and lets names truncate.
      // Hover is wash + shadow only — deliberately NO lift/scale
      // (DESIGN.md: restraint on the hot path).
      className="group block w-full min-w-0 p-2 rounded-xl hover:bg-secondary/40 transition text-center"
    >
      <div className="aspect-square rounded-full overflow-hidden bg-secondary shadow-lg group-hover:shadow-xl transition-shadow">
        {/* alt stays empty: the name below is the button's accessible
            label, so the artist is announced exactly once. */}
        {cover && (
          <img src={cover} alt="" className="w-full h-full object-cover" />
        )}
      </div>
      <div className="truncate text-sm mt-3 group-hover:underline">
        {artist.name}
      </div>
    </button>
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
  // Warm the entity + high-res hero during hover (same trick as
  // RelatedArtistCard) so clicking the card lands on AlbumPage with the
  // hero already in cache. Hover-gated, NOT on mount: a 50-card grid
  // firing 640px fetches + main-thread palette extractions per card
  // starved the visible thumbnails on cold navs.
  return (
    <div
      onClick={onClick}
      onMouseEnter={() => {
        warmAlbum(album.id);
        prefetchAlbumCovers(album);
      }}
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
  return [...byName.values()].sort((a, b) =>
    (b.release_date ?? "").localeCompare(a.release_date ?? ""),
  );
}

function fmtFollowers(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`;
  return n.toLocaleString();
}
