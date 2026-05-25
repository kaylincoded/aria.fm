import { useEffect, useRef, useState } from "react";
import { Disc3, Search as SearchIcon, SearchX } from "lucide-react";
import * as backend from "../lib/backend";
import { EmptyState } from "../components/EmptyState";
import { SkeletonGrid, SkeletonRows } from "../components/Skeleton";
import { TrackRow } from "../components/TrackRow";
import { useToast } from "../components/Toast";
import { useContextMenu } from "../lib/contextMenu";
import { formatError } from "../lib/format";
import { hintAlbum, hintArtist, hintPlaylist } from "../lib/hints";
import { useTrackArt } from "../lib/imageCache";
import { buildAlbumMenu } from "../lib/menus/album";
import { buildArtistMenu } from "../lib/menus/artist";
import { buildPlaylistMenu } from "../lib/menus/playlist";
import { useNav } from "../lib/nav";
import { usePlaylistOps } from "../lib/playlistOps";
import { ensureCurrentUserID, peekCurrentUserID } from "../lib/userContext";
import type {
  Album,
  Artist,
  Playlist,
  SearchKind,
  SearchResults,
} from "../types/spotify";

interface Props {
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
  currentTrackUri,
  isCurrentTrackPlaying,
  pendingPlayUri,
  onPlayTrack,
  onTogglePlayback,
  onAddToQueue,
}: Props) {
  const [query, setQuery] = useState("");
  const [activeKind, setActiveKind] = useState<SearchKind>("track");
  const [results, setResults] = useState<SearchResults | null>(null);
  const [loading, setLoading] = useState(false);
  const reqIdRef = useRef(0);
  const toast = useToast();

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
      <header className="mb-6">
        <h1 className="text-2xl font-light mb-4">Search</h1>
        <div className="relative max-w-xl">
          <SearchIcon
            size={16}
            className="absolute left-3 top-1/2 -translate-y-1/2 text-muted-foreground/80"
          />
          <input
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Artists, albums, tracks, playlists…"
            autoFocus
            className="w-full pl-9 pr-3 py-2 bg-card border border-border rounded text-sm placeholder:text-muted-foreground/60 focus:border-muted-foreground/40"
          />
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
  const pushToast = (msg: string, k?: "info" | "error") => toast.push(msg, k);

  if (kind === "track") {
    const tracks = results.tracks?.items ?? [];
    if (tracks.length === 0) return <NoResults kind="tracks" query={query} />;
    return (
      <div className="flex flex-col gap-0.5">
        {tracks.map((t, i) => (
          <TrackRow
            key={`${t.uri}-${i}`}
            track={t}
            isCurrent={currentTrackUri === t.uri}
            isPlaying={currentTrackUri === t.uri && !!isCurrentTrackPlaying}
            isPending={pendingPlayUri === t.uri}
            onTogglePlayback={onTogglePlayback}
            onPlay={onPlayTrack}
            onAddToQueue={onAddToQueue}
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
                buildAlbumMenu(a, { navArtist, toast: pushToast }),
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
              ctxMenu.open(e, () => buildArtistMenu(a, { toast: pushToast }))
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

function Grid({ children }: { children: React.ReactNode }) {
  return (
    <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 gap-4">
      {children}
    </div>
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

function AlbumCard({
  album,
  onClick,
  onContextMenu,
}: {
  album: Album;
  onClick: () => void;
  onContextMenu?: (e: React.MouseEvent) => void;
}) {
  const coverURL = album.images?.[0]?.url;
  const cover = useTrackArt(coverURL);
  const year = album.release_date?.slice(0, 4);
  return (
    <button onClick={onClick} onContextMenu={onContextMenu} className="group text-left">
      <div className="aspect-square bg-secondary rounded overflow-hidden shadow-lg flex items-center justify-center">
        {cover ? (
          <img
            src={cover}
            alt={album.name}
            className="w-full h-full object-cover group-hover:scale-105 transition"
          />
        ) : (
          <Disc3 size={28} className="text-muted-foreground/40" strokeWidth={1.25} />
        )}
      </div>
      <div className="truncate text-sm mt-2 text-foreground">{album.name}</div>
      <div className="truncate text-xs text-muted-foreground/80">
        {album.artists?.map((a) => a.name).join(", ") || "—"}
        {year ? ` · ${year}` : ""}
      </div>
    </button>
  );
}

function ArtistCard({
  artist,
  onClick,
  onContextMenu,
}: {
  artist: Artist;
  onClick: () => void;
  onContextMenu?: (e: React.MouseEvent) => void;
}) {
  const coverURL = artist.images?.[0]?.url;
  const cover = useTrackArt(coverURL);
  return (
    <button onClick={onClick} onContextMenu={onContextMenu} className="group text-left">
      <div className="aspect-square bg-secondary rounded-full overflow-hidden shadow-lg">
        {cover && (
          <img
            src={cover}
            alt={artist.name}
            className="w-full h-full object-cover group-hover:scale-105 transition"
          />
        )}
      </div>
      <div className="truncate text-sm mt-2 text-center text-foreground">{artist.name}</div>
      <div className="truncate text-xs text-center text-muted-foreground/80">Artist</div>
    </button>
  );
}

function PlaylistCard({
  playlist,
  onClick,
  onContextMenu,
}: {
  playlist: Playlist;
  onClick: () => void;
  onContextMenu?: (e: React.MouseEvent) => void;
}) {
  const coverURL = playlist.images?.[0]?.url;
  const cover = useTrackArt(coverURL);
  return (
    <button onClick={onClick} onContextMenu={onContextMenu} className="group text-left">
      <div className="aspect-square bg-secondary rounded overflow-hidden shadow-lg">
        {cover && (
          <img
            src={cover}
            alt={playlist.name}
            className="w-full h-full object-cover group-hover:scale-105 transition"
          />
        )}
      </div>
      <div className="truncate text-sm mt-2 text-foreground">{playlist.name}</div>
      <div className="truncate text-xs text-muted-foreground/80">
        by {playlist.owner.display_name || playlist.owner.id}
      </div>
    </button>
  );
}
