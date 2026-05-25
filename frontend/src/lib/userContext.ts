// Session caches for "who is signed in" and "their playlists" — the two
// things the playlist context menu needs to decide ownership (edit /
// delete vs save) and to populate the add-to-playlist submenu.
//
// Both are read synchronously by menu builders and lazily filled by a
// background fetch; subscribers (the open context menu) re-render when
// the fetch resolves. Mirrors the librarySet pattern.

import * as backend from "./backend";
import type { Playlist } from "../types/spotify";

let currentUserID: string | undefined;
let userIDInFlight = false;

let playlists: Playlist[] | undefined;
let playlistsInFlight = false;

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

export function peekUserPlaylists(): Playlist[] | undefined {
  return playlists;
}

export function ensureUserPlaylists(): void {
  if (playlists !== undefined || playlistsInFlight) return;
  playlistsInFlight = true;
  backend
    .GetMyPlaylists(50, 0)
    .then((page) => {
      playlists = page.items;
      notify();
    })
    .catch(() => {})
    .finally(() => {
      playlistsInFlight = false;
    });
}

// addCreatedPlaylist prepends a just-created playlist so the add-to-
// playlist submenu shows it immediately without a refetch.
export function addCreatedPlaylist(p: Playlist): void {
  playlists = [p, ...(playlists ?? [])];
  notify();
}

// dropPlaylist removes a playlist from the cache after the user deletes
// (unfollows) it, so the library/submenu views drop it without a refetch.
export function dropPlaylist(id: string): void {
  if (!playlists) return;
  const next = playlists.filter((p) => p.id !== id);
  if (next.length !== playlists.length) {
    playlists = next;
    notify();
  }
}
