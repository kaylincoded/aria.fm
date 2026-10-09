// Session caches for the signed-in user's library state: who they are (for
// playlist ownership), and their saved albums / followed artists / playlists.
// Read synchronously by menu builders and the Library grids. Each kind is one
// whole-library fetch and one notify(), so grids paint once.

import * as backend from "./backend";
import { warmImage } from "./imageCache";
import type {
  AccountProfile,
  Album,
  Artist,
  Playlist,
  SavedTrack,
} from "../types/spotify";
import { logRejection } from "./logRejection";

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
    } catch (err) {
      // Keep notifying the rest, but don't hide the bug.
      console.error("userContext listener threw:", err);
    }
  }
}

// A list cache: `loaded` flips true once the whole list is in, and `total`
// is its count. Views render `items` and show a skeleton only while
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
    .catch(logRejection("GetCurrentUserID"))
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
  backend
    .GetSavedAlbumsAll()
    .then((all) => {
      albums = all;
      albumsTotal = all.length;
      albumsLoaded = true;
      notify();
    })
    .catch(() => {
      // leave !loaded so a later ensure retries
    })
    .finally(() => {
      albumsInFlight = false;
    });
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
  // /v1/me/following is cursor-paginated; the backend walks it and returns
  // the whole list in one call.
  backend
    .GetFollowedArtistsAll()
    .then((all) => {
      artists = all;
      artistsTotal = all.length;
      artistsLoaded = true;
      notify();
    })
    .catch(() => {
      // retry on next ensure
    })
    .finally(() => {
      artistsInFlight = false;
    });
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
  backend
    .GetMyPlaylistsAll()
    .then((all) => {
      playlists = all;
      playlistsTotal = all.length;
      playlistsLoaded = true;
      notify();
    })
    .catch(() => {
      // retry on next ensure
    })
    .finally(() => {
      playlistsInFlight = false;
    });
}

// ---- account profile (fetched once per session) ----
//
// Fetched at launch so Preferences ▸ Account renders instantly, with the
// avatar warmed in the image proxy. Sign-out clears it so a re-login can't
// show a stale face.

let accountProfile: AccountProfile | undefined;
let accountProfileInFlight = false;

export function peekAccountProfile(): AccountProfile | undefined {
  return accountProfile;
}

export function ensureAccountProfile(): void {
  if (accountProfile || accountProfileInFlight) return;
  accountProfileInFlight = true;
  backend
    .GetAccountProfile()
    .then((p) => {
      accountProfile = p;
      warmImage(p.images?.[0]?.url);
      notify();
    })
    .catch(() => {
      // leave unset so a later ensure (e.g. opening the Account tab) retries
    })
    .finally(() => {
      accountProfileInFlight = false;
    });
}

export function clearAccountProfile(): void {
  accountProfile = undefined;
}

// ---- whole-library saved tracks (Library filter) ----
//
// Not warmed on Library mount: it's fetched on the first filter keystroke
// (aria.fm-m9v.7.7), since the filter needs the whole collection, not just
// the pages the Songs list has streamed.

let allTracks: SavedTrack[] = [];
let allTracksLoaded = false;
let allTracksInFlight = false;

export function peekAllSavedTracks(): ListSnapshot<SavedTrack> {
  return { items: allTracks, loaded: allTracksLoaded, total: allTracks.length };
}

export function ensureAllSavedTracks(): void {
  if (allTracksLoaded || allTracksInFlight) return;
  allTracksInFlight = true;
  backend
    .GetSavedTracksAll()
    .then((all) => {
      allTracks = all;
      allTracksLoaded = true;
      notify();
    })
    .catch(() => {
      // leave !loaded so a later ensure retries; the filter falls back to
      // the pages the list view already holds in the meantime
    })
    .finally(() => {
      allTracksInFlight = false;
    });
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
