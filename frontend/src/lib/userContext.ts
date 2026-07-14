// Session caches for the signed-in user's library state: who they are
// (for playlist ownership), and their saved albums / followed artists /
// playlists. Read synchronously by menu builders and the Library grids;
// filled by a single whole-library fetch per kind. The backend pages each
// collection (concurrently for the offset-based albums/playlists, via a
// sequential cursor walk for followed artists) and returns the full list,
// so each kind fires exactly one notify() on completion instead of one per
// page — the grids skeleton until the list lands, then paint once.
//
// Mirrors the librarySet pattern; one subscribe() drives both the open
// context menu and the Library tabs.

import * as backend from "./backend";
import { Events } from "./events";
import { warmImage } from "./imageCache";
import type {
  AccountProfile,
  Album,
  Artist,
  Playlist,
  SavedTrack,
} from "../types/spotify";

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
  // /v1/me/following is cursor-paginated, so the backend walks it
  // sequentially; the frontend still gets the whole list in one call +
  // one notify (vs the old notify-per-page).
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

// ---- cross-restart snapshot reconciliation ----
//
// The Go side serves these collections snapshot-first across restarts and
// revalidates behind the response; when the fresh fetch differs from the
// served snapshot it emits library:collection-changed. Re-pull the
// affected collection — the second call returns the just-persisted fresh
// copy from local SQLite, so this is one cheap loopback RPC, and its own
// revalidation finds identical data and goes quiet. Only collections
// already loaded re-pull; an unloaded one picks up the fresh row on its
// first ensure anyway. (The Liked Songs head page has its own handler in
// LibraryPage — its list state lives there, not here.)
Events.On("library:collection-changed", (ev) => {
  switch (String(ev.data ?? "")) {
    case "saved_albums":
      if (albumsLoaded && !albumsInFlight) {
        albumsLoaded = false;
        ensureSavedAlbums();
      }
      break;
    case "followed_artists":
      if (artistsLoaded && !artistsInFlight) {
        artistsLoaded = false;
        ensureFollowedArtists();
      }
      break;
    case "playlists":
      if (playlistsLoaded && !playlistsInFlight) {
        playlistsLoaded = false;
        ensureUserPlaylists();
      }
      break;
  }
});

// ---- account profile (fetched once per session) ----
//
// Fetched at launch (App's signed-in effect) so Preferences ▸ Account
// renders instantly — profile fields from this cache, avatar from the
// image proxy warmed the moment the profile lands. Never refetched while
// the app runs; sign-out clears it so a re-login can't show a stale face.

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
// Unlike the caches above, this one is NOT warmed on Library mount — the
// Songs list pages fine without it. It's fetched lazily on the first filter
// keystroke (aria.fm-m9v.7.7): the filter needs the whole collection to
// match against, not just the pages the list has streamed so far.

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
