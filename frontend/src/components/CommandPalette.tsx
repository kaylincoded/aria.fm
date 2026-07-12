import { useEffect, useRef, useState } from "react";
import { Command } from "cmdk";
import {
  Library,
  ListMusic,
  ListPlus,
  LogOut,
  Pause,
  Play,
  Search as SearchIcon,
  Settings,
  Shuffle,
  X,
} from "lucide-react";
import * as backend from "../lib/backend";
import { useTrackArt } from "../lib/imageCache";
import { formatError } from "../lib/format";
import {
  Emph,
  normQuery,
  paletteLibraryHits,
} from "../lib/libraryFilter";
import { isSaved as libIsSaved } from "../lib/librarySet";
import {
  ensureAllSavedTracks,
  ensureFollowedArtists,
  ensureSavedAlbums,
  ensureUserPlaylists,
  peekAllSavedTracks,
  peekFollowedArtists,
  peekSavedAlbums,
  peekUserPlaylistsSnapshot,
  subscribe as subscribeUser,
} from "../lib/userContext";
import { useToast } from "./Toast";
import type { Route } from "../types/ui";
import type { SearchResults } from "../types/spotify";

// Global command palette (Ctrl/⌘+K). A speed surface distinct from the Search
// page: from any view, type and Enter to play a track in place or jump to an
// album/artist, plus a Commands group for navigation/playback actions. Server
// results come from the same backend.Search the Search page uses; we set
// shouldFilter={false} and render exactly what we want (server-filtered
// results + locally-filtered commands).
//
// "In your library" (aria.fm-6ze): when the query matches the user's own
// saved tracks / followed artists / albums / playlists, a pinned group
// renders FIRST — computed synchronously from the M2.7 caches on the same
// keystroke, while the catalog search is still debouncing. Row grammar (P9):
// header = section, thumb shape = species, subtitle = identity, trailing
// slot = verbs only — which is also why the catalog rows' old User/Disc3/
// ListMusic type badges are gone.

interface Props {
  open: boolean;
  onClose: () => void;
  isPlaying: boolean;
  onPlayTrack: (uri: string) => void;
  // Library-group tracks play in Liked Songs context (PlayFromLibrary) so
  // Next/Previous keep advancing afterward — same as Library page rows (P6).
  onPlayLibraryTrack: (uri: string) => void;
  onQueueTrack: (uri: string) => void;
  onNavigate: (r: Route) => void;
  // Deep-dive exit (P10): jump to the Search page with the query carried
  // over. Fast lanes don't dead-end.
  onSeeAllResults: (query: string) => void;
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
  onPlayLibraryTrack,
  onQueueTrack,
  onNavigate,
  onSeeAllResults,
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
  const inputRef = useRef<HTMLInputElement>(null);
  const toast = useToast();

  // Fresh query each time the palette opens. Opening also warms the library
  // caches the pinned group reads — one fetch per kind per session (they all
  // dedupe), started at open so the first keystroke already has data.
  useEffect(() => {
    if (open) {
      setQuery("");
      setResults(null);
      setLoading(false);
      ensureAllSavedTracks();
      ensureSavedAlbums();
      ensureFollowedArtists();
      ensureUserPlaylists();
    }
  }, [open]);

  // Re-render when a library cache lands so the pinned group appears/widens
  // without a keystroke.
  const [, setLibTick] = useState(0);
  useEffect(() => {
    if (!open) return;
    return subscribeUser(() => setLibTick((n) => n + 1));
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

  // "In your library" — synchronous over the M2.7 caches, on this very
  // render (P2). Tracks the user just unsaved are dropped via the same
  // librarySet check the Library page uses.
  const qn = q.length >= 2 ? normQuery(q) : "";
  const libHits = qn
    ? paletteLibraryHits(qn, {
        tracks: peekAllSavedTracks().items.filter(
          (it) => libIsSaved("track", it.track.id) !== false,
        ),
        artists: peekFollowedArtists().items,
        albums: peekSavedAlbums().items,
        playlists: peekUserPlaylistsSnapshot().items,
      })
    : [];
  const libIds = new Set(
    libHits.map((h) => (h.kind === "track" ? h.item.track.id : h.item.id)),
  );

  // Defensive: Spotify search can return null/empty entries (notably
  // playlists); the server compacts them, but guard here too so a stray empty
  // id never renders a blank row or collides React/cmdk keys. Catalog rows
  // already shown in the library group are dropped (P4) — the library copy
  // wins because it carries the better behavior.
  const tracks = (results?.tracks?.items ?? []).filter(
    (t) => t?.id && !libIds.has(t.id),
  );
  const artists = (results?.artists?.items ?? []).filter(
    (a) => a?.id && !libIds.has(a.id),
  );
  const albums = (results?.albums?.items ?? []).filter(
    (a) => a?.id && !libIds.has(a.id),
  );
  const playlists = (results?.playlists?.items ?? []).filter(
    (p) => p?.id && !libIds.has(p.id),
  );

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
      <div className="relative">
        <Command.Input
          ref={inputRef}
          value={query}
          onValueChange={setQuery}
          placeholder="Search tracks, artists, albums — or jump to…"
          className="w-full border-b border-border bg-transparent pl-4 pr-10 py-3.5 text-sm text-foreground placeholder:text-muted-foreground/60 focus:outline-none"
        />
        {/* Clear × — same affordance as the Library filter pill. Refocus the
            input explicitly: the button click steals focus, and a palette
            whose keyboard flow dies after × is worse than no ×. */}
        {query && (
          <button
            onClick={() => {
              setQuery("");
              inputRef.current?.focus();
            }}
            aria-label="Clear search"
            className="absolute right-3.5 top-1/2 -translate-y-1/2 p-1 -m-1 text-muted-foreground hover:text-foreground"
          >
            <X size={14} />
          </button>
        )}
      </div>

      <Command.List className="max-h-[52vh] overflow-y-auto p-2">
        <Command.Empty className="py-8 text-center text-sm text-muted-foreground">
          {loading ? "Searching…" : "No results."}
        </Command.Empty>

        {/* The exit row below is always rendered for a live query, so
            Command.Empty never fires then — surface the catalog's in-flight
            state inline instead. */}
        {q.length >= 2 && loading && !results && (
          <div className="py-3 text-center text-xs text-muted-foreground">
            Searching…
          </div>
        )}

        {libHits.length > 0 && (
          <Command.Group heading="In your library">
            {libHits.map((h) => {
              if (h.kind === "track") {
                const t = h.item.track;
                return (
                  <Command.Item
                    key={`lib-${t.id}`}
                    value={`lib-track-${t.id}`}
                    onSelect={() => run(() => onPlayLibraryTrack(t.uri))}
                    className="group flex items-center gap-3 rounded-md px-2 py-2 text-foreground"
                  >
                    <Thumb url={t.album?.images?.[0]?.url} />
                    <div className="flex min-w-0 flex-col">
                      <span className="truncate text-sm">
                        <Emph text={t.name} q={qn} />
                      </span>
                      <span className="truncate text-xs text-muted-foreground">
                        <Emph
                          text={t.artists.map((a) => a.name).join(", ")}
                          q={qn}
                          muted
                        />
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
                );
              }
              if (h.kind === "artist") {
                const a = h.item;
                return (
                  <Command.Item
                    key={`lib-${a.id}`}
                    value={`lib-artist-${a.id}`}
                    onSelect={() =>
                      run(() => onNavigate({ kind: "artist", id: a.id }))
                    }
                    className="flex items-center gap-3 rounded-md px-2 py-2 text-foreground"
                  >
                    <Thumb url={a.images?.[0]?.url} rounded="rounded-full" />
                    <span className="truncate text-sm">
                      <Emph text={a.name} q={qn} />
                    </span>
                  </Command.Item>
                );
              }
              if (h.kind === "album") {
                const al = h.item;
                return (
                  <Command.Item
                    key={`lib-${al.id}`}
                    value={`lib-album-${al.id}`}
                    onSelect={() =>
                      run(() => onNavigate({ kind: "album", id: al.id }))
                    }
                    className="flex items-center gap-3 rounded-md px-2 py-2 text-foreground"
                  >
                    <Thumb url={al.images?.[0]?.url} />
                    <div className="flex min-w-0 flex-col">
                      <span className="truncate text-sm">
                        <Emph text={al.name} q={qn} />
                      </span>
                      {/* Type word: the mixed group has no per-kind header and
                          square thumbs collide with playlists — this is the one
                          place the label isn't redundant (P9). */}
                      <span className="truncate text-xs text-muted-foreground">
                        Album ·{" "}
                        <Emph
                          text={al.artists?.map((x) => x.name).join(", ") ?? ""}
                          q={qn}
                          muted
                        />
                      </span>
                    </div>
                  </Command.Item>
                );
              }
              const p = h.item;
              return (
                <Command.Item
                  key={`lib-${p.id}`}
                  value={`lib-playlist-${p.id}`}
                  onSelect={() =>
                    run(() => onNavigate({ kind: "playlist", id: p.id }))
                  }
                  className="flex items-center gap-3 rounded-md px-2 py-2 text-foreground"
                >
                  <Thumb url={p.images?.[0]?.url} />
                  <div className="flex min-w-0 flex-col">
                    <span className="truncate text-sm">
                      <Emph text={p.name} q={qn} />
                    </span>
                    <span className="truncate text-xs text-muted-foreground">
                      {p.tracks?.total !== undefined
                        ? `Playlist · ${p.tracks.total} tracks`
                        : "Playlist"}
                    </span>
                  </div>
                </Command.Item>
              );
            })}
          </Command.Group>
        )}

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
                {/* No trailing type icon (P9): the group header says Artists
                    and the round thumb says person; the right edge is for
                    verbs only. Same rule for albums/playlists below. */}
                <Thumb url={a.images?.[0]?.url} rounded="rounded-full" />
                <span className="truncate text-sm">{a.name}</span>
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
              </Command.Item>
            ))}
          </Command.Group>
        )}

        {/* P10: deep-dive exit — last stop in the arrow-key flow, present
            whenever a query is live (including zero results: the dead end is
            when the door matters most). Copy names what you GET, not what
            the app does. */}
        {q.length >= 2 && (
          <Command.Item
            value="see-all-results"
            onSelect={() => run(() => onSeeAllResults(q))}
            className="mt-1.5 flex items-center gap-3 rounded-md border-t border-border/60 px-2 py-2.5 text-sm text-muted-foreground data-[selected=true]:text-foreground"
          >
            <SearchIcon size={15} />
            <span className="truncate">See all results for “{q}”</span>
            <span className="ml-auto text-muted-foreground/60">→</span>
          </Command.Item>
        )}
      </Command.List>
    </Command.Dialog>
  );
}
