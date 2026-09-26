import type { ToastFn } from "../components/Toast";
import { useEffect, useRef, useState } from "react";
import { Search as SearchIcon, SearchX, X } from "lucide-react";
import * as backend from "../lib/backend";
import { EmptyState } from "../components/EmptyState";
import { AlbumCard, ArtistCard, Grid, PlaylistCard } from "../components/EntityCards";
import { SkeletonGrid, SkeletonRows } from "../components/Skeleton";
import { TrackRow } from "../components/TrackRow";
import { useToast } from "../components/Toast";
import { useContextMenu } from "../lib/contextMenu";
import { formatError } from "../lib/format";
import { hintAlbum, hintArtist, hintPlaylist } from "../lib/hints";
import { buildAlbumMenu } from "../lib/menus/album";
import { buildArtistMenu } from "../lib/menus/artist";
import { buildPlaylistMenu } from "../lib/menus/playlist";
import { useNav } from "../lib/nav";
import { usePlaylistOps } from "../lib/playlistOps";
import { ensureCurrentUserID, peekCurrentUserID } from "../lib/userContext";
import type { SearchKind, SearchResults } from "../types/spotify";

interface Props {
  // True when Search is the visible base view. The page stays mounted while
  // other tabs/detail routes are up (App toggles display), so we focus the
  // input on the visible -> true edge to make the tab type-ready immediately.
  visible?: boolean;
  // Query handed over from elsewhere (the Library filter's "Search the
  // catalog instead" escape hatch). The nonce distinguishes repeat hand-
  // offs of the same text; on change the query is applied wholesale.
  seed?: { q: string; n: number } | null;
  currentTrackUri?: string;
  isCurrentTrackPlaying?: boolean;
  pendingPlayUri?: string | null;
  onPlayTrack: (uri: string) => void;
  onTogglePlayback?: () => void;
  onAddToQueue: (uri: string) => void;
}

const KINDS: { kind: SearchKind; label: string }[] = [
  { kind: "track", label: "Tracks" },
  { kind: "album", label: "Albums" },
  { kind: "artist", label: "Artists" },
  { kind: "playlist", label: "Playlists" },
];

const DEBOUNCE_MS = 300;
const PAGE_SIZE = 20;

export function SearchPage({
  visible,
  seed,
  currentTrackUri,
  isCurrentTrackPlaying,
  pendingPlayUri,
  onPlayTrack,
  onTogglePlayback,
  onAddToQueue,
}: Props) {
  const [query, setQuery] = useState("");
  // Drives the clear ×: visible while the field is focused or has text.
  const [focused, setFocused] = useState(false);
  const [activeKind, setActiveKind] = useState<SearchKind>("track");
  const [results, setResults] = useState<SearchResults | null>(null);
  const [loading, setLoading] = useState(false);
  const reqIdRef = useRef(0);
  const inputRef = useRef<HTMLInputElement>(null);
  const toast = useToast();

  // Focus the input whenever Search becomes the visible view (initial mount
  // and every return to the tab). autoFocus alone can't do this: the page is
  // never unmounted, so it would only fire once — and on a display:none
  // element at that. rAF defers the focus to after the display flip paints.
  useEffect(() => {
    if (!visible) return;
    const raf = requestAnimationFrame(() => inputRef.current?.focus());
    return () => cancelAnimationFrame(raf);
  }, [visible]);

  // Apply a handed-over query (Library filter escape hatch). Keyed on the
  // nonce so handing over the same text twice still re-applies.
  useEffect(() => {
    if (seed) setQuery(seed.q);
  }, [seed]);

  useEffect(() => {
    if (query.trim().length < 2) {
      setResults(null);
      setLoading(false);
      return;
    }

    const id = ++reqIdRef.current;
    const timer = window.setTimeout(async () => {
      setLoading(true);
      try {
        const r = await backend.Search(
          query.trim(),
          KINDS.map((k) => k.kind),
          PAGE_SIZE,
          0,
        );
        if (id === reqIdRef.current) setResults(r);
      } catch (e) {
        if (id === reqIdRef.current) {
          toast.push(formatError(e));
        }
      } finally {
        if (id === reqIdRef.current) setLoading(false);
      }
    }, DEBOUNCE_MS);

    return () => window.clearTimeout(timer);
  }, [query, toast]);

  const trimmed = query.trim();
  const showInitialSkeleton = trimmed.length >= 2 && loading && !results;

  return (
    <div className="px-6 py-6">
      {/* Frosted and pinned, like Library's header (aria.fm-reop). Without
          the surface the title floats on bare photograph, which is the thing
          Kaylin rejected on Library; and data-primary-header is what
          PrimaryHeaderGutter tracks, so the frost carries across the
          scrollbar gutter here too instead of stopping short of it. */}
      <header
        data-primary-header
        className="sticky top-0 z-10 -mx-6 -mt-6 mb-4 bg-background/70 backdrop-blur-md px-6 pt-5 pb-3"
      >
        <h1 className="text-xl font-light mb-3">Search</h1>
        {/* Full-bleed input — spans the content column edge to edge. */}
        <div className="relative">
          <SearchIcon
            size={16}
            className="absolute left-3 top-1/2 -translate-y-1/2 text-muted-foreground/80"
          />
          <input
            ref={inputRef}
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onFocus={() => setFocused(true)}
            onBlur={() => setFocused(false)}
            placeholder="Artists, albums, tracks, playlists…"
            className="w-full pl-9 pr-9 py-2 bg-card border border-border rounded text-sm placeholder:text-muted-foreground/60 focus:border-muted-foreground/40"
          />
          {/* Clear × — same affordance as the Library filter and palette,
              but surfaced on focus too (not only when text exists).
              onMouseDown preventDefault: the button must not blur the input,
              or it unmounts before its own click lands. */}
          {(focused || query) && (
            <button
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => {
                setQuery("");
                inputRef.current?.focus();
              }}
              aria-label="Clear search"
              className="absolute right-2 top-1/2 -translate-y-1/2 p-1 text-muted-foreground hover:text-foreground"
            >
              <X size={14} />
            </button>
          )}
        </div>

        <nav className="flex items-center gap-1 mt-4">
          {KINDS.map(({ kind, label }) => (
            <button
              key={kind}
              onClick={() => setActiveKind(kind)}
              className={`px-3 py-1 text-xs uppercase tracking-widest rounded transition ${
                activeKind === kind
                  ? "bg-secondary text-foreground"
                  : "text-muted-foreground/80 hover:text-foreground/90"
              }`}
            >
              {label}
            </button>
          ))}
        </nav>
      </header>

      {!trimmed && (
        <EmptyState
          icon={<SearchIcon size={40} strokeWidth={1.25} />}
          title="Search Spotify"
          hint="Find tracks, albums, artists, or playlists. Results update as you type."
        />
      )}

      {showInitialSkeleton &&
        (activeKind === "track" ? (
          <SkeletonRows count={6} />
        ) : (
          <SkeletonGrid count={10} rounded={activeKind === "artist"} />
        ))}

      {results && !showInitialSkeleton && (
        <SearchTab
          kind={activeKind}
          query={trimmed}
          results={results}
          currentTrackUri={currentTrackUri}
          isCurrentTrackPlaying={isCurrentTrackPlaying}
          pendingPlayUri={pendingPlayUri}
          onPlayTrack={onPlayTrack}
          onTogglePlayback={onTogglePlayback}
          onAddToQueue={onAddToQueue}
        />
      )}
    </div>
  );
}

function SearchTab({
  kind,
  query,
  results,
  currentTrackUri,
  isCurrentTrackPlaying,
  pendingPlayUri,
  onPlayTrack,
  onTogglePlayback,
  onAddToQueue,
}: {
  kind: SearchKind;
  query: string;
  results: SearchResults;
  currentTrackUri?: string;
  isCurrentTrackPlaying?: boolean;
  pendingPlayUri?: string | null;
  onPlayTrack: (uri: string) => void;
  onTogglePlayback?: () => void;
  onAddToQueue: (uri: string) => void;
}) {
  const nav = useNav();
  const ctxMenu = useContextMenu();
  const toast = useToast();
  const playlistOps = usePlaylistOps();
  const navArtist = (id: string) => nav.navigate({ kind: "artist", id });
  const pushToast: ToastFn = (msg, k, icon) => {
    toast.push(msg, k, icon);
  };

  if (kind === "track") {
    const tracks = results.tracks?.items ?? [];
    if (tracks.length === 0) return <NoResults kind="tracks" query={query} />;
    return (
      <div className="flex flex-col gap-0.5">
        {tracks.map((t) => (
          <TrackRow
            key={t.id || t.uri}
            track={t}
            isCurrent={currentTrackUri === t.uri}
            isPlaying={currentTrackUri === t.uri && !!isCurrentTrackPlaying}
            isPending={pendingPlayUri === t.uri}
            onTogglePlayback={onTogglePlayback}
            onPlay={onPlayTrack}
            onAddToQueue={onAddToQueue}
            lazyOffscreen
          />
        ))}
      </div>
    );
  }

  if (kind === "album") {
    const items = results.albums?.items ?? [];
    if (items.length === 0) return <NoResults kind="albums" query={query} />;
    return (
      <Grid>
        {items.map((a) => (
          <AlbumCard
            key={a.id}
            album={a}
            onClick={() => {
              hintAlbum(a);
              nav.navigate({ kind: "album", id: a.id });
            }}
            onContextMenu={(e) =>
              ctxMenu.open(e, () =>
                buildAlbumMenu(a, {
                  navArtist,
                  navRadio: (seed) => nav.navigate({ kind: "station", seed }),
                  toast: pushToast,
                }),
              )
            }
          />
        ))}
      </Grid>
    );
  }

  if (kind === "artist") {
    const items = results.artists?.items ?? [];
    if (items.length === 0) return <NoResults kind="artists" query={query} />;
    return (
      <Grid>
        {items.map((a) => (
          <ArtistCard
            key={a.id}
            artist={a}
            onClick={() => {
              hintArtist(a);
              nav.navigate({ kind: "artist", id: a.id });
            }}
            onContextMenu={(e) =>
              ctxMenu.open(e, () =>
                buildArtistMenu(a, {
                  navRadio: (seed) => nav.navigate({ kind: "station", seed }),
                  toast: pushToast,
                }),
              )
            }
          />
        ))}
      </Grid>
    );
  }

  const items = results.playlists?.items ?? [];
  if (items.length === 0) return <NoResults kind="playlists" query={query} />;
  return (
    <Grid>
      {items.map((p) => (
        <PlaylistCard
          key={p.id}
          playlist={p}
          onClick={() => {
            hintPlaylist(p);
            nav.navigate({ kind: "playlist", id: p.id });
          }}
          onContextMenu={(e) => {
            ensureCurrentUserID();
            ctxMenu.open(e, () =>
              buildPlaylistMenu(p, {
                currentUserID: peekCurrentUserID(),
                navRadio: (seed) => nav.navigate({ kind: "station", seed }),
                toast: pushToast,
                onEdit: playlistOps.editPlaylist,
                onDelete: playlistOps.deletePlaylist,
              }),
            );
          }}
        />
      ))}
    </Grid>
  );
}

function NoResults({ kind, query }: { kind: string; query: string }) {
  return (
    <EmptyState
      icon={<SearchX size={40} strokeWidth={1.25} />}
      title={`No ${kind} for “${query}”`}
      hint="Try a different spelling, or switch tabs to look in another category."
    />
  );
}
