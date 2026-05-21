// Package types holds DTOs that cross the Go <-> frontend boundary. These
// must be kept in sync with frontend/src/types/.
package types

// Artist is a minimal Spotify artist projection used in track listings.
type Artist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URI  string `json:"uri"`
}

// Image is a Spotify album/playlist cover art URL with its declared size.
type Image struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Album is the minimal album projection embedded in a Track.
type Album struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	URI    string  `json:"uri"`
	Images []Image `json:"images"`
}

// Track is the cross-boundary track shape — what the frontend renders.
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
	Device       Device `json:"device"`
	RepeatState  string `json:"repeat_state"`
	ShuffleState bool   `json:"shuffle_state"`
	IsPlaying    bool   `json:"is_playing"`
	ProgressMs   int    `json:"progress_ms"`
	Item         *Track `json:"item"`
}
