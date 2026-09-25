// Mirrors pkg/types/spotify.go. Keep field names + JSON tags in sync.

export interface Followers {
  total: number;
}

export interface Artist {
  id: string;
  name: string;
  uri: string;
  images?: Image[];
  genres?: string[];
  popularity?: number;
  followers?: Followers;
}

export interface Image {
  url: string;
  width: number;
  height: number;
}

export interface Album {
  id: string;
  name: string;
  uri: string;
  images?: Image[];
  artists?: Artist[];
  release_date?: string;
  // "year" | "month" | "day" — how much of release_date is real. Older
  // catalogue is routinely year-only (aria.fm-px0i).
  release_date_precision?: string;
  album_type?: string;
  total_tracks?: number;
  genres?: string[];
  label?: string;
  tracks?: AlbumTracksPage;
}

export interface Track {
  id: string;
  name: string;
  uri: string;
  duration_ms: number;
  explicit: boolean;
  artists: Artist[];
  album: Album;
  preview_url?: string;
  track_number: number;
}

export interface SavedTrack {
  added_at: string;
  track: Track;
}

export interface UserRef {
  id: string;
  display_name?: string;
  uri: string;
}

// AccountProfile mirrors webapi.CurrentUser — the /v1/me projection
// behind the Preferences Account tab. product is "premium" | "free" |
// "open".
export interface AccountProfile {
  id: string;
  country: string;
  display_name: string;
  email: string;
  product: string;
  images?: Image[];
}

export interface Playlist {
  id: string;
  name: string;
  uri: string;
  description: string;
  images?: Image[];
  owner: UserRef;
  public: boolean;
  // Carries only `total` on list/search endpoints (items absent in
  // payload → undefined on the TS side). Detail endpoint returns the
  // first inline page of items + next/offset for pagination.
  tracks?: PlaylistTracksPage;
}

export interface PlaylistTrack {
  added_at?: string;
  added_by: UserRef;
  is_local: boolean;
  // Null when the original track was removed from Spotify's catalog
  // or the owning user was deleted. Callers must guard before deref.
  track: Track | null;
}

export interface PlaylistTracksPage {
  items: PlaylistTrack[];
  limit: number;
  offset: number;
  total: number;
  next?: string;
  previous?: string;
}

export interface Device {
  id: string;
  name: string;
  type: string;
  is_active: boolean;
  is_restricted: boolean;
  is_private_session: boolean;
  volume_percent: number;
}

export interface PlaybackState {
  device: Device;
  repeat_state: string;
  shuffle_state: boolean;
  is_playing: boolean;
  progress_ms: number;
  item: Track | null;
  context: PlaybackContext | null;
}

// What the current track plays FROM. Nullable — bare tracks and some
// autoplay queues have none.
export interface PlaybackContext {
  type: string; // "album" | "playlist" | "artist" | "collection"
  uri: string;
}

export interface Queue {
  currently_playing: Track | null;
  queue: Track[];
  // How many of `queue` the user queued by hand. Album tracks playing out and
  // autoplay's picks don't count (aria.fm-bq4w).
  queued: number;
}

// StationView is a point-in-time snapshot of a radio station for the
// "Go to radio" page — the effective seed, a display name, and the first
// resolved tracks. The station itself is endless and dynamic.
export interface StationView {
  seed: string;
  name: string;
  image_url?: string;
  tracks: Track[];
}

// Page envelopes. Per-item-type wrappers (rather than a generic Page<T>)
// so the Wails reflection bridge sees concrete types end-to-end.

export interface SavedTracksPage {
  items: SavedTrack[];
  limit: number;
  offset: number;
  total: number;
  next?: string;
  previous?: string;
}

export interface SavedAlbum {
  added_at?: string;
  album: Album;
}

export interface SavedAlbumsPage {
  items: SavedAlbum[];
  limit: number;
  offset: number;
  total: number;
  next?: string;
  previous?: string;
}

// Flattened /v1/me/following?type=artist. Cursor-paginated: `after` is
// the cursor for the next page, "" when exhausted.
export interface FollowedArtistsPage {
  items: Artist[];
  next?: string;
  after?: string;
  total: number;
}

export interface PlaylistsPage {
  items: Playlist[];
  limit: number;
  offset: number;
  total: number;
  next?: string;
  previous?: string;
}

export interface TracksPage {
  items: Track[];
  limit: number;
  offset: number;
  total: number;
  next?: string;
  previous?: string;
}

export interface AlbumsPage {
  items: Album[];
  limit: number;
  offset: number;
  total: number;
  next?: string;
  previous?: string;
}

export interface AlbumTracksPage {
  items: Track[];
  limit: number;
  offset: number;
  total: number;
  next?: string;
  previous?: string;
}

export interface ArtistsPage {
  items: Artist[];
  limit: number;
  offset: number;
  total: number;
  next?: string;
  previous?: string;
}

export interface SearchResults {
  tracks?: TracksPage;
  albums?: AlbumsPage;
  artists?: ArtistsPage;
  playlists?: PlaylistsPage;
}

export type SearchKind = "track" | "album" | "artist" | "playlist";

// Frontend-facing input DTO for backend.Play. Mirrors types.PlayRequest
// on the Go side. Set context_uri OR uris (not both). Leaving both unset
// resumes the current context.
export interface PlayRequest {
  context_uri?: string;
  uris?: string[];
  offset_uri?: string;
  offset_position?: number;
  position_ms?: number;
}

export type RepeatState = "track" | "context" | "off";

// Lyrics mirrors pkg/types.Lyrics. Times are kept as strings of ms per
// Spotify's wire format — parse on demand for line scrolling.
export interface LyricsLine {
  startTimeMs: string;
  endTimeMs: string;
  words: string;
}

export interface Lyrics {
  lines: LyricsLine[];
  provider: string;
  providerLyricsId: string;
  syncType: "LINE_SYNCED" | "UNSYNCED" | string;
}

// TrackCredits mirrors pkg/types.TrackCredits (aria.fm-mtcj). Not from the
// public Web API, which has no credits at all — an internal spclient view
// whose path says "experimental", so every field is optional and a track
// with none is a normal answer rather than a failure.
export interface CreditArtist {
  name?: string;
  // Absent for contributors with no Spotify artist page, which is common
  // for writers and engineers. Do not assume every name can be linked.
  uri?: string;
  subroles?: string[];
}

export interface CreditRole {
  title?: string;
  artists?: CreditArtist[];
}

export interface TrackCredits {
  track_title?: string;
  track_uri?: string;
  // In Spotify's own order (Performers, Writers, Producers) — editorial,
  // so it is rendered as given rather than sorted.
  roles?: CreditRole[];
  source_names?: string[];
}
