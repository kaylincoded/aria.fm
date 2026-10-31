import { rpc } from "./rpc";
import type { ReachStatePayload } from "./reachability";
import type {
  AccountProfile,
  Album,
  AlbumsPage,
  Artist,
  Lyrics,
  TrackCredits,
  PlaybackState,
  PlayRequest,
  Playlist,
  PlaylistTrack,
  Queue,
  RepeatState,
  SavedTrack,
  SavedTracksPage,
  StationView,
  Track,
} from "../types/spotify";
import type {
  CacheStats,
  EQPreset,
  AutoplayMode,
  HotkeyHintMode,
  InstallSource,
  SessionStatePayload,
  Settings,
  UpdateChannel,
  UpdateInfo,
  WhatsNewNotes,
  NormalisationMode,
} from "../types/ui";
import { fromJson, type JsonValue } from "@bufbuild/protobuf";
import { SearchResponseSchema, type SearchResponse } from "@aria-fm/sdk";
import type { SearchKind } from "./searchResults";

// Typed wrappers around rpc() for every aria.fm/app.App method. This module
// is the only place that calls rpc directly.

export async function GetVersion(): Promise<string> {
  return rpc<string>("GetVersion");
}

export async function GetAccountProfile(): Promise<AccountProfile> {
  return rpc<AccountProfile>("GetAccountProfile");
}

// True when the binary is package-manager-managed (system prefix or
// non-writable dir) — the self-updater is disabled there.
export async function IsManagedInstall(): Promise<boolean> {
  return rpc<boolean>("IsManagedInstall");
}

// The channel this install follows: the one chosen in Preferences, else the
// one its build came from (aria.fm-pekr.2).
export async function GetUpdateChannel(): Promise<UpdateChannel> {
  return rpc<UpdateChannel>("GetUpdateChannel");
}

// Persists the channel and checks again on it.
export async function SetUpdateChannel(channel: UpdateChannel): Promise<void> {
  return rpc<void>("SetUpdateChannel", [channel]);
}

// Who installed this copy when the app did not (aria.fm-pekr.8).
export async function GetInstallSource(): Promise<InstallSource> {
  return rpc<InstallSource>("GetInstallSource");
}

export async function CheckForUpdate(): Promise<UpdateInfo> {
  return rpc<UpdateInfo>("CheckForUpdate");
}

// Downloads and applies the release asset: on unix a binary swap that takes
// effect next launch, on Windows a launched installer (UpdateInfo.method).
export async function ApplyUpdate(downloadUrl: string): Promise<void> {
  return rpc<void>("ApplyUpdate", [downloadUrl]);
}

export async function SetHotkeyHints(mode: HotkeyHintMode): Promise<void> {
  return rpc<void>("SetHotkeyHints", [mode]);
}

// The selected palette (aria.fm-dxxs). Go validates the shape and not the
// slug, so a reference this build cannot resolve is stored and then falls
// back visibly at apply time rather than being refused here.
export async function SetTheme(ref: string): Promise<void> {
  return rpc<void>("SetTheme", [ref]);
}

// Whether Spotify keeps playing similar tracks once a context runs out.
// Restarts the librespot session to apply, which resumes where it was
// (aria.fm-bq4w).
export async function SetAutoplay(mode: AutoplayMode): Promise<void> {
  return rpc<void>("SetAutoplay", [mode]);
}

export async function SetNormalisation(mode: NormalisationMode): Promise<void> {
  return rpc<void>("SetNormalisation", [mode]);
}

export async function SetAutoCheckUpdates(on: boolean): Promise<void> {
  return rpc<void>("SetAutoCheckUpdates", [on]);
}

// What's New (aria.fm-7lx1). GetWhatsNew returns the running version's notes,
// or null when none were authored. PendingWhatsNew is the auto-show gate:
// null unless the toggle is on, this version has notes, and it hasn't been seen.
export async function GetWhatsNew(): Promise<WhatsNewNotes | null> {
  return rpc<WhatsNewNotes | null>("GetWhatsNew");
}

export async function PendingWhatsNew(): Promise<WhatsNewNotes | null> {
  return rpc<WhatsNewNotes | null>("PendingWhatsNew");
}

// Records the running version as seen so the modal fires once per
// version. Called on every dismiss path (escape, click-outside, close).
export async function DismissWhatsNew(): Promise<void> {
  return rpc<void>("DismissWhatsNew");
}

export async function SetWhatsNewAutoShow(on: boolean): Promise<void> {
  return rpc<void>("SetWhatsNewAutoShow", [on]);
}

export async function SignIn(): Promise<void> {
  return rpc<void>("SignIn");
}

export async function SignOut(): Promise<void> {
  return rpc<void>("SignOut");
}

export async function IsSignedIn(): Promise<boolean> {
  return rpc<boolean>("IsSignedIn");
}

export async function GetSessionState(): Promise<SessionStatePayload> {
  return rpc<SessionStatePayload>("GetSessionState");
}

// The reachability axis, read on mount for the same reason GetSessionState
// is: a reach:state emitted before the listener attached is gone, and an app
// that loads mid-outage must not open claiming health (aria.fm-o8dt).
export async function GetReachState(): Promise<ReachStatePayload> {
  return rpc<ReachStatePayload>("GetReachState");
}

export async function RetryConnect(): Promise<void> {
  return rpc<void>("RetryConnect");
}

export async function GetCacheStats(): Promise<CacheStats> {
  return rpc<CacheStats>("GetCacheStats");
}

export async function GetSettings(): Promise<Settings> {
  return rpc<Settings>("GetSettings");
}

export async function SettingsPath(): Promise<string> {
  return rpc<string>("SettingsPath");
}

export async function UpdateCacheLimit(bytes: number): Promise<void> {
  return rpc<void>("UpdateCacheLimit", [bytes]);
}

export async function ClearCache(): Promise<void> {
  return rpc<void>("ClearCache");
}

export async function GetCurrentTrack(): Promise<Track | null> {
  return rpc<Track | null>("GetCurrentTrack");
}

export async function GetPlaybackState(): Promise<PlaybackState | null> {
  return rpc<PlaybackState | null>("GetPlaybackState");
}

// The state the backend is already holding, with no round-trip to Spotify.
// Used to seed a cold load: playback:state is only emitted on a CHANGE, so a
// client that connects between changes is never told anything (aria.fm-31dr).
export async function CurrentPlaybackSnapshot(): Promise<PlaybackState | null> {
  return rpc<PlaybackState | null>("CurrentPlaybackSnapshot");
}

export async function Pause(): Promise<void> {
  return rpc<void>("Pause");
}

export async function Resume(): Promise<void> {
  return rpc<void>("Resume");
}

export async function Play(req: PlayRequest): Promise<void> {
  return rpc<void>("Play", [req]);
}

export async function PlayFromLibrary(trackUri: string): Promise<void> {
  return rpc<void>("PlayFromLibrary", [trackUri]);
}

// Start playing the queue from one of its rows: that track, then everything
// the queue held behind it (aria.fm-bq4w).
export async function PlayQueueAt(trackUri: string): Promise<void> {
  return rpc<void>("PlayQueueAt", [trackUri]);
}

// Start an endless radio station seeded by any entity URI
// (spotify:track|artist|album|playlist:ID). The backend resolves the
// station, plays the first batch, and tops up the queue as it drains.
export async function StartRadio(seedUri: string): Promise<void> {
  return rpc<void>("StartRadio", [seedUri]);
}

// Resolve a browsable snapshot of a radio station without playing it —
// backs the "Go to radio" page. Point-in-time: the station is dynamic.
export async function GetStation(seedUri: string): Promise<StationView> {
  return rpc<StationView>("GetStation", [seedUri]);
}

// Seed URI of the currently-playing radio station, or "" when none is
// active. Used on load to restore the RADIO indicator.
export async function ActiveRadioSeed(): Promise<string> {
  return rpc<string>("ActiveRadioSeed");
}

// Play a station's displayed snapshot in the exact order shown, continuing
// it endlessly. Used by the station page's Play button so what plays matches
// the on-screen list (StartRadio would resolve a differently-ordered batch).
export async function PlayStation(
  seedUri: string,
  trackUris: string[],
): Promise<void> {
  return rpc<void>("PlayStation", [seedUri, trackUris]);
}

// Turn shuffle on and start the Liked Songs collection from a random
// position. Backs the Library page's Shuffle button.
export async function ShuffleLibrary(): Promise<void> {
  return rpc<void>("ShuffleLibrary");
}

export async function Seek(positionMs: number): Promise<void> {
  return rpc<void>("Seek", [positionMs]);
}

export async function SetVolume(percent: number): Promise<void> {
  return rpc<void>("SetVolume", [percent]);
}

export async function Next(): Promise<void> {
  return rpc<void>("Next");
}

export async function Previous(): Promise<void> {
  return rpc<void>("Previous");
}

export async function SetRepeat(state: RepeatState): Promise<void> {
  return rpc<void>("SetRepeat", [state]);
}

export async function SetShuffle(on: boolean): Promise<void> {
  return rpc<void>("SetShuffle", [on]);
}

export async function GetSavedTracks(
  limit: number,
  offset: number,
): Promise<SavedTracksPage> {
  return rpc<SavedTracksPage>("GetSavedTracks", [limit, offset]);
}

// Whole-library loaders: the backend pages these and returns the full list
// in one call.
export async function GetSavedTracksAll(): Promise<SavedTrack[]> {
  return rpc<SavedTrack[]>("GetSavedTracksAll");
}

export async function GetMyPlaylistsAll(): Promise<Playlist[]> {
  return rpc<Playlist[]>("GetMyPlaylistsAll");
}

export async function GetSavedAlbumsAll(): Promise<Album[]> {
  return rpc<Album[]>("GetSavedAlbumsAll");
}

export async function GetFollowedArtistsAll(): Promise<Artist[]> {
  return rpc<Artist[]>("GetFollowedArtistsAll");
}

export async function GetPlaylist(id: string): Promise<Playlist> {
  return rpc<Playlist>("GetPlaylist", [id]);
}

// Signed-in user's Spotify ID — used to detect owned playlists.
export async function GetCurrentUserID(): Promise<string> {
  return rpc<string>("GetCurrentUserID");
}

export async function AddTracksToPlaylist(
  playlistId: string,
  uris: string[],
): Promise<void> {
  return rpc<void>("AddTracksToPlaylist", [playlistId, uris]);
}

export async function CreatePlaylist(
  name: string,
  description: string,
): Promise<Playlist> {
  return rpc<Playlist>("CreatePlaylist", [name, description]);
}

export async function ChangePlaylistDetails(
  playlistId: string,
  name: string,
  description: string,
  isPublic: boolean,
): Promise<void> {
  return rpc<void>("ChangePlaylistDetails", [
    playlistId,
    name,
    description,
    isPublic,
  ]);
}

// Fetch every remaining playlist track from `offset` up to `total` (the known
// Playlist.Tracks.Total) in one call; the backend fetches pages concurrently.
export async function GetPlaylistTracksAll(
  id: string,
  offset: number,
  total: number,
): Promise<PlaylistTrack[]> {
  return rpc<PlaylistTrack[]>("GetPlaylistTracksAll", [id, offset, total]);
}

export async function GetAlbum(id: string): Promise<Album> {
  return rpc<Album>("GetAlbum", [id]);
}

// Fetch every remaining album track from `offset` to the end in one call.
// The backend fetches the parent album once and the remaining pages
// concurrently.
export async function GetAlbumTracksAll(
  id: string,
  offset: number,
): Promise<Track[]> {
  return rpc<Track[]>("GetAlbumTracksAll", [id, offset]);
}

export async function GetArtist(id: string): Promise<Artist> {
  return rpc<Artist>("GetArtist", [id]);
}

// Monthly-listener count via Spotify's pathfinder GraphQL (needs a live
// librespot session). Rejects when unavailable (no session / stale query
// hash) — callers should fall back to follower count.
export async function GetArtistMonthlyListeners(id: string): Promise<number> {
  return rpc<number>("GetArtistMonthlyListeners", [id]);
}

// Batch up to 50 artist ids in one Spotify call. Used by the warm queue
// to keep eager prefetching under the per-app rate limit. Returns a
// parallel array (one Artist per id, in the same order).
export async function GetArtists(ids: string[]): Promise<Artist[]> {
  return rpc<Artist[]>("GetArtists", [ids]);
}

// Batch up to 20 album ids. Cap is lower than artists' 50 because the
// /v1/albums endpoint inlines the track list for each album.
export async function GetAlbums(ids: string[]): Promise<Album[]> {
  return rpc<Album[]>("GetAlbums", [ids]);
}

export async function GetArtistTopTracks(id: string): Promise<Track[]> {
  return rpc<Track[]>("GetArtistTopTracks", [id]);
}

// Related ("Fans also like") artists via the same pathfinder overview request
// as monthly listeners; the backend dedupes and caches, so this is cheap to
// fire in parallel. Never rejects: an empty result means "don't render the
// section".
export async function GetArtistRelated(id: string): Promise<Artist[]> {
  return rpc<Artist[]>("GetArtistRelated", [id]).catch(() => []);
}

// GetLocalVolume returns the persisted local-playback volume (0-100). Use
// this, not PlaybackState.Device.VolumePercent, for the volume slider: the
// cloud-side volume is pinned to 100% so PCM arrives at full level.
export async function GetLocalVolume(): Promise<number> {
  return rpc<number>("GetLocalVolume");
}

export async function GetArtistAlbums(
  id: string,
  includeGroups: string,
  limit: number,
  offset: number,
): Promise<AlbumsPage> {
  return rpc<AlbumsPage>("GetArtistAlbums", [
    id,
    includeGroups,
    limit,
    offset,
  ]);
}

// Search returns the Providers SDK's SearchResponse, sent as protojson and
// parsed with the generated schema (aria.fm-lf48.3.2). Unknown fields are
// ignored, so a newer server never breaks an older frontend.
export async function Search(
  query: string,
  kinds: SearchKind[],
  limit: number,
  offset: number,
): Promise<SearchResponse> {
  const json = await rpc<JsonValue>("Search", [query, kinds, limit, offset]);
  return fromJson(SearchResponseSchema, json, { ignoreUnknownFields: true });
}

export async function GetQueue(): Promise<Queue | null> {
  return rpc<Queue | null>("GetQueue");
}

export async function AddToQueue(uri: string): Promise<void> {
  return rpc<void>("AddToQueue", [uri]);
}

export async function GetLyrics(trackUri: string): Promise<Lyrics | null> {
  return rpc<Lyrics | null>("GetLyrics", [trackUri]);
}

// null means the track has no credits — an ordinary answer, not an error
// (aria.fm-mtcj). A thrown error means the fetch itself failed.
export async function GetTrackCredits(
  trackUri: string,
): Promise<TrackCredits | null> {
  return rpc<TrackCredits | null>("GetTrackCredits", [trackUri]);
}

// === Library / saved-state mutations ===
// CheckSavedX takes an array of ids and returns a parallel array of
// booleans. Save / Remove / Follow / Unfollow are write-only. Spotify
// caps batches at 50 (tracks, artist follow), 20 (albums); the playlist
// helpers act on a single id (follow == "save to library").

export async function CheckSavedTracks(ids: string[]): Promise<boolean[]> {
  return rpc<boolean[]>("CheckSavedTracks", [ids]);
}

export async function SaveTracks(ids: string[]): Promise<void> {
  return rpc<void>("SaveTracks", [ids]);
}

export async function RemoveSavedTracks(ids: string[]): Promise<void> {
  return rpc<void>("RemoveSavedTracks", [ids]);
}

export async function CheckSavedAlbums(ids: string[]): Promise<boolean[]> {
  return rpc<boolean[]>("CheckSavedAlbums", [ids]);
}

export async function SaveAlbums(ids: string[]): Promise<void> {
  return rpc<void>("SaveAlbums", [ids]);
}

export async function RemoveSavedAlbums(ids: string[]): Promise<void> {
  return rpc<void>("RemoveSavedAlbums", [ids]);
}

export async function CheckFollowingArtists(
  ids: string[],
): Promise<boolean[]> {
  return rpc<boolean[]>("CheckFollowingArtists", [ids]);
}

export async function FollowArtists(ids: string[]): Promise<void> {
  return rpc<void>("FollowArtists", [ids]);
}

export async function UnfollowArtists(ids: string[]): Promise<void> {
  return rpc<void>("UnfollowArtists", [ids]);
}

export async function CheckSavedPlaylist(playlistId: string): Promise<boolean> {
  return rpc<boolean>("CheckSavedPlaylist", [playlistId]);
}

export async function FollowPlaylist(playlistId: string): Promise<void> {
  return rpc<void>("FollowPlaylist", [playlistId]);
}

export async function UnfollowPlaylist(playlistId: string): Promise<void> {
  return rpc<void>("UnfollowPlaylist", [playlistId]);
}

// --- Parametric EQ (aria.fm-q47y) ---

export async function SetEQ(
  enabled: boolean,
  preset: string,
  gains: number[],
): Promise<void> {
  return rpc<void>("SetEQ", [enabled, preset, gains]);
}

export async function GetEQPresets(): Promise<EQPreset[]> {
  return rpc<EQPreset[]>("GetEQPresets");
}

export async function GetEQBands(): Promise<number[]> {
  return rpc<number[]>("GetEQBands");
}
