// In-process cache of "is X in the user's library / followed" booleans,
// keyed by Spotify ID per entity kind. The right-click menus consult
// this synchronously to decide whether to render "Save" vs "Remove" with
// a checkmark — a network round-trip every open would be miserable.
//
// State machine per id:
//   undefined     — never checked. Menus default to the "Save" label
//                   and trigger fetchSaved() in the background so the
//                   next open shows the truthful state.
//   true / false  — known. Menus paint accordingly.
//
// Writes (Save/Remove/Follow/Unfollow) optimistically set the cache,
// then invalidate on backend error so the next open re-fetches.
//
// Liked-Songs LibraryPage feeds preloadLikedTracks() once on mount so
// every visible track id starts cached as "saved" without any
// /v1/me/tracks/contains traffic.

import * as backend from "./backend";

export type LibraryKind = "track" | "album" | "artist" | "playlist";

const cache: Record<LibraryKind, Map<string, boolean>> = {
  track: new Map(),
  album: new Map(),
  artist: new Map(),
  playlist: new Map(),
};

const inflight: Record<LibraryKind, Map<string, Promise<boolean>>> = {
  track: new Map(),
  album: new Map(),
  artist: new Map(),
  playlist: new Map(),
};

export function isSaved(kind: LibraryKind, id: string): boolean | undefined {
  return cache[kind].get(id);
}

export function setSaved(kind: LibraryKind, id: string, val: boolean): void {
  cache[kind].set(id, val);
}

export function invalidate(kind: LibraryKind, id: string): void {
  cache[kind].delete(id);
  inflight[kind].delete(id);
}

// Lazy single-id fetch with in-flight dedup. Two near-simultaneous menu
// opens for the same id share one network call.
export async function fetchSaved(
  kind: LibraryKind,
  id: string,
): Promise<boolean> {
  const have = cache[kind].get(id);
  if (have !== undefined) return have;
  const pending = inflight[kind].get(id);
  if (pending) return pending;

  const p = (async () => {
    try {
      let val = false;
      switch (kind) {
        case "track": {
          const out = await backend.CheckSavedTracks([id]);
          val = !!out[0];
          break;
        }
        case "album": {
          const out = await backend.CheckSavedAlbums([id]);
          val = !!out[0];
          break;
        }
        case "artist": {
          const out = await backend.CheckFollowingArtists([id]);
          val = !!out[0];
          break;
        }
        case "playlist": {
          val = await backend.CheckSavedPlaylist(id);
          break;
        }
      }
      cache[kind].set(id, val);
      return val;
    } finally {
      inflight[kind].delete(id);
    }
  })();
  inflight[kind].set(id, p);
  return p;
}

// Bulk pre-populate. Used by Library "Liked Songs" — every track that
// appears in /v1/me/tracks is by definition saved, so we mark them all
// at once on page-load and skip the per-id contains roundtrip.
export function preloadAsSaved(kind: LibraryKind, ids: string[]): void {
  for (const id of ids) cache[kind].set(id, true);
}
