// Session caches for the signed-in user's library state: who they are
// (for playlist ownership), and their saved albums / followed artists /
// playlists. Read synchronously by menu builders and the Library grids;
// filled by background pagination that notifies after every page, so
// views paint the first page immediately and grow as the rest streams
// in (the same warm-and-incremental feel as the Liked Songs list).
//
// Mirrors the librarySet pattern; one subscribe() drives both the open
// context menu and the Library tabs.

import * as backend from "./backend";
import type { Album, Artist, Playlist } from "../types/spotify";

type Listener = () => void;
const listeners = new Set<Listener>();

export function subscribe(fn: Listener): () => void {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
}

function notify(): void {
  for (const fn of listeners) {
    try {
      fn();
    } catch {
      // don't let one listener block the rest
    }
  }
}

const PAGE = 50;

// A paginated list cache: items accumulate across pages, `loaded` flips
// true once the last page is in. `total` is the full count from the
// API's first page — known well before the list finishes streaming, so
// the count can be shown correct + stable instead of climbing as pages
// arrive. Views render `items` and show a skeleton only while
// !loaded && empty.
export interface ListSnapshot<T> {
  items: T[];
  loaded: boolean;
  total: number;
}

// ---- current user id ----

let currentUserID: string | undefined;
let userIDInFlight = false;

export function peekCurrentUserID(): string | undefined {
  return currentUserID;
}

export function ensureCurrentUserID(): void {
  if (currentUserID !== undefined || userIDInFlight) return;
  userIDInFlight = true;
  backend
    .GetCurrentUserID()
    .then((id) => {
      currentUserID = id;
      notify();
    })
    .catch(() => {})
    .finally(() => {
      userIDInFlight = false;
    });
}

// ---- saved albums (offset-paged) ----

let albums: Album[] = [];
let albumsTotal = 0;
let albumsLoaded = false;
let albumsInFlight = false;

export function peekSavedAlbums(): ListSnapshot<Album> {
  return { items: albums, loaded: albumsLoaded, total: albumsTotal };
}

export function ensureSavedAlbums(): void {
  if (albumsLoaded || albumsInFlight) return;
  albumsInFlight = true;
  void (async () => {
    try {
      const acc: Album[] = [];
      let offset = 0;
      for (;;) {
        const page = await backend.GetSavedAlbums(PAGE, offset);
        acc.push(...page.items.map((i) => i.album));
        offset += page.items.length;
        albums = [...acc];
        albumsTotal = page.total;
        notify();
        if (page.items.length === 0 || offset >= page.total) break;
      }
      albumsLoaded = true;
      notify();
    } catch {
      // leave !loaded so a later ensure retries
    } finally {
      albumsInFlight = false;
    }
  })();
}

// ---- followed artists (cursor-paged) ----

let artists: Artist[] = [];
let artistsTotal = 0;
let artistsLoaded = false;
let artistsInFlight = false;

export function peekFollowedArtists(): ListSnapshot<Artist> {
  return { items: artists, loaded: artistsLoaded, total: artistsTotal };
}

export function ensureFollowedArtists(): void {
  if (artistsLoaded || artistsInFlight) return;
  artistsInFlight = true;
  void (async () => {
    try {
      const acc: Artist[] = [];
      let after = "";
      for (;;) {
        const page = await backend.GetFollowedArtists(PAGE, after);
        acc.push(...page.items);
        artists = [...acc];
        artistsTotal = page.total;
        notify();
        if (!page.after || page.items.length === 0) break;
        after = page.after;
      }
      artistsLoaded = true;
      notify();
    } catch {
      // retry on next ensure
    } finally {
      artistsInFlight = false;
    }
  })();
}

// ---- playlists (offset-paged) ----

let playlists: Playlist[] = [];
let playlistsTotal = 0;
let playlistsLoaded = false;
let playlistsInFlight = false;

export function peekUserPlaylists(): Playlist[] {
  return playlists;
}

export function peekUserPlaylistsSnapshot(): ListSnapshot<Playlist> {
  return { items: playlists, loaded: playlistsLoaded, total: playlistsTotal };
}

export function ensureUserPlaylists(): void {
  if (playlistsLoaded || playlistsInFlight) return;
  playlistsInFlight = true;
  void (async () => {
    try {
      const acc: Playlist[] = [];
      let offset = 0;
      for (;;) {
        const page = await backend.GetMyPlaylists(PAGE, offset);
        acc.push(...page.items);
        offset += page.items.length;
        playlists = [...acc];
        playlistsTotal = page.total;
        notify();
        if (page.items.length === 0 || offset >= page.total) break;
      }
      playlistsLoaded = true;
      notify();
    } catch {
      // retry on next ensure
    } finally {
      playlistsInFlight = false;
    }
  })();
}

// addCreatedPlaylist prepends a just-created playlist so the add-to-
// playlist submenu + Library tab show it immediately without a refetch.
export function addCreatedPlaylist(p: Playlist): void {
  playlists = [p, ...playlists];
  if (playlistsLoaded) playlistsTotal += 1;
  notify();
}

// dropPlaylist removes a playlist from the cache after the user deletes
// (unfollows) it.
export function dropPlaylist(id: string): void {
  const next = playlists.filter((p) => p.id !== id);
  if (next.length !== playlists.length) {
    if (playlistsLoaded) playlistsTotal -= playlists.length - next.length;
    playlists = next;
    notify();
  }
}
