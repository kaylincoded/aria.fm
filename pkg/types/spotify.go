// Package types holds the DTOs that cross the boundary between the player
// core (app, internal) and the UI (cmd/aria.fm). Both sides are Go and
// import this package, so there is no second copy to keep in sync.
package types

import "encoding/json"

// Artist is the cross-boundary artist projection. The lightweight fields
// (ID/Name/URI) are always set; the detail fields are populated when the
// payload came from /v1/artists/* or /v1/search?type=artist and absent
// when the artist is just an embedded reference inside a Track.
type Artist struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	URI        string     `json:"uri"`
	Images     []Image    `json:"images,omitempty"`
	Genres     []string   `json:"genres,omitempty"`
	Popularity int        `json:"popularity,omitempty"`
	Followers  *Followers `json:"followers,omitempty"`
}

// Followers is Spotify's wrapper around a follower count.
type Followers struct {
	Total int `json:"total"`
}

// Image is a Spotify album/playlist/artist cover with its declared size.
type Image struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Album spans both the lightweight embed (inside Track) and the detail
// projection (search results, /v1/albums/*). Detail fields use omitempty
// so the JSON stays compact in the embedded case. Tracks is populated
// only by GetAlbum's detail fetch — list/search responses leave it nil.
type Album struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	URI         string   `json:"uri"`
	Images      []Image  `json:"images,omitempty"`
	Artists     []Artist `json:"artists,omitempty"`
	ReleaseDate string   `json:"release_date,omitempty"`
	// ReleaseDatePrecision is "year", "month" or "day": how much of
	// ReleaseDate is real. Older catalog is often year-only, and without this
	// a "1981" formats as a full date (aria.fm-px0i).
	ReleaseDatePrecision string           `json:"release_date_precision,omitempty"`
	AlbumType            string           `json:"album_type,omitempty"`
	TotalTracks          int              `json:"total_tracks,omitempty"`
	Genres               []string         `json:"genres,omitempty"`
	Label                string           `json:"label,omitempty"`
	Tracks               *AlbumTracksPage `json:"tracks,omitempty"`
}

// Track is the cross-boundary track shape — what the UI renders.
type Track struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	URI         string   `json:"uri"`
	DurationMs  int      `json:"duration_ms"`
	Explicit    bool     `json:"explicit"`
	Artists     []Artist `json:"artists"`
	Album       Album    `json:"album"`
	PreviewURL  string   `json:"preview_url,omitempty"`
	TrackNumber int      `json:"track_number"`
	// IsPlayable is the service's word on whether the track can be played
	// where the account is, when it gives one. Nil is no word, which reads
	// as playable (aria.fm-0hrx.14).
	IsPlayable *bool `json:"is_playable,omitempty"`
	// Restrictions is why not, when it is not.
	Restrictions *Restrictions `json:"restrictions,omitempty"`
	// DiscNumber is the disc of its album the track is on, from 1; 0
	// where the response did not say.
	DiscNumber int `json:"disc_number,omitempty"`
}

// Restrictions is the service's reason a track cannot be played: "market"
// (not licensed where the account is), "explicit" (the account has
// explicit content switched off) or "product" (not on the account's plan).
type Restrictions struct {
	Reason string `json:"reason"`
}

// Unplayable reports whether the service has said the track cannot be
// played. No word is playable.
func (t *Track) Unplayable() bool { return t.IsPlayable != nil && !*t.IsPlayable }

// SavedTrack pairs a track with the timestamp the user saved it.
type SavedTrack struct {
	AddedAt string `json:"added_at"`
	Track   Track  `json:"track"`
}

// UserRef is the trimmed user projection used as a playlist owner.
type UserRef struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name,omitempty"`
	URI         string `json:"uri"`
}

// Playlist is the cross-boundary playlist projection. On list endpoints
// (/v1/me/playlists, /v1/search) Tracks carries only the total — items
// is absent in Spotify's payload and decodes to an empty slice. On
// detail endpoints (/v1/playlists/{id}) Tracks holds the first page of
// items and `next` flags whether GetPlaylistTracks pagination is needed.
type Playlist struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	URI         string              `json:"uri"`
	Description string              `json:"description"`
	Images      []Image             `json:"images,omitempty"`
	Owner       UserRef             `json:"owner"`
	Public      bool                `json:"public"`
	Tracks      *PlaylistTracksPage `json:"tracks,omitempty"`
}

// UnmarshalJSON reads the track page from either name it comes under:
// items, or the older tracks, which client ids on the Personal tier no
// longer get (aria.fm-gq6v).
func (p *Playlist) UnmarshalJSON(b []byte) error {
	type plain Playlist
	v := struct {
		*plain
		Items *PlaylistTracksPage `json:"items"`
	}{plain: (*plain)(p)}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if v.Items != nil {
		p.Tracks = v.Items
	}
	return nil
}

// PlaylistTrack wraps a Track with the playlist-specific metadata
// (when it was added and by whom). is_local marks tracks the owner
// uploaded from their own machine — Spotify can't stream those, so
// the UI grays them out.
type PlaylistTrack struct {
	AddedAt string  `json:"added_at,omitempty"`
	AddedBy UserRef `json:"added_by"`
	IsLocal bool    `json:"is_local"`
	// Track can be null when the owning user has been removed or the
	// track has been pulled from Spotify's catalog. Callers must
	// guard before dereferencing.
	Track *Track `json:"track"`
}

// UnmarshalJSON reads the track from item, or from the older track, as
// Playlist does its page.
func (t *PlaylistTrack) UnmarshalJSON(b []byte) error {
	type plain PlaylistTrack
	v := struct {
		*plain
		Item *Track `json:"item"`
	}{plain: (*plain)(t)}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if v.Item != nil {
		t.Track = v.Item
	}
	return nil
}

// PlaylistTracksPage is the paginated track list of a playlist
// (GET /v1/playlists/{id}/items). Also the shape of the inline
// `items` field on a detail Playlist response.
type PlaylistTracksPage struct {
	Items    []PlaylistTrack `json:"items"`
	Limit    int             `json:"limit"`
	Offset   int             `json:"offset"`
	Total    int             `json:"total"`
	Next     string          `json:"next,omitempty"`
	Previous string          `json:"previous,omitempty"`
}

// Device represents a Spotify Connect device (phone, desktop, librespot).
type Device struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	IsActive      bool   `json:"is_active"`
	IsRestricted  bool   `json:"is_restricted"`
	IsPrivateSess bool   `json:"is_private_session"`
	VolumePercent int    `json:"volume_percent"`
}

// PlaybackState mirrors the Web API's /v1/me/player response.
type PlaybackState struct {
	Device       Device           `json:"device"`
	RepeatState  string           `json:"repeat_state"`
	ShuffleState bool             `json:"shuffle_state"`
	IsPlaying    bool             `json:"is_playing"`
	ProgressMs   int              `json:"progress_ms"`
	Item         *Track           `json:"item"`
	Context      *PlaybackContext `json:"context"`
}

// PlaybackContext is what the current track plays FROM (album, playlist,
// artist, collection). Nullable — bare tracks and some autoplay queues
// have none. Resume paths use it to restart in context so next/previous
// keep walking the original list (aria.fm-2ve).
type PlaybackContext struct {
	Type string `json:"type"` // "album" | "playlist" | "artist" | "collection"
	URI  string `json:"uri"`
}

// Queue is the response shape of /v1/me/player/queue: the now-playing
// track plus the upcoming queue (in order).
type Queue struct {
	CurrentlyPlaying *Track  `json:"currently_playing"`
	Queue            []Track `json:"queue"`
	// Queued is how many of Queue the user put there by hand; the rest of
	// the album and autoplay's picks don't count, since the badge answers
	// "what did I queue" (aria.fm-bq4w).
	Queued int `json:"queued"`
	// QueuedAt is where in Queue those tracks are, in order: the panel
	// lists them first and the rest after (aria.fm-0hrx.15). They are the
	// first Queued entries except when adds are parked behind another
	// device's list.
	QueuedAt []int `json:"queued_at,omitempty"`
	// Context is what the rest of Queue comes from, when that is known.
	Context *QueueContext `json:"context,omitempty"`
	// Editable is that the hand-queued tracks can be removed, moved and
	// cleared here: this computer's own player is playing them
	// (aria.fm-0hrx.9).
	Editable bool `json:"editable,omitempty"`
	// QueueIDs names the hand-queued tracks while Editable, parallel to
	// QueuedAt: an edit keeps each by its id, so a song queued twice is two.
	QueueIDs []string `json:"queue_ids,omitempty"`
	// EditNote says why the queue cannot be changed here, where that is
	// worth saying: it plays on another device, or through Soloist.
	EditNote string `json:"edit_note,omitempty"`
}

// QueueContext is the album, playlist or artist a queue goes on from once
// the hand-queued tracks have played, with its name for the panel's
// heading (aria.fm-0hrx.15).
type QueueContext struct {
	Type string `json:"type"` // PlaybackContext's
	URI  string `json:"uri"`
	Name string `json:"name"`
}

// StationView is a snapshot of a radio station for the "Go to radio" browse
// page: the effective seed URI (after any track→artist fallback), a display
// name, and the resolved first tracks. The station itself is endless and
// dynamic — this is a point-in-time view, not a stable playlist.
type StationView struct {
	Seed     string  `json:"seed"`
	Name     string  `json:"name"`
	ImageURL string  `json:"image_url,omitempty"` // seed's hero artwork; "" → icon placeholder
	Tracks   []Track `json:"tracks"`
}

// SavedTracksPage is the paginated response of /v1/me/tracks.
type SavedTracksPage struct {
	Items    []SavedTrack `json:"items"`
	Limit    int          `json:"limit"`
	Offset   int          `json:"offset"`
	Total    int          `json:"total"`
	Next     string       `json:"next,omitempty"`
	Previous string       `json:"previous,omitempty"`
}

// SavedAlbum wraps an Album with the date it was added to the library.
type SavedAlbum struct {
	AddedAt string `json:"added_at,omitempty"`
	Album   Album  `json:"album"`
}

// SavedAlbumsPage is the paginated response of /v1/me/albums (the
// user's saved albums library tab).
type SavedAlbumsPage struct {
	Items    []SavedAlbum `json:"items"`
	Limit    int          `json:"limit"`
	Offset   int          `json:"offset"`
	Total    int          `json:"total"`
	Next     string       `json:"next,omitempty"`
	Previous string       `json:"previous,omitempty"`
}

// FollowedArtistsPage is a flattened projection of /v1/me/following?
// type=artist. That endpoint is cursor-paginated (artists.cursors.after)
// rather than offset-based — webapi.GetFollowedArtists unwraps the
// nested "artists" envelope into this shape. After is the cursor to pass
// as the next call's `after`; empty when the list is exhausted.
type FollowedArtistsPage struct {
	Items []Artist `json:"items"`
	Next  string   `json:"next,omitempty"`
	After string   `json:"after,omitempty"`
	Total int      `json:"total"`
}

// PlaylistsPage is the paginated response of /v1/me/playlists and of the
// "playlists" sub-page in /v1/search.
type PlaylistsPage struct {
	Items    []Playlist `json:"items"`
	Limit    int        `json:"limit"`
	Offset   int        `json:"offset"`
	Total    int        `json:"total"`
	Next     string     `json:"next,omitempty"`
	Previous string     `json:"previous,omitempty"`
}

// TracksPage is the "tracks" sub-page in /v1/search.
type TracksPage struct {
	Items    []Track `json:"items"`
	Limit    int     `json:"limit"`
	Offset   int     `json:"offset"`
	Total    int     `json:"total"`
	Next     string  `json:"next,omitempty"`
	Previous string  `json:"previous,omitempty"`
}

// AlbumsPage is the "albums" sub-page in /v1/search.
type AlbumsPage struct {
	Items    []Album `json:"items"`
	Limit    int     `json:"limit"`
	Offset   int     `json:"offset"`
	Total    int     `json:"total"`
	Next     string  `json:"next,omitempty"`
	Previous string  `json:"previous,omitempty"`
}

// AlbumTracksPage is the paginated track list of an album
// (GET /v1/albums/{id}/tracks). Spotify returns SimplifiedTrack here
// without an Album field; webapi.GetAlbum hydrates each item's Album
// from the parent so the UI can reuse the standard Track shape and
// track row. The repeated album metadata gzips to near-zero
// at the wire level.
type AlbumTracksPage struct {
	Items    []Track `json:"items"`
	Limit    int     `json:"limit"`
	Offset   int     `json:"offset"`
	Total    int     `json:"total"`
	Next     string  `json:"next,omitempty"`
	Previous string  `json:"previous,omitempty"`
}

// ArtistsPage is the "artists" sub-page in /v1/search.
type ArtistsPage struct {
	Items    []Artist `json:"items"`
	Limit    int      `json:"limit"`
	Offset   int      `json:"offset"`
	Total    int      `json:"total"`
	Next     string   `json:"next,omitempty"`
	Previous string   `json:"previous,omitempty"`
}

// SearchResults is the top-level /v1/search response. Each sub-page is
// only populated when the corresponding "type" was requested.
type SearchResults struct {
	Tracks    *TracksPage    `json:"tracks,omitempty"`
	Albums    *AlbumsPage    `json:"albums,omitempty"`
	Artists   *ArtistsPage   `json:"artists,omitempty"`
	Playlists *PlaylistsPage `json:"playlists,omitempty"`
	Shows     *ShowsPage     `json:"shows,omitempty"`
	Episodes  *EpisodesPage  `json:"episodes,omitempty"`
}

// PlayRequest is the input DTO the UI builds for app.App.Play.
//
// Set ContextURI for album/playlist/artist playback (with optional
// OffsetURI or OffsetPosition). Set URIs for an explicit track list.
// Leaving both empty resumes the current context.
type PlayRequest struct {
	ContextURI     string   `json:"context_uri,omitempty"`
	URIs           []string `json:"uris,omitempty"`
	OffsetURI      string   `json:"offset_uri,omitempty"`
	OffsetPosition int      `json:"offset_position,omitempty"`
	PositionMs     int      `json:"position_ms,omitempty"`
}

// CacheStats reports the librespot audio-cache footprint. Surfaced to the
// UI by app.App.GetCacheStats and rendered in the sidebar footer.
// LimitBytes is the user-configured cap from settings.CacheSettings
// (0 = unlimited). Enabled is false when the cache root couldn't be
// resolved at startup — the readout hides itself in that case.
type CacheStats struct {
	Enabled bool `json:"enabled"`
	// UsedBytes and FileCount are the totals across every part below, not
	// the audio cache alone (aria.fm-5eld).
	UsedBytes uint64 `json:"used_bytes"`
	FileCount int    `json:"file_count"`
	// LimitBytes is the AUDIO cap, the only one the user configures.
	LimitBytes uint64      `json:"limit_bytes"`
	Path       string      `json:"path"`
	Parts      []CachePart `json:"parts"`
}

// CachePart is one component of the on-disk cache, so the UI can show where
// the space went instead of a single figure the user cannot act on.
type CachePart struct {
	Name      string `json:"name"`
	UsedBytes uint64 `json:"used_bytes"`
	FileCount int    `json:"file_count"`
	// LimitBytes is 0 for a part with no cap.
	LimitBytes uint64 `json:"limit_bytes"`
}

// Lyrics is the color-lyrics response shape returned from Spotify's
// spclient.wg.spotify.com/color-lyrics/v2/track/{id} endpoint.
//
// Times are kept as strings of milliseconds (Spotify's wire format) —
// the UI parses on demand for line scrolling.
type Lyrics struct {
	Lines            []LyricsLine `json:"lines"`
	Provider         string       `json:"provider"`
	ProviderLyricsID string       `json:"providerLyricsId"`
	SyncType         string       `json:"syncType"` // "LINE_SYNCED" | "UNSYNCED"
}

// LyricsLine is one line of lyrics. StartTimeMs / EndTimeMs are strings
// of integer milliseconds; "0" for the leading line of an UNSYNCED set.
type LyricsLine struct {
	StartTimeMs string `json:"startTimeMs"`
	EndTimeMs   string `json:"endTimeMs"`
	Words       string `json:"words"`
}

// TrackCredits is the performers, writers and producers behind a track,
// as the desktop client shows them (aria.fm-mtcj).
//
// Not from the public Web API, which has no credits; from an internal
// "experimental" spclient view that can change without notice, so every
// field is optional. No credits is a normal answer, not an error.
type TrackCredits struct {
	TrackTitle string `json:"track_title,omitempty"`
	TrackURI   string `json:"track_uri,omitempty"`
	// Roles in the order Spotify returns them: Performers, Writers,
	// Producers. Rendered in that order rather than sorted, because the
	// order is editorial.
	Roles []CreditRole `json:"roles,omitempty"`
	// SourceNames is the label line ("Warner Records"). Plural because
	// the field is, though one entry is the common case.
	SourceNames []string `json:"source_names,omitempty"`
}

// CreditRole is one heading ("Producers") and the people under it.
type CreditRole struct {
	Title   string         `json:"title,omitempty"`
	Artists []CreditArtist `json:"artists,omitempty"`
}

// CreditArtist is one person. URI is empty for contributors who have no
// Spotify artist page, which is common for writers and engineers — the
// UI must not assume it can link every name.
type CreditArtist struct {
	Name string `json:"name,omitempty"`
	URI  string `json:"uri,omitempty"`
	// Subroles narrows the heading: under "Producers", someone may be
	// "producer" or "vocal producer".
	Subroles []string `json:"subroles,omitempty"`
}
