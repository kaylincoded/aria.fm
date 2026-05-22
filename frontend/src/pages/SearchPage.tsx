import { useEffect, useRef, useState } from "react";
import { Search as SearchIcon } from "lucide-react";
import * as backend from "../lib/backend";
import { TrackRow } from "../components/TrackRow";
import { useTrackArt } from "../lib/imageCache";
import type {
  Album,
  Artist,
  Playlist,
  SearchKind,
  SearchResults,
} from "../types/spotify";

interface Props {
  currentTrackUri?: string;
  onPlayTrack: (uri: string) => void;
  onPlayContext: (uri: string) => void;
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
  onPlayTrack,
  onPlayContext,
  onAddToQueue,
}: Props) {
  const [query, setQuery] = useState("");
  const [activeKind, setActiveKind] = useState<SearchKind>("track");
  const [results, setResults] = useState<SearchResults | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const reqIdRef = useRef(0);

  useEffect(() => {
    if (query.trim().length < 2) {
      setResults(null);
      setError(null);
      setLoading(false);
      return;
    }

    const id = ++reqIdRef.current;
    const timer = window.setTimeout(async () => {
      setLoading(true);
      setError(null);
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
          setError(e instanceof Error ? e.message : String(e));
        }
      } finally {
        if (id === reqIdRef.current) setLoading(false);
      }
    }, DEBOUNCE_MS);

    return () => window.clearTimeout(timer);
  }, [query]);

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

      {error && (
        <div className="mb-4 px-3 py-2 text-xs text-destructive bg-destructive/15 border border-destructive/30 rounded">
          {error}
        </div>
      )}

      {!query.trim() && (
        <p className="text-sm text-muted-foreground/60 italic">
          Start typing to search your Spotify catalog.
        </p>
      )}

      {loading && (
        <p className="text-xs text-muted-foreground/80">Searching…</p>
      )}

      {results && !loading && (
        <SearchTab
          kind={activeKind}
          results={results}
          currentTrackUri={currentTrackUri}
          onPlayTrack={onPlayTrack}
          onPlayContext={onPlayContext}
          onAddToQueue={onAddToQueue}
        />
      )}
    </div>
  );
}

function SearchTab({
  kind,
  results,
  currentTrackUri,
  onPlayTrack,
  onPlayContext,
  onAddToQueue,
}: {
  kind: SearchKind;
  results: SearchResults;
  currentTrackUri?: string;
  onPlayTrack: (uri: string) => void;
  onPlayContext: (uri: string) => void;
  onAddToQueue: (uri: string) => void;
}) {
  if (kind === "track") {
    const tracks = results.tracks?.items ?? [];
    if (tracks.length === 0) return <Empty />;
    return (
      <div className="flex flex-col gap-0.5">
        {tracks.map((t, i) => (
          <TrackRow
            key={`${t.uri}-${i}`}
            track={t}
            isPlaying={currentTrackUri === t.uri}
            onPlay={onPlayTrack}
            onAddToQueue={onAddToQueue}
          />
        ))}
      </div>
    );
  }

  if (kind === "album") {
    const items = results.albums?.items ?? [];
    if (items.length === 0) return <Empty />;
    return (
      <Grid>
        {items.map((a) => (
          <AlbumCard key={a.id} album={a} onClick={() => onPlayContext(a.uri)} />
        ))}
      </Grid>
    );
  }

  if (kind === "artist") {
    const items = results.artists?.items ?? [];
    if (items.length === 0) return <Empty />;
    return (
      <Grid>
        {items.map((a) => (
          <ArtistCard key={a.id} artist={a} onClick={() => onPlayContext(a.uri)} />
        ))}
      </Grid>
    );
  }

  const items = results.playlists?.items ?? [];
  if (items.length === 0) return <Empty />;
  return (
    <Grid>
      {items.map((p) => (
        <PlaylistCard key={p.id} playlist={p} onClick={() => onPlayContext(p.uri)} />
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

function Empty() {
  return <p className="text-sm text-muted-foreground/60 italic">No results.</p>;
}

function AlbumCard({ album, onClick }: { album: Album; onClick: () => void }) {
  const coverURL = album.images?.[0]?.url;
  const cover = useTrackArt(coverURL);
  const year = album.release_date?.slice(0, 4);
  return (
    <button onClick={onClick} className="group text-left">
      <div className="aspect-square bg-secondary rounded overflow-hidden shadow-lg">
        {cover && (
          <img
            src={cover}
            alt={album.name}
            className="w-full h-full object-cover group-hover:scale-105 transition"
          />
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

function ArtistCard({ artist, onClick }: { artist: Artist; onClick: () => void }) {
  const coverURL = artist.images?.[0]?.url;
  const cover = useTrackArt(coverURL);
  return (
    <button onClick={onClick} className="group text-left">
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
}: {
  playlist: Playlist;
  onClick: () => void;
}) {
  const coverURL = playlist.images?.[0]?.url;
  const cover = useTrackArt(coverURL);
  return (
    <button onClick={onClick} className="group text-left">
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
