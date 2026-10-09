import { plural } from "../lib/plural";
import type { ToastFn } from "./Toast";
import { useEffect, useRef, useState } from "react";
import { Command } from "cmdk";
import * as RadixDialog from "@radix-ui/react-dialog";
import {
  Library,
  ListMusic,
  ListPlus,
  LogOut,
  Play,
  Search as SearchIcon,
  Settings,
  Shuffle,
  X,
} from "lucide-react";
import { KeyCaps } from "./KeyCaps";
import type { ShortcutId } from "../lib/shortcuts";
import { ContextMenu } from "./ContextMenu";
import * as backend from "../lib/backend";
import type { ContextMenuItem } from "../lib/contextMenu";
import { warmArtist } from "../lib/entityCache";
import { buildAlbumMenu } from "../lib/menus/album";
import { buildArtistMenu } from "../lib/menus/artist";
import { buildPlaylistMenu } from "../lib/menus/playlist";
import { buildTrackMenu } from "../lib/menus/track";
import { requestCredits } from "../lib/creditsOps";
import { usePlaylistOps } from "../lib/playlistOps";
import { useTrackArt } from "../lib/imageCache";
import { formatError } from "../lib/format";
import { hintAlbum, hintArtist, hintFocusTrack } from "../lib/hints";
import { isDarwinShell } from "../lib/platform";
import { Emph, normQuery, paletteLibraryHits } from "../lib/libraryFilter";
import { isSaved as libIsSaved } from "../lib/librarySet";
import {
  ensureAllSavedTracks,
  ensureCurrentUserID,
  ensureFollowedArtists,
  ensureSavedAlbums,
  ensureUserPlaylists,
  peekCurrentUserID,
  peekAllSavedTracks,
  peekFollowedArtists,
  peekSavedAlbums,
  peekUserPlaylistsSnapshot,
  subscribe as subscribeUser,
} from "../lib/userContext";
import { useToast } from "./Toast";
import type { Route } from "../types/ui";
import type { Artist } from "../types/spotify";
import type {
  Album as SdkAlbum,
  ArtistCredit,
  Artist as SdkArtist,
  Playlist as SdkPlaylist,
  Track as SdkTrack,
} from "@aria-fm/sdk";
import { artUrl } from "../lib/entity";
import {
  legacyId,
  legacyTrack,
  legacyUri,
  sdkAlbum,
  sdkArtist,
  sdkPlaylist,
  sdkTrack,
} from "../lib/legacy";
import { groupResults, type GroupedResults } from "../lib/searchResults";
import { FadeImg } from "./FadeImg";

// Global command palette (Ctrl/⌘+K): a speed surface over the same
// backend.Search the Search page uses, plus a Commands group. cmdk runs with
// shouldFilter={false}; results are server-filtered and commands filtered
// locally.
//
// "In your library" (aria.fm-6ze): matches from the user's own library render
// FIRST, computed synchronously from the library caches on the same keystroke
// while the catalog search debounces. Row grammar (P9): header = section,
// thumb shape = species, subtitle = identity, trailing slot = verbs only.

interface Props {
  open: boolean;
  onClose: () => void;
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
  onShuffle: () => void;
  onOpenQueue: () => void;
  onOpenPreferences: () => void;
  onSignOut: () => void;
}

const DEBOUNCE_MS = 180;
const PER_KIND = 5;

// Keys the open row menu consumes; the palette must not also act on them.
const MENU_KEYS = new Set([
  "ArrowUp",
  "ArrowDown",
  "ArrowLeft",
  "ArrowRight",
  "Home",
  "End",
  "Enter",
  "Escape",
]);

// Small art thumb — useTrackArt is a hook, so each result row gets its own.
function Thumb({ url, rounded }: { url?: string; rounded?: string }) {
  const src = useTrackArt(url);
  return (
    <div
      className={`h-8 w-8 flex-shrink-0 overflow-hidden bg-secondary ${rounded ?? "rounded-sm"}`}
    >
      {src && <FadeImg src={src} className="h-full w-full object-cover" />}
    </div>
  );
}

// An artist from your library (legacy) or from a search (SDK credit). Its id
// is what routes and the entity cache take (lib/legacy, until lf48.3.5).
type AnyArtist = Artist | ArtistCredit;
const artistId = (a: AnyArtist) => ("$typeName" in a ? legacyId(a.refs) : a.id);

// Inline artist links in a row's subtitle, same contract as TrackRow.
// stopPropagation keeps the click from activating the cmdk row.
function ArtistLinks({
  artists,
  q,
  onGo,
}: {
  artists?: readonly AnyArtist[];
  q?: string;
  onGo: (a: AnyArtist) => void;
}) {
  if (!artists?.length) return null;
  return (
    <>
      {artists.map((a, i) => (
        <span key={artistId(a) || a.name}>
          {i > 0 && ", "}
          <button
            className="transition hover:text-foreground hover:underline"
            onClick={(e) => {
              e.stopPropagation();
              onGo(a);
            }}
            onMouseEnter={() => warmArtist(artistId(a))}
          >
            <Emph text={a.name} q={q} muted />
          </button>
        </span>
      ))}
    </>
  );
}

export function CommandPalette({
  open,
  onClose,
  onPlayTrack,
  onPlayLibraryTrack,
  onQueueTrack,
  onNavigate,
  onSeeAllResults,
  onGoPrimary,
  onShuffle,
  onOpenQueue,
  onOpenPreferences,
  onSignOut,
}: Props) {
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<GroupedResults | null>(null);
  const [loading, setLoading] = useState(false);
  // Controlled cmdk selection (P8). cmdk keeps the selection by VALUE, so
  // library hits mounting above an early selection would leave Enter on the
  // wrong row; we re-anchor it (below) when hits arrive.
  const [selValue, setSelValue] = useState("");
  // True once the user has arrowed through the list for the current query —
  // after that, re-anchoring would steal a selection they chose. Reset on
  // query change and palette open.
  const userNavRef = useRef(false);
  const reqIdRef = useRef(0);
  const inputRef = useRef<HTMLInputElement>(null);
  const toast = useToast();
  const playlistOps = usePlaylistOps();
  // The palette owns its row context menu: the app-wide provider renders
  // OUTSIDE cmdk's Radix dialog portal, where it would paint underneath,
  // trigger outside-dismiss, and fight the focus scope. See also
  // contentClassName.
  const [menu, setMenu] = useState<{
    x: number;
    y: number;
    factory: () => ContextMenuItem[];
  } | null>(null);

  // Fresh query each time the palette opens. Opening also warms the
  // (deduped) library caches so the first keystroke already has data.
  useEffect(() => {
    setMenu(null);
    if (open) {
      setQuery("");
      setResults(null);
      setLoading(false);
      setSelValue("");
      userNavRef.current = false;
      ensureAllSavedTracks();
      ensureSavedAlbums();
      ensureFollowedArtists();
      ensureUserPlaylists();
      // The playlist menu hides Save/Unsave and shows Edit/Delete for
      // playlists you own — both need the signed-in user's id.
      ensureCurrentUserID();
    }
  }, [open]);

  // Take the caret back on window focus: Chromium doesn't restore it after a
  // workspace switch, and Ctrl+A would then select the page behind the modal
  // (aria.fm-6ze).
  useEffect(() => {
    if (!open) return;
    const refocus = () => {
      // Only when nothing else in the palette has deliberately taken focus
      // (a row menu, the clear button) — stealing it back would fight them.
      const active = document.activeElement;
      if (active && active !== document.body && active !== inputRef.current) return;
      inputRef.current?.focus();
    };
    window.addEventListener("focus", refocus);
    return () => window.removeEventListener("focus", refocus);
  }, [open]);

  // Re-render when a library cache lands so the pinned group appears/widens
  // without a keystroke.
  const [libTick, setLibTick] = useState(0);
  useEffect(() => {
    if (!open) return;
    return subscribeUser(() => setLibTick((n) => n + 1));
  }, [open]);

  // While a row menu is open it owns the keyboard. Stopping propagation at
  // document keeps keys from reaching cmdk via React's root listener; the
  // menu's own document listener still sees them.
  useEffect(() => {
    if (!menu) return;
    const swallow = (e: KeyboardEvent) => {
      if (MENU_KEYS.has(e.key)) e.stopPropagation();
    };
    document.addEventListener("keydown", swallow, true);
    return () => document.removeEventListener("keydown", swallow, true);
  }, [menu]);

  // Re-anchor the selection to the first library hit whenever hits (re)appear
  // for the current query, unless the user has arrowed somewhere (P8).
  useEffect(() => {
    if (!open || userNavRef.current) return;
    const t = query.trim();
    if (t.length < 2) return;
    const nq = normQuery(t);
    const hits = paletteLibraryHits(nq, {
      tracks: peekAllSavedTracks().items.filter(
        (it) => libIsSaved("track", it.track.id) !== false,
      ),
      artists: peekFollowedArtists().items,
      albums: peekSavedAlbums().items,
      playlists: peekUserPlaylistsSnapshot().items,
    });
    if (hits.length === 0) return;
    const h = hits[0];
    setSelValue(
      h.kind === "track"
        ? `lib-track-${h.item.track.id}`
        : `lib-${h.kind}-${h.item.id}`,
    );
  }, [open, query, libTick]);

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
        if (id === reqIdRef.current) setResults(groupResults(r));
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

  // Same menu builders as the Library. Anything that leaves the palette
  // (navigation, a modal) goes through run() so the palette closes; in-place
  // verbs leave it open.
  const openMenu = (e: React.MouseEvent, factory: () => ContextMenuItem[]) => {
    e.preventDefault();
    e.stopPropagation();
    setMenu({ x: e.clientX, y: e.clientY, factory });
  };
  const menuToast: ToastFn = (m, k, icon) => {
    toast.push(m, k, icon);
  };
  const navRadio = (seed: string) =>
    run(() => onNavigate({ kind: "station", seed }));

  const trackMenu = (t: SdkTrack) => () =>
    buildTrackMenu(t, {
      navArtist: (id) =>
        run(() => {
          const hit = t.artists.find((x) => legacyId(x.refs) === id);
          if (hit) hintArtist(hit);
          onNavigate({ kind: "artist", id });
        }),
      navAlbum: (id) =>
        run(() => {
          if (t.album) hintAlbum(t.album);
          onNavigate({ kind: "album", id });
        }),
      navRadio,
      toast: menuToast,
      // Through run(), or the palette stays open behind the modal.
      viewCredits: (t) => run(() => requestCredits(legacyTrack(t))),
    });

  const artistMenu = (a: SdkArtist) => () =>
    buildArtistMenu(a, { navRadio, toast: menuToast });

  const albumMenu = (al: SdkAlbum) => () =>
    buildAlbumMenu(al, {
      navArtist: (id) =>
        run(() => {
          const hit = al.artists.find((x) => legacyId(x.refs) === id);
          if (hit) hintArtist(hit);
          onNavigate({ kind: "artist", id });
        }),
      navRadio,
      toast: menuToast,
    });

  const playlistMenu = (p: SdkPlaylist) => () =>
    buildPlaylistMenu(p, {
      navRadio,
      toast: menuToast,
      // Both open a modal that lives at the app root — the palette has to
      // get out of the way first.
      onEdit: (pl) => run(() => playlistOps.editPlaylist(pl)),
      onDelete: (pl) => run(() => playlistOps.deletePlaylist(pl)),
    });

  // Hint the artist so its page's first paint has a name + hero, like the
  // Library rows.
  const goArtist = (a: AnyArtist) =>
    run(() => {
      hintArtist(a);
      onNavigate({ kind: "artist", id: artistId(a) });
    });

  // Static commands, filtered locally. No Play/Pause (Space is faster) and no
  // Go to Search (the palette is search). `shortcut` renders hint caps from
  // the same table the global handler matches on.
  const commands: {
    id: string;
    label: string;
    icon: typeof Library;
    run: () => void;
    shortcut?: ShortcutId;
  }[] = [
    {
      id: "go-library",
      label: "Go to Library",
      icon: Library,
      run: () => onGoPrimary("library"),
      shortcut: "library",
    },
    {
      id: "open-queue",
      label: "Open Queue",
      icon: ListMusic,
      run: onOpenQueue,
      shortcut: "queue",
    },
    { id: "shuffle", label: "Shuffle Library", icon: Shuffle, run: onShuffle },
    {
      id: "preferences",
      label: "Open Preferences",
      icon: Settings,
      run: onOpenPreferences,
      shortcut: "preferences",
    },
    { id: "sign-out", label: "Sign out", icon: LogOut, run: onSignOut },
  ];
  const q = query.trim().toLowerCase();
  const visibleCommands = q
    ? commands.filter((c) => c.label.toLowerCase().includes(q))
    : commands;

  // "In your library", synchronous over the library caches on this render
  // (P2). Just-unsaved tracks are dropped via librarySet.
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

  // Ctrl/⌘+Enter plays the selected track directly (Enter navigates to it).
  // Keyed by cmdk item value so the keydown intercept below can resolve the
  // selection without touching the DOM.
  const playActions = new Map<string, () => void>();
  for (const h of libHits)
    if (h.kind === "track") {
      const t = h.item.track;
      playActions.set(`lib-track-${t.id}`, () => onPlayLibraryTrack(t.uri));
    }

  // Spotify search can return null/empty entries (notably playlists); the
  // server compacts them, but guard here too against blank rows and key
  // collisions. Catalog rows already in the library group are dropped (P4).
  const fresh = <T extends { refs: SdkTrack["refs"] }>(items: T[] | undefined) =>
    (items ?? []).filter((x) => {
      const id = legacyId(x.refs);
      return id && !libIds.has(id);
    });
  const tracks = fresh(results?.tracks);
  const artists = fresh(results?.artists);
  const albums = fresh(results?.albums);
  const playlists = fresh(results?.playlists);
  for (const t of tracks)
    playActions.set(`track-${legacyId(t.refs)}`, () => onPlayTrack(legacyUri(t.refs)));

  return (
    <Command.Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) onClose();
      }}
      label="Command palette"
      shouldFilter={false}
      vimBindings={false}
      value={selValue}
      onValueChange={setSelValue}
      loop
      overlayClassName="fixed inset-0 z-[60] bg-scrim/70 backdrop-blur-sm"
      // Centered with inset-x-0 + mx-auto, NOT a transform: a transformed
      // ancestor would anchor the fixed row context menu to this box.
      contentClassName="fixed inset-x-0 top-[14vh] z-[60] mx-auto w-[92vw] max-w-xl overflow-hidden rounded-xl border border-border bg-card shadow-2xl"
    >
      {/* Radix logs an a11y error without a Title and Description, which
          cmdk doesn't provide. Visually hidden: the input is the visible
          label (aria.fm-135s). */}
      <RadixDialog.Title className="sr-only">Command palette</RadixDialog.Title>
      <RadixDialog.Description className="sr-only">
        Search tracks, artists, albums and playlists, or jump to a page.
      </RadixDialog.Description>
      <div
        className="relative"
        // Capture-phase: note when the user takes over the selection (cmdk
        // still handles the keys normally; we only stop re-anchoring after),
        // and intercept Ctrl/⌘+Enter as play-directly on track rows — plain
        // Enter navigates to the track.
        onKeyDownCapture={(e) => {
          if (["ArrowUp", "ArrowDown", "Home", "End"].includes(e.key))
            userNavRef.current = true;
          if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
            const play = playActions.get(selValue);
            if (play) {
              e.preventDefault();
              e.stopPropagation();
              run(play);
            }
          }
        }}
      >
        <Command.Input
          ref={inputRef}
          value={query}
          onValueChange={(v) => {
            userNavRef.current = false;
            setMenu(null);
            setQuery(v);
          }}
          placeholder="Search tracks, artists, albums — or jump to…"
          className="w-full border-b border-border bg-transparent pl-4 pr-10 py-3.5 text-sm text-foreground placeholder:text-muted-foreground/60 focus:outline-none"
        />
        {/* Clear ×. Refocus the input explicitly: the click steals focus. */}
        {query && (
          <button
            onClick={() => {
              setQuery("");
              inputRef.current?.focus();
            }}
            aria-label="Clear search"
            className="absolute right-2.5 top-1/2 -translate-y-1/2 p-1 text-muted-foreground hover:text-foreground"
          >
            <X size={14} />
          </button>
        )}
      </div>

      <Command.List className="max-h-[52vh] overflow-y-auto p-2">
        <Command.Empty className="py-8 text-center text-sm text-muted-foreground">
          {loading ? "Searching…" : "No results."}
        </Command.Empty>

        {/* The catalog's in-flight state, shown while library hits (and the
            exit row) are already on screen — Command.Empty only covers the
            zero-item case. */}
        {q.length >= 2 && loading && !results && libHits.length > 0 && (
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
                    // Activate = NAVIGATE to the track (album page, scrolled
                    // to its row): a palette row has no play-vs-navigate cue,
                    // so playing is the explicit button.
                    onSelect={() =>
                      run(() => {
                        if (t.album) {
                          hintAlbum(t.album);
                          hintFocusTrack(t.album.id, t.uri);
                          onNavigate({ kind: "album", id: t.album.id });
                        }
                      })
                    }
                    onContextMenu={(e) => openMenu(e, trackMenu(sdkTrack(t)))}
                    className="group flex items-center gap-3 rounded-md px-2 py-2 text-foreground"
                  >
                    <Thumb url={t.album?.images?.[0]?.url} />
                    <div className="flex min-w-0 flex-col">
                      <span className="truncate text-sm">
                        <Emph text={t.name} q={qn} />
                      </span>
                      <span className="truncate text-xs text-muted-foreground">
                        <ArtistLinks
                          artists={t.artists}
                          q={qn}
                          onGo={goArtist}
                        />
                      </span>
                    </div>
                    {/* Library tracks play in Liked Songs context (P6). */}
                    <button
                      className="ml-auto p-1.5 text-muted-foreground opacity-0 transition hover:text-foreground group-data-[selected=true]:opacity-100"
                      aria-label="Play"
                      title={`Play (${isDarwinShell() ? "⌘" : "Ctrl"}+Enter)`}
                      onClick={(e) => {
                        e.stopPropagation();
                        run(() => onPlayLibraryTrack(t.uri));
                      }}
                    >
                      <Play size={15} />
                    </button>
                    <button
                      className="p-1.5 text-muted-foreground opacity-0 transition hover:text-foreground group-data-[selected=true]:opacity-100"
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
                    onContextMenu={(e) => openMenu(e, artistMenu(sdkArtist(a)))}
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
                    onContextMenu={(e) => openMenu(e, albumMenu(sdkAlbum(al)))}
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
                        <ArtistLinks
                          artists={al.artists}
                          q={qn}
                          onGo={goArtist}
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
                  onContextMenu={(e) =>
                    openMenu(e, playlistMenu(sdkPlaylist(p, peekCurrentUserID())))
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
                        ? `Playlist · ${plural(p.tracks.total, "track")}`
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
                  {c.shortcut && <KeyCaps shortcut={c.shortcut} />}
                </Command.Item>
              );
            })}
          </Command.Group>
        )}

        {tracks.length > 0 && (
          <Command.Group heading="Tracks">
            {tracks.map((t) => {
              const id = legacyId(t.refs);
              const uri = legacyUri(t.refs);
              const albumId = legacyId(t.album?.refs);
              return (
              <Command.Item
                key={id}
                value={`track-${id}`}
                // Navigate to the track, same contract as the library rows
                // above; the explicit Play button is the playback affordance.
                onSelect={() =>
                  run(() => {
                    if (t.album && albumId) {
                      hintAlbum(t.album);
                      hintFocusTrack(albumId, uri);
                      onNavigate({ kind: "album", id: albumId });
                    }
                  })
                }
                onContextMenu={(e) => openMenu(e, trackMenu(t))}
                className="group flex items-center gap-3 rounded-md px-2 py-2 text-foreground"
              >
                <Thumb url={artUrl(t.album?.artwork ?? t.artwork, "large")} />
                <div className="flex min-w-0 flex-col">
                  <span className="truncate text-sm">{t.title}</span>
                  <span className="truncate text-xs text-muted-foreground">
                    <ArtistLinks artists={t.artists} onGo={goArtist} />
                  </span>
                </div>
                <button
                  className="ml-auto p-1.5 text-muted-foreground opacity-0 transition hover:text-foreground group-data-[selected=true]:opacity-100"
                  aria-label="Play"
                  title={`Play (${isDarwinShell() ? "⌘" : "Ctrl"}+Enter)`}
                  onClick={(e) => {
                    e.stopPropagation();
                    run(() => onPlayTrack(uri));
                  }}
                >
                  <Play size={15} />
                </button>
                <button
                  className="p-1.5 text-muted-foreground opacity-0 transition hover:text-foreground group-data-[selected=true]:opacity-100"
                  aria-label="Add to queue"
                  title="Add to queue"
                  onClick={(e) => {
                    e.stopPropagation();
                    run(() => onQueueTrack(uri));
                  }}
                >
                  <ListPlus size={15} />
                </button>
              </Command.Item>
              );
            })}
          </Command.Group>
        )}

        {artists.length > 0 && (
          <Command.Group heading="Artists">
            {artists.map((a) => (
              <Command.Item
                key={legacyId(a.refs)}
                value={`artist-${legacyId(a.refs)}`}
                onSelect={() =>
                  run(() => onNavigate({ kind: "artist", id: legacyId(a.refs) }))
                }
                onContextMenu={(e) => openMenu(e, artistMenu(a))}
                className="flex items-center gap-3 rounded-md px-2 py-2 text-foreground"
              >
                {/* No trailing type icon (P9): the group header says Artists
                    and the round thumb says person; the right edge is for
                    verbs only. Same rule for albums/playlists below. */}
                <Thumb url={artUrl(a.artwork, "large")} rounded="rounded-full" />
                <span className="truncate text-sm">{a.name}</span>
              </Command.Item>
            ))}
          </Command.Group>
        )}

        {albums.length > 0 && (
          <Command.Group heading="Albums">
            {albums.map((al) => (
              <Command.Item
                key={legacyId(al.refs)}
                value={`album-${legacyId(al.refs)}`}
                onSelect={() =>
                  run(() => onNavigate({ kind: "album", id: legacyId(al.refs) }))
                }
                onContextMenu={(e) => openMenu(e, albumMenu(al))}
                className="flex items-center gap-3 rounded-md px-2 py-2 text-foreground"
              >
                <Thumb url={artUrl(al.artwork, "large")} />
                {/* Artist subtitle, no type word: the group header says
                    Albums (P9), and a title alone names nothing findable. */}
                <div className="flex min-w-0 flex-col">
                  <span className="truncate text-sm">{al.title}</span>
                  {al.artists.length > 0 && (
                    <span className="truncate text-xs text-muted-foreground">
                      <ArtistLinks artists={al.artists} onGo={goArtist} />
                    </span>
                  )}
                </div>
              </Command.Item>
            ))}
          </Command.Group>
        )}

        {playlists.length > 0 && (
          <Command.Group heading="Playlists">
            {playlists.map((p) => (
              <Command.Item
                key={legacyId(p.refs)}
                value={`playlist-${legacyId(p.refs)}`}
                onSelect={() =>
                  run(() => onNavigate({ kind: "playlist", id: legacyId(p.refs) }))
                }
                onContextMenu={(e) => openMenu(e, playlistMenu(p))}
                className="flex items-center gap-3 rounded-md px-2 py-2 text-foreground"
              >
                <Thumb url={artUrl(p.artwork, "large")} />
                <span className="truncate text-sm">{p.title}</span>
              </Command.Item>
            ))}
          </Command.Group>
        )}

        {/* P10: deep-dive exit, sticky at the scrollport bottom, including at
            zero results. It must stay INSIDE the list for cmdk's keyboard
            navigation; the sizer is display:contents (globals.css) so the
            sticky item can reach the scroller's bottom edge.
            Gated until it has company (library hits or a settled catalog):
            alone, cmdk would auto-select it and Enter would navigate instead
            of play (P8). */}
        {q.length >= 2 && (libHits.length > 0 || results !== null) && (
          <Command.Item
            value="see-all-results"
            onSelect={() => run(() => onSeeAllResults(q))}
            className="sticky bottom-[-8px] z-10 -mx-2 -mb-2 mt-1.5 flex items-center gap-3 border-t border-border/60 bg-card px-4 py-2.5 text-sm text-muted-foreground data-[selected=true]:text-foreground"
          >
            <SearchIcon size={15} />
            <span className="truncate">See all results for “{q}”</span>
            <span className="ml-auto text-muted-foreground/60">→</span>
          </Command.Item>
        )}
      </Command.List>

      {menu && (
        <ContextMenu
          x={menu.x}
          y={menu.y}
          factory={menu.factory}
          onClose={() => setMenu(null)}
        />
      )}
    </Command.Dialog>
  );
}
