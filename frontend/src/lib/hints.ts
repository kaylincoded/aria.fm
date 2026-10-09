import type { Album as SdkAlbum, AlbumSummary, Artist as SdkArtist, ArtistCredit, Playlist as SdkPlaylist } from "@aria-fm/sdk";
import type { Album, Artist, Playlist } from "../types/spotify";
import { legacyAlbum, legacyArtist, legacyPlaylist } from "./legacy";

// Hint cache: partial entity projections handed from one page to the next at
// nav time, so a detail page can paint its header before the real fetch
// lands. Kept separate from entityCache (full payloads) so a partial is never
// served where the full shape is needed.

const albumHints = new Map<string, Album>();
const artistHints = new Map<string, Artist>();
const playlistHints = new Map<string, Playlist>();

const ALBUM_CAP = 100;
const ARTIST_CAP = 100;
const PLAYLIST_CAP = 60;

function trim<T>(map: Map<string, T>, cap: number) {
  while (map.size > cap) {
    const first = map.keys().next().value;
    if (!first) break;
    map.delete(first);
  }
}

// hintAlbum stashes a partial Album (id, name, images, artists at minimum)
// for the next AlbumPage mount. Call it before nav.navigate so the first
// render can read it.
//
// The cache holds legacy shapes because the pages that read it are still
// legacy (aria.fm-lf48.3.4); SDK entities are converted on the way in.
export function hintAlbum(album: Album | SdkAlbum | AlbumSummary): void {
  if ("$typeName" in album) album = legacyAlbum(album);
  albumHints.set(album.id, album);
  trim(albumHints, ALBUM_CAP);
}

export function hintArtist(artist: Artist | SdkArtist | ArtistCredit): void {
  if ("$typeName" in artist) artist = legacyArtist(artist);
  artistHints.set(artist.id, artist);
  trim(artistHints, ARTIST_CAP);
}

export function hintPlaylist(playlist: Playlist | SdkPlaylist): void {
  if ("$typeName" in playlist) playlist = legacyPlaylist(playlist);
  playlistHints.set(playlist.id, playlist);
  trim(playlistHints, PLAYLIST_CAP);
}

export function peekAlbumHint(id: string): Album | undefined {
  return albumHints.get(id);
}

export function peekArtistHint(id: string): Artist | undefined {
  return artistHints.get(id);
}

export function peekPlaylistHint(id: string): Playlist | undefined {
  return playlistHints.get(id);
}

// One-shot "scroll to this track" hand-off for AlbumPage, set by surfaces
// that navigate to a TRACK rather than an album (palette track rows). The
// destination consumes it once; without a pending hint AlbumPage falls back
// to centering the currently-playing track.
let focusTrack: { albumId: string; uri: string } | null = null;

export function hintFocusTrack(albumId: string, uri: string): void {
  focusTrack = { albumId, uri };
}

export function takeFocusTrack(albumId: string): string | undefined {
  if (focusTrack?.albumId !== albumId) return undefined;
  const uri = focusTrack.uri;
  focusTrack = null;
  return uri;
}
