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

// Coarse, app-wide subscription. Any mutation (set / invalidate /
// preload / fetchSaved resolution) fires every listener — the open
// context-menu uses this to re-render its label/checkmark live as the
// background contains-fetch resolves, instead of showing "Save to…"
// until the user closes + reopens. Listeners are cheap (single-menu
// component at a time) so we don't bother slicing by kind/id.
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
      // Don't let a misbehaving listener block the others.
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

// ensureKnownTrack lazily resolves a track's saved-state, but coalesces
// requests made within a short window into a single batched
// CheckSavedTracks call (Spotify accepts 50 ids per call). This is what
// the per-row LikeButton uses: an album or search page mounting 50 rows
// at once turns into one or two contains calls instead of 50 singles.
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

// Bulk pre-populate. Used by Library "Liked Songs" — every track that
// appears in /v1/me/tracks is by definition saved, so we mark them all
// at once on page-load and skip the per-id contains roundtrip.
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
