import { Call } from "@wailsio/runtime";
import type {
  AccountProfile,
  Album,
  AlbumsPage,
  Artist,
  Lyrics,
  PlaybackState,
  PlayRequest,
  Playlist,
  PlaylistTrack,
  Queue,
  RepeatState,
  SavedTracksPage,
  SearchKind,
  SearchResults,
  Track,
} from "../types/spotify";
import type {
  CacheStats,
  SessionStatePayload,
  Settings,
  UpdateInfo,
} from "../types/ui";

// Typed wrappers around Call.ByName for every aria.fm/app.App method.
// Mirrors wbit's pattern: this module is the ONLY place that calls
// Call.ByName directly. Pages/components import these wrappers.

const APP = "aria.fm/app.App";

export async function GetVersion(): Promise<string> {
  return Call.ByName(`${APP}.GetVersion`);
}

export async function GetAccountProfile(): Promise<AccountProfile> {
  return Call.ByName(`${APP}.GetAccountProfile`);
}

// True when the binary is package-manager-managed (system prefix or
// non-writable dir) — the self-updater is disabled there.
export async function IsManagedInstall(): Promise<boolean> {
  return Call.ByName(`${APP}.IsManagedInstall`);
}

export async function CheckForUpdate(): Promise<UpdateInfo> {
  return Call.ByName(`${APP}.CheckForUpdate`);
}

// Downloads the release asset and swaps it over the running binary;
// takes effect on next launch.
export async function ApplyUpdate(downloadUrl: string): Promise<void> {
  return Call.ByName(`${APP}.ApplyUpdate`, downloadUrl);
}

export async function SetAutoCheckUpdates(on: boolean): Promise<void> {
  return Call.ByName(`${APP}.SetAutoCheckUpdates`, on);
}

export async function SignIn(): Promise<void> {
  return Call.ByName(`${APP}.SignIn`);
}

export async function SignOut(): Promise<void> {
  return Call.ByName(`${APP}.SignOut`);
}

export async function IsSignedIn(): Promise<boolean> {
  return Call.ByName(`${APP}.IsSignedIn`);
}

export async function GetSessionState(): Promise<SessionStatePayload> {
  return Call.ByName(`${APP}.GetSessionState`);
}

export async function RetryConnect(): Promise<void> {
  return Call.ByName(`${APP}.RetryConnect`);
}

export async function GetCacheStats(): Promise<CacheStats> {
  return Call.ByName(`${APP}.GetCacheStats`);
}

export async function GetSettings(): Promise<Settings> {
  return Call.ByName(`${APP}.GetSettings`);
}

export async function SettingsPath(): Promise<string> {
  return Call.ByName(`${APP}.SettingsPath`);
}

export async function UpdateCacheLimit(bytes: number): Promise<void> {
  return Call.ByName(`${APP}.UpdateCacheLimit`, bytes);
}

export async function ClearCache(): Promise<void> {
  return Call.ByName(`${APP}.ClearCache`);
}

export async function GetCurrentTrack(): Promise<Track | null> {
  return Call.ByName(`${APP}.GetCurrentTrack`);
}

export async function GetPlaybackState(): Promise<PlaybackState | null> {
  return Call.ByName(`${APP}.GetPlaybackState`);
}

export async function Pause(): Promise<void> {
  return Call.ByName(`${APP}.Pause`);
}

export async function Resume(): Promise<void> {
  return Call.ByName(`${APP}.Resume`);
}

export async function Play(req: PlayRequest): Promise<void> {
  return Call.ByName(`${APP}.Play`, req);
}

export async function PlayFromLibrary(trackUri: string): Promise<void> {
  return Call.ByName(`${APP}.PlayFromLibrary`, trackUri);
}

// Turn shuffle on and start the Liked Songs collection from a random
// position. Backs the Library page's Shuffle button.
export async function ShuffleLibrary(): Promise<void> {
  return Call.ByName(`${APP}.ShuffleLibrary`);
}

export async function Seek(positionMs: number): Promise<void> {
  return Call.ByName(`${APP}.Seek`, positionMs);
}

export async function SetVolume(percent: number): Promise<void> {
  return Call.ByName(`${APP}.SetVolume`, percent);
}

export async function Next(): Promise<void> {
  return Call.ByName(`${APP}.Next`);
}

export async function Previous(): Promise<void> {
  return Call.ByName(`${APP}.Previous`);
}

export async function SetRepeat(state: RepeatState): Promise<void> {
  return Call.ByName(`${APP}.SetRepeat`, state);
}

export async function SetShuffle(on: boolean): Promise<void> {
  return Call.ByName(`${APP}.SetShuffle`, on);
}

export async function GetSavedTracks(
  limit: number,
  offset: number,
): Promise<SavedTracksPage> {
  return Call.ByName(`${APP}.GetSavedTracks`, limit, offset);
}

// Whole-library loaders — the backend pages these concurrently (albums,
// playlists) or walks the cursor (artists) and returns the full list in one
// call, so the frontend no longer chains a page per bridge round-trip.
export async function GetMyPlaylistsAll(): Promise<Playlist[]> {
  return Call.ByName(`${APP}.GetMyPlaylistsAll`);
}

export async function GetSavedAlbumsAll(): Promise<Album[]> {
  return Call.ByName(`${APP}.GetSavedAlbumsAll`);
}

export async function GetFollowedArtistsAll(): Promise<Artist[]> {
  return Call.ByName(`${APP}.GetFollowedArtistsAll`);
}

export async function GetPlaylist(id: string): Promise<Playlist> {
  return Call.ByName(`${APP}.GetPlaylist`, id);
}

// Signed-in user's Spotify ID — used to detect owned playlists.
export async function GetCurrentUserID(): Promise<string> {
  return Call.ByName(`${APP}.GetCurrentUserID`);
}

export async function AddTracksToPlaylist(
  playlistId: string,
  uris: string[],
): Promise<void> {
  return Call.ByName(`${APP}.AddTracksToPlaylist`, playlistId, uris);
}

export async function CreatePlaylist(
  name: string,
  description: string,
): Promise<Playlist> {
  return Call.ByName(`${APP}.CreatePlaylist`, name, description);
}

export async function ChangePlaylistDetails(
  playlistId: string,
  name: string,
  description: string,
  isPublic: boolean,
): Promise<void> {
  return Call.ByName(
    `${APP}.ChangePlaylistDetails`,
    playlistId,
    name,
    description,
    isPublic,
  );
}

// Fetch every remaining playlist track from `offset` up to `total` in one
// call. The backend fetches the pages concurrently, so the frontend no
// longer chains one page per bridge round-trip. `total` is the known
// Playlist.Tracks.Total.
export async function GetPlaylistTracksAll(
  id: string,
  offset: number,
  total: number,
): Promise<PlaylistTrack[]> {
  return Call.ByName(`${APP}.GetPlaylistTracksAll`, id, offset, total);
}

export async function GetAlbum(id: string): Promise<Album> {
  return Call.ByName(`${APP}.GetAlbum`, id);
}

// Fetch every remaining album track from `offset` to the end in one call.
// The backend fetches the parent album once and the remaining pages
// concurrently.
export async function GetAlbumTracksAll(
  id: string,
  offset: number,
): Promise<Track[]> {
  return Call.ByName(`${APP}.GetAlbumTracksAll`, id, offset);
}

export async function GetArtist(id: string): Promise<Artist> {
  return Call.ByName(`${APP}.GetArtist`, id);
}

// Monthly-listener count via Spotify's pathfinder GraphQL (needs a live
// librespot session). Rejects when unavailable (no session / stale query
// hash) — callers should fall back to follower count.
export async function GetArtistMonthlyListeners(id: string): Promise<number> {
  return Call.ByName(`${APP}.GetArtistMonthlyListeners`, id);
}

// Batch up to 50 artist ids in one Spotify call. Used by the warm queue
// to keep eager prefetching under the per-app rate limit. Returns a
// parallel array (one Artist per id, in the same order).
export async function GetArtists(ids: string[]): Promise<Artist[]> {
  return Call.ByName(`${APP}.GetArtists`, ids);
}

// Batch up to 20 album ids. Cap is lower than artists' 50 because the
// /v1/albums endpoint inlines the track list for each album.
export async function GetAlbums(ids: string[]): Promise<Album[]> {
  return Call.ByName(`${APP}.GetAlbums`, ids);
}

export async function GetArtistTopTracks(id: string): Promise<Track[]> {
  return Call.ByName(`${APP}.GetArtistTopTracks`, id);
}

// GetLocalVolume returns the persisted local-playback volume (0-100).
// Use this — not PlaybackState.Device.VolumePercent — to drive the
// volume slider. The Web API value is the Spotify-cloud-side volume,
// which Aria pins to 100% per session so PCM arrives at full level.
export async function GetLocalVolume(): Promise<number> {
  return Call.ByName(`${APP}.GetLocalVolume`);
}

export async function GetArtistAlbums(
  id: string,
  includeGroups: string,
  limit: number,
  offset: number,
): Promise<AlbumsPage> {
  return Call.ByName(
    `${APP}.GetArtistAlbums`,
    id,
    includeGroups,
    limit,
    offset,
  );
}

export async function Search(
  query: string,
  kinds: SearchKind[],
  limit: number,
  offset: number,
): Promise<SearchResults> {
  return Call.ByName(`${APP}.Search`, query, kinds, limit, offset);
}

export async function GetQueue(): Promise<Queue | null> {
  return Call.ByName(`${APP}.GetQueue`);
}

export async function AddToQueue(uri: string): Promise<void> {
  return Call.ByName(`${APP}.AddToQueue`, uri);
}

export async function GetLyrics(trackUri: string): Promise<Lyrics | null> {
  return Call.ByName(`${APP}.GetLyrics`, trackUri);
}

// === Library / saved-state mutations (M2.X right-click context menus) ===
// CheckSavedX takes an array of ids and returns a parallel array of
// booleans. Save / Remove / Follow / Unfollow are write-only. Spotify
// caps batches at 50 (tracks, artist follow), 20 (albums); the playlist
// helpers act on a single id (follow == "save to library").

export async function CheckSavedTracks(ids: string[]): Promise<boolean[]> {
  return Call.ByName(`${APP}.CheckSavedTracks`, ids);
}

export async function SaveTracks(ids: string[]): Promise<void> {
  return Call.ByName(`${APP}.SaveTracks`, ids);
}

export async function RemoveSavedTracks(ids: string[]): Promise<void> {
  return Call.ByName(`${APP}.RemoveSavedTracks`, ids);
}

export async function CheckSavedAlbums(ids: string[]): Promise<boolean[]> {
  return Call.ByName(`${APP}.CheckSavedAlbums`, ids);
}

export async function SaveAlbums(ids: string[]): Promise<void> {
  return Call.ByName(`${APP}.SaveAlbums`, ids);
}

export async function RemoveSavedAlbums(ids: string[]): Promise<void> {
  return Call.ByName(`${APP}.RemoveSavedAlbums`, ids);
}

export async function CheckFollowingArtists(
  ids: string[],
): Promise<boolean[]> {
  return Call.ByName(`${APP}.CheckFollowingArtists`, ids);
}

export async function FollowArtists(ids: string[]): Promise<void> {
  return Call.ByName(`${APP}.FollowArtists`, ids);
}

export async function UnfollowArtists(ids: string[]): Promise<void> {
  return Call.ByName(`${APP}.UnfollowArtists`, ids);
}

export async function CheckSavedPlaylist(playlistId: string): Promise<boolean> {
  return Call.ByName(`${APP}.CheckSavedPlaylist`, playlistId);
}

export async function FollowPlaylist(playlistId: string): Promise<void> {
  return Call.ByName(`${APP}.FollowPlaylist`, playlistId);
}

export async function UnfollowPlaylist(playlistId: string): Promise<void> {
  return Call.ByName(`${APP}.UnfollowPlaylist`, playlistId);
}
