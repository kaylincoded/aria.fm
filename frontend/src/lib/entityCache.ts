import * as backend from "./backend";
import { prefetchAlbumCovers, prefetchArtistImages } from "./imageCache";
import type { Album, Artist, Playlist } from "../types/spotify";

// Session-scoped cache for entity-detail fetches. Two maps per type: values
// (resolved entities, readable synchronously via peekX() for first paint) and
// pending (in-flight promises, for dedup). Detail pages fall back from
// peekX() to peekXHint() to a skeleton.

const ALBUM_CAP = 80;
const ARTIST_CAP = 80;
const PLAYLIST_CAP = 40;

const albumValues = new Map<string, Album>();
const albumPending = new Map<string, Promise<Album>>();
const artistValues = new Map<string, Artist>();
const artistPending = new Map<string, Promise<Artist>>();
const playlistValues = new Map<string, Playlist>();
const playlistPending = new Map<string, Promise<Playlist>>();

function promoteAndTrim<T>(map: Map<string, T>, key: string, cap: number) {
  const v = map.get(key);
  if (v !== undefined) {
    map.delete(key);
    map.set(key, v);
  }
  while (map.size > cap) {
    const first = map.keys().next().value;
    if (!first) break;
    map.delete(first);
  }
}

export function peekAlbum(id: string): Album | undefined {
  return albumValues.get(id);
}

export function peekArtist(id: string): Artist | undefined {
  return artistValues.get(id);
}

export function peekPlaylist(id: string): Playlist | undefined {
  return playlistValues.get(id);
}

export function getAlbumCached(id: string): Promise<Album> {
  const cached = albumValues.get(id);
  if (cached) {
    promoteAndTrim(albumValues, id, ALBUM_CAP);
    return Promise.resolve(cached);
  }
  const pending = albumPending.get(id);
  if (pending) return pending;
  const p = backend.GetAlbum(id).then((a) => {
    albumValues.set(a.id, a);
    promoteAndTrim(albumValues, a.id, ALBUM_CAP);
    albumPending.delete(id);
    return a;
  });
  albumPending.set(id, p);
  // On rejection, evict so subsequent visits retry rather than re-serving
  // the failure.
  p.catch(() => {
    if (albumPending.get(id) === p) albumPending.delete(id);
  });
  return p;
}

export function getArtistCached(id: string): Promise<Artist> {
  const cached = artistValues.get(id);
  if (cached) {
    promoteAndTrim(artistValues, id, ARTIST_CAP);
    return Promise.resolve(cached);
  }
  const pending = artistPending.get(id);
  if (pending) return pending;
  const p = backend.GetArtist(id).then((a) => {
    artistValues.set(a.id, a);
    promoteAndTrim(artistValues, a.id, ARTIST_CAP);
    artistPending.delete(id);
    return a;
  });
  artistPending.set(id, p);
  p.catch(() => {
    if (artistPending.get(id) === p) artistPending.delete(id);
  });
  return p;
}

// Playlists aren't warm-prefetched, so this cache fills on PlaylistPage
// mount and serves back-button revisits.
export function getPlaylistCached(id: string): Promise<Playlist> {
  const cached = playlistValues.get(id);
  if (cached) {
    promoteAndTrim(playlistValues, id, PLAYLIST_CAP);
    return Promise.resolve(cached);
  }
  const pending = playlistPending.get(id);
  if (pending) return pending;
  const p = backend.GetPlaylist(id).then((pl) => {
    playlistValues.set(pl.id, pl);
    promoteAndTrim(playlistValues, pl.id, PLAYLIST_CAP);
    playlistPending.delete(id);
    return pl;
  });
  playlistPending.set(id, p);
  p.catch(() => {
    if (playlistPending.get(id) === p) playlistPending.delete(id);
  });
  return p;
}

// warmAlbum / warmArtist fire-and-forget prefetch, called on TrackRow mount so
// visible rows' artists/albums are cached before the user can click.
//
// They go through a debounced batch queue: one request per id would hit
// Spotify's per-app rate limit on a large library. The queue coalesces into
// /v1/artists?ids= and /v1/albums?ids= and skips cached or pending ids.

// Pending queues. Ids are popped in chunks every FLUSH_DELAY_MS.
const artistQueue = new Set<string>();
const albumQueue = new Set<string>();
const ARTIST_BATCH_CAP = 50; // Spotify cap per /v1/artists?ids= call.
const ALBUM_BATCH_CAP = 20; // Spotify cap per /v1/albums?ids= call.
const FLUSH_DELAY_MS = 120; // Roughly the time it takes the UI to settle after a scroll burst.

let artistFlushTimer: number | null = null;
let albumFlushTimer: number | null = null;

function scheduleArtistFlush() {
  if (artistFlushTimer !== null) return;
  artistFlushTimer = window.setTimeout(() => {
    artistFlushTimer = null;
    void flushArtistQueue();
  }, FLUSH_DELAY_MS);
}

function scheduleAlbumFlush() {
  if (albumFlushTimer !== null) return;
  albumFlushTimer = window.setTimeout(() => {
    albumFlushTimer = null;
    void flushAlbumQueue();
  }, FLUSH_DELAY_MS);
}

async function flushArtistQueue() {
  if (artistQueue.size === 0) return;
  const ids = [...artistQueue].slice(0, ARTIST_BATCH_CAP);
  for (const id of ids) artistQueue.delete(id);
  // Re-schedule if there's overflow so big bursts drain over time.
  if (artistQueue.size > 0) scheduleArtistFlush();
  // Each id gets an in-flight promise so concurrent getArtistCached calls
  // dedup against this batch.
  let resolveBatch: (artists: Artist[]) => void;
  let rejectBatch: (err: unknown) => void;
  const batchP = new Promise<Artist[]>((res, rej) => {
    resolveBatch = res;
    rejectBatch = rej;
  });
  for (const id of ids) {
    if (artistValues.has(id) || artistPending.has(id)) continue;
    const p = batchP.then((arr) => {
      const found = arr.find((a) => a && a.id === id);
      if (!found) throw new Error(`warm: artist ${id} missing from batch`);
      artistValues.set(found.id, found);
      promoteAndTrim(artistValues, found.id, ARTIST_CAP);
      artistPending.delete(id);
      return found;
    });
    artistPending.set(id, p);
    p.catch(() => {
      if (artistPending.get(id) === p) artistPending.delete(id);
    });
  }
  try {
    const artists = await backend.GetArtists(ids);
    resolveBatch!(artists);
    for (const a of artists) {
      if (a) prefetchArtistImages(a);
    }
  } catch (err) {
    rejectBatch!(err);
  }
}

async function flushAlbumQueue() {
  if (albumQueue.size === 0) return;
  const ids = [...albumQueue].slice(0, ALBUM_BATCH_CAP);
  for (const id of ids) albumQueue.delete(id);
  if (albumQueue.size > 0) scheduleAlbumFlush();
  let resolveBatch: (albums: Album[]) => void;
  let rejectBatch: (err: unknown) => void;
  const batchP = new Promise<Album[]>((res, rej) => {
    resolveBatch = res;
    rejectBatch = rej;
  });
  for (const id of ids) {
    if (albumValues.has(id) || albumPending.has(id)) continue;
    const p = batchP.then((arr) => {
      const found = arr.find((a) => a && a.id === id);
      if (!found) throw new Error(`warm: album ${id} missing from batch`);
      albumValues.set(found.id, found);
      promoteAndTrim(albumValues, found.id, ALBUM_CAP);
      albumPending.delete(id);
      return found;
    });
    albumPending.set(id, p);
    p.catch(() => {
      if (albumPending.get(id) === p) albumPending.delete(id);
    });
  }
  try {
    const albums = await backend.GetAlbums(ids);
    resolveBatch!(albums);
    for (const a of albums) {
      if (a) prefetchAlbumCovers(a);
    }
  } catch (err) {
    rejectBatch!(err);
  }
}

export function warmAlbum(id: string): void {
  if (albumValues.has(id) || albumPending.has(id)) return;
  albumQueue.add(id);
  scheduleAlbumFlush();
}

export function warmArtist(id: string): void {
  if (artistValues.has(id) || artistPending.has(id)) return;
  artistQueue.add(id);
  scheduleArtistFlush();
}

// primeAlbum / primeArtist seed the value cache with data already in
// hand — e.g. listing endpoints that return rich-enough projections to
// skip a follow-up GetAlbum for the header pass.
export function primeAlbum(album: Album): void {
  albumValues.set(album.id, album);
  promoteAndTrim(albumValues, album.id, ALBUM_CAP);
}

export function primeArtist(artist: Artist): void {
  artistValues.set(artist.id, artist);
  promoteAndTrim(artistValues, artist.id, ARTIST_CAP);
}

// invalidate escape hatches for Save/Unsave or Follow/Unfollow flows.
export function invalidateAlbum(id: string): void {
  albumValues.delete(id);
  albumPending.delete(id);
}
export function invalidateArtist(id: string): void {
  artistValues.delete(id);
  artistPending.delete(id);
}
