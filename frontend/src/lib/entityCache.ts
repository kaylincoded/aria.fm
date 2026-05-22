import * as backend from "./backend";
import type { Album, Artist } from "../types/spotify";

// In-flight + memoised cache for the entity-detail backend calls. Sized
// big enough that nav A → B → back-to-A skips the Wails RPC + Web API
// roundtrip entirely (~150-400ms each). Spotify metadata is effectively
// immutable for the entities we cache here, so no TTL — entries live
// for the session.
//
// Capacity bounds memory: ~50 albums × ~5KB metadata each ≈ 250KB.
// Negligible.

const ALBUM_CAP = 80;
const ARTIST_CAP = 80;

const albumCache = new Map<string, Promise<Album>>();
const artistCache = new Map<string, Promise<Artist>>();

function promoteAndTrim<T>(map: Map<string, T>, key: string, cap: number) {
  // Move-to-end keeps Map's insertion order as MRU order. Trim from the
  // front (oldest) once we exceed cap.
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

export function getAlbumCached(id: string): Promise<Album> {
  const hit = albumCache.get(id);
  if (hit) {
    promoteAndTrim(albumCache, id, ALBUM_CAP);
    return hit;
  }
  const p = backend.GetAlbum(id);
  albumCache.set(id, p);
  promoteAndTrim(albumCache, id, ALBUM_CAP);
  // On rejection, evict so a subsequent visit retries rather than
  // re-serving the failure.
  p.catch(() => {
    if (albumCache.get(id) === p) albumCache.delete(id);
  });
  return p;
}

export function getArtistCached(id: string): Promise<Artist> {
  const hit = artistCache.get(id);
  if (hit) {
    promoteAndTrim(artistCache, id, ARTIST_CAP);
    return hit;
  }
  const p = backend.GetArtist(id);
  artistCache.set(id, p);
  promoteAndTrim(artistCache, id, ARTIST_CAP);
  p.catch(() => {
    if (artistCache.get(id) === p) artistCache.delete(id);
  });
  return p;
}

// warmAlbum / warmArtist fire-and-forget prefetch. Use on hover or
// adjacent surfaces where the entity might be clicked next.
export function warmAlbum(id: string): void {
  void getAlbumCached(id);
}
export function warmArtist(id: string): void {
  void getArtistCached(id);
}

// primeAlbum / primeArtist seed the cache with data already in hand —
// e.g. listing endpoints return Album projections that are complete
// enough to skip a follow-up GetAlbum for the header pass. Detail pages
// can still re-fetch in the background to fill any missing fields
// (Tracks, Genres, Label).
export function primeAlbum(album: Album): void {
  albumCache.set(album.id, Promise.resolve(album));
  promoteAndTrim(albumCache, album.id, ALBUM_CAP);
}

export function primeArtist(artist: Artist): void {
  artistCache.set(artist.id, Promise.resolve(artist));
  promoteAndTrim(artistCache, artist.id, ARTIST_CAP);
}

// invalidate is the escape hatch for surfaces that need fresh data
// (e.g. after Save/Unsave or Follow/Unfollow flows in M2.4+).
export function invalidateAlbum(id: string): void {
  albumCache.delete(id);
}
export function invalidateArtist(id: string): void {
  artistCache.delete(id);
}
