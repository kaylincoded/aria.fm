import { useEffect, useRef, useState } from "react";
import { Command } from "cmdk";
import {
  Disc3,
  Library,
  ListMusic,
  ListPlus,
  LogOut,
  Pause,
  Play,
  Search as SearchIcon,
  Settings,
  Shuffle,
  User,
} from "lucide-react";
import * as backend from "../lib/backend";
import { useTrackArt } from "../lib/imageCache";
import { formatError } from "../lib/format";
import { useToast } from "./Toast";
import type { Route } from "../types/ui";
import type { SearchResults } from "../types/spotify";

// Global command palette (Ctrl/⌘+K). A speed surface distinct from the Search
// page: from any view, type and Enter to play a track in place or jump to an
// album/artist, plus a Commands group for navigation/playback actions. Server
// results come from the same backend.Search the Search page uses; we set
// shouldFilter={false} and render exactly what we want (server-filtered
// results + locally-filtered commands).

interface Props {
  open: boolean;
  onClose: () => void;
  isPlaying: boolean;
  onPlayTrack: (uri: string) => void;
  onQueueTrack: (uri: string) => void;
  onNavigate: (r: Route) => void;
  onGoPrimary: (kind: "library" | "search") => void;
  onTogglePlayback: () => void;
  onShuffle: () => void;
  onOpenQueue: () => void;
  onOpenPreferences: () => void;
  onSignOut: () => void;
}

const DEBOUNCE_MS = 180;
const PER_KIND = 5;

// Small art thumb — useTrackArt is a hook, so each result row gets its own.
function Thumb({ url, rounded }: { url?: string; rounded?: string }) {
  const src = useTrackArt(url);
  return (
    <div
      className={`h-8 w-8 flex-shrink-0 overflow-hidden bg-secondary ${rounded ?? "rounded-sm"}`}
    >
      {src && <img src={src} alt="" className="h-full w-full object-cover" />}
    </div>
  );
}

export function CommandPalette({
  open,
  onClose,
  isPlaying,
  onPlayTrack,
  onQueueTrack,
  onNavigate,
  onGoPrimary,
  onTogglePlayback,
  onShuffle,
  onOpenQueue,
  onOpenPreferences,
  onSignOut,
}: Props) {
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<SearchResults | null>(null);
  const [loading, setLoading] = useState(false);
  const reqIdRef = useRef(0);
  const toast = useToast();

  // Fresh query each time the palette opens.
  useEffect(() => {
    if (open) {
      setQuery("");
      setResults(null);
      setLoading(false);
    }
  }, [open]);

  // Debounced server search, mirroring SearchPage's req-id guard so a stale
  // response can't clobber a newer one.
  useEffect(() => {
    if (!open) return;
    const q = query.trim();
    if (q.length < 2) {
      setResults(null);
      setLoading(false);
      return;
    }
    const id = ++reqIdRef.current;
    setLoading(true);
    const timer = window.setTimeout(async () => {
      try {
        const r = await backend.Search(
          q,
          ["track", "artist", "album", "playlist"],
          PER_KIND,
          0,
        );
        if (id === reqIdRef.current) setResults(r);
      } catch (e) {
        if (id === reqIdRef.current) toast.push(formatError(e));
      } finally {
        if (id === reqIdRef.current) setLoading(false);
      }
    }, DEBOUNCE_MS);
    return () => window.clearTimeout(timer);
  }, [query, open, toast]);

  if (!open) return null;

  const run = (fn: () => void) => {
    fn();
    onClose();
  };

  // Static commands, filtered locally by the typed query (server search only
  // covers the catalog; these are app actions/navigation).
  const commands = [
    { id: "go-library", label: "Go to Library", icon: Library, run: () => onGoPrimary("library") },
    { id: "go-search", label: "Go to Search", icon: SearchIcon, run: () => onGoPrimary("search") },
    { id: "open-queue", label: "Open Queue", icon: ListMusic, run: onOpenQueue },
    {
      id: "toggle-playback",
      label: isPlaying ? "Pause" : "Play",
      icon: isPlaying ? Pause : Play,
      run: onTogglePlayback,
    },
    { id: "shuffle", label: "Shuffle Library", icon: Shuffle, run: onShuffle },
    { id: "preferences", label: "Open Preferences", icon: Settings, run: onOpenPreferences },
    { id: "sign-out", label: "Sign out", icon: LogOut, run: onSignOut },
  ];
  const q = query.trim().toLowerCase();
  const visibleCommands = q
    ? commands.filter((c) => c.label.toLowerCase().includes(q))
    : commands;

  // Defensive: Spotify search can return null/empty entries (notably
  // playlists); the server compacts them, but guard here too so a stray empty
  // id never renders a blank row or collides React/cmdk keys.
  const tracks = (results?.tracks?.items ?? []).filter((t) => t?.id);
  const artists = (results?.artists?.items ?? []).filter((a) => a?.id);
  const albums = (results?.albums?.items ?? []).filter((a) => a?.id);
  const playlists = (results?.playlists?.items ?? []).filter((p) => p?.id);

  return (
    <Command.Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) onClose();
      }}
      label="Command palette"
      shouldFilter={false}
      vimBindings={false}
      loop
      overlayClassName="fixed inset-0 z-[60] bg-black/70 backdrop-blur-sm"
      contentClassName="fixed left-1/2 top-[14vh] z-[60] w-[92vw] max-w-xl -translate-x-1/2 overflow-hidden rounded-xl border border-border bg-card shadow-2xl"
    >
      <Command.Input
        value={query}
        onValueChange={setQuery}
        placeholder="Search tracks, artists, albums — or jump to…"
        className="w-full border-b border-border bg-transparent px-4 py-3.5 text-sm text-foreground placeholder:text-muted-foreground/60 focus:outline-none"
      />

      <Command.List className="max-h-[52vh] overflow-y-auto p-2">
        <Command.Empty className="py-8 text-center text-sm text-muted-foreground">
          {loading ? "Searching…" : "No results."}
        </Command.Empty>

        {visibleCommands.length > 0 && (
          <Command.Group heading="Commands">
            {visibleCommands.map((c) => {
              const Icon = c.icon;
              return (
                <Command.Item
                  key={c.id}
                  value={`cmd-${c.id}`}
                  onSelect={() => run(c.run)}
                  className="flex items-center gap-3 rounded-md px-2 py-2.5 text-sm text-foreground"
                >
                  <Icon size={16} className="text-muted-foreground" />
                  <span>{c.label}</span>
                </Command.Item>
              );
            })}
          </Command.Group>
        )}

        {tracks.length > 0 && (
          <Command.Group heading="Tracks">
            {tracks.map((t) => (
              <Command.Item
                key={t.id}
                value={`track-${t.id}`}
                onSelect={() => run(() => onPlayTrack(t.uri))}
                className="group flex items-center gap-3 rounded-md px-2 py-2 text-foreground"
              >
                <Thumb url={t.album?.images?.[0]?.url} />
                <div className="flex min-w-0 flex-col">
                  <span className="truncate text-sm">{t.name}</span>
                  <span className="truncate text-xs text-muted-foreground">
                    {t.artists.map((a) => a.name).join(", ")}
                  </span>
                </div>
                <button
                  className="ml-auto p-1.5 text-muted-foreground opacity-0 transition hover:text-foreground group-data-[selected=true]:opacity-100"
                  aria-label="Add to queue"
                  title="Add to queue"
                  onClick={(e) => {
                    e.stopPropagation();
                    run(() => onQueueTrack(t.uri));
                  }}
                >
                  <ListPlus size={15} />
                </button>
              </Command.Item>
            ))}
          </Command.Group>
        )}

        {artists.length > 0 && (
          <Command.Group heading="Artists">
            {artists.map((a) => (
              <Command.Item
                key={a.id}
                value={`artist-${a.id}`}
                onSelect={() => run(() => onNavigate({ kind: "artist", id: a.id }))}
                className="flex items-center gap-3 rounded-md px-2 py-2 text-foreground"
              >
                <Thumb url={a.images?.[0]?.url} rounded="rounded-full" />
                <span className="truncate text-sm">{a.name}</span>
                <User size={14} className="ml-auto text-muted-foreground/60" />
              </Command.Item>
            ))}
          </Command.Group>
        )}

        {albums.length > 0 && (
          <Command.Group heading="Albums">
            {albums.map((al) => (
              <Command.Item
                key={al.id}
                value={`album-${al.id}`}
                onSelect={() => run(() => onNavigate({ kind: "album", id: al.id }))}
                className="flex items-center gap-3 rounded-md px-2 py-2 text-foreground"
              >
                <Thumb url={al.images?.[0]?.url} />
                <span className="truncate text-sm">{al.name}</span>
                <Disc3 size={14} className="ml-auto text-muted-foreground/60" />
              </Command.Item>
            ))}
          </Command.Group>
        )}

        {playlists.length > 0 && (
          <Command.Group heading="Playlists">
            {playlists.map((p) => (
              <Command.Item
                key={p.id}
                value={`playlist-${p.id}`}
                onSelect={() => run(() => onNavigate({ kind: "playlist", id: p.id }))}
                className="flex items-center gap-3 rounded-md px-2 py-2 text-foreground"
              >
                <Thumb url={p.images?.[0]?.url} />
                <span className="truncate text-sm">{p.name}</span>
                <ListMusic size={14} className="ml-auto text-muted-foreground/60" />
              </Command.Item>
            ))}
          </Command.Group>
        )}
      </Command.List>
    </Command.Dialog>
  );
}
