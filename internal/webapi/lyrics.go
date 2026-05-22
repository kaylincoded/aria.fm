package webapi

import (
	"encoding/json"
	"fmt"

	"aria.fm/pkg/types"
)

// ParseLyrics decodes a color-lyrics JSON blob from spclient. The wire
// shape is {"lyrics": {...}}; this unwraps and returns the inner payload.
// Returns (nil, nil) on the documented "no lyrics" shape (empty top-level
// object) so callers can treat it as an empty state.
//
// Kept in the webapi package so the DTO mapping lives next to the rest
// of the Spotify-shape parsers, even though the bytes themselves came
// from librespot's spclient rather than the api.spotify.com client.
func ParseLyrics(raw []byte) (*types.Lyrics, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var env struct {
		Lyrics *types.Lyrics `json:"lyrics"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("webapi: decode lyrics: %w", err)
	}
	return env.Lyrics, nil
}
