// In-process cache of "is X in the user's library / followed" booleans,
// keyed by Spotify ID per entity kind, so menus can pick "Save" vs "Remove"
// synchronously. An unknown id (undefined) renders as "Save" and triggers a
// background fetchSaved(). Writes set the cache optimistically and
// invalidate on backend error.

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

// Coarse, app-wide subscription: any mutation fires every listener, so an
// open menu updates live as a fetch resolves. Listeners are few, so it isn't
// sliced by kind or id.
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
      console.error("librarySet listener threw:", err);
    }
  }
}

export function isSaved(kind: LibraryKind, id: string): boolean | undefined {
  return cache[kind].get(id);
}

export function setSaved(kind: LibraryKind, id: string, val: boolean): void {
  const prev = cache[kind].get(id);
  cache[kind].set(id, val);
  if (prev !== val) notify();
}

export function invalidate(kind: LibraryKind, id: string): void {
  const had = cache[kind].has(id);
  cache[kind].delete(id);
  inflight[kind].delete(id);
  if (had) notify();
}

// toggleSavedTrack flips a track's Liked Songs membership: optimistic cache
// flip first (every LikeButton reacts immediately), then the API call;
// invalidate + rethrow on failure so callers can toast and the next read
// re-fetches truth. Shared by LikeButton and the Ctrl/⌘+S shortcut.
export async function toggleSavedTrack(trackId: string): Promise<boolean> {
  const cur = isSaved("track", trackId) ?? false;
  setSaved("track", trackId, !cur);
  try {
    if (cur) {
      await backend.RemoveSavedTracks([trackId]);
    } else {
      await backend.SaveTracks([trackId]);
    }
  } catch (e) {
    invalidate("track", trackId);
    throw e;
  }
  return !cur;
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
      const prev = cache[kind].get(id);
      cache[kind].set(id, val);
      if (prev !== val) notify();
      return val;
    } finally {
      inflight[kind].delete(id);
    }
  })();
  inflight[kind].set(id, p);
  return p;
}

// ensureKnownTrack lazily resolves a track's saved-state, coalescing requests
// within a short window into batched CheckSavedTracks calls (50 ids each),
// so a page mounting many LikeButtons makes one or two calls.
const trackCheckQueue = new Set<string>();
let trackCheckTimer: number | null = null;

export function ensureKnownTrack(id: string): void {
  if (cache.track.get(id) !== undefined) return;
  trackCheckQueue.add(id);
  if (trackCheckTimer === null) {
    trackCheckTimer = window.setTimeout(flushTrackChecks, 50);
  }
}

async function flushTrackChecks(): Promise<void> {
  trackCheckTimer = null;
  const pending = [...trackCheckQueue].filter(
    (id) => cache.track.get(id) === undefined,
  );
  trackCheckQueue.clear();
  if (pending.length === 0) return;

  for (let i = 0; i < pending.length; i += 50) {
    const chunk = pending.slice(i, i + 50);
    try {
      const res = await backend.CheckSavedTracks(chunk);
      let changed = false;
      chunk.forEach((id, idx) => {
        const v = !!res[idx];
        if (cache.track.get(id) !== v) {
          cache.track.set(id, v);
          changed = true;
        }
      });
      if (changed) notify();
    } catch {
      // Leave these unknown; the next ensureKnownTrack re-queues them.
    }
  }
}

// Bulk pre-populate, e.g. from Liked Songs: every track in /v1/me/tracks is
// saved by definition, so no contains call is needed.
export function preloadAsSaved(kind: LibraryKind, ids: string[]): void {
  let changed = false;
  for (const id of ids) {
    if (cache[kind].get(id) !== true) {
      cache[kind].set(id, true);
      changed = true;
    }
  }
  if (changed) notify();
}
