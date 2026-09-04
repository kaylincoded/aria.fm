package app

import (
	"encoding/json"
	"testing"

	"aria.fm/internal/store"
)

func TestBuildEndsongMapping(t *testing.T) {
	plays := []store.Play{{
		PlayedAt: 1_788_496_062, MsPlayed: 219_533,
		TrackURI: "spotify:track:6XxPXXqkE4lG7MVkpom6F8",
		TrackName: "Rylan", ArtistName: "The National", AlbumName: "I Am Easy to Find",
		ReasonStart: "trackdone", ReasonEnd: "trackdone", Shuffle: true, Skipped: false,
	}}
	b, err := buildEndsong(plays, "31fakeuseridforscrubtests000", "US")
	if err != nil {
		t.Fatalf("buildEndsong: %v", err)
	}
	var recs []map[string]any
	if err := json.Unmarshal(b, &recs); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(recs) != 1 {
		t.Fatalf("want 1 record, got %d", len(recs))
	}
	r := recs[0]
	checks := map[string]any{
		"ts":                             "2026-09-04T04:27:42Z",
		"ms_played":                      float64(219_533),
		"spotify_track_uri":              "spotify:track:6XxPXXqkE4lG7MVkpom6F8",
		"master_metadata_track_name":     "Rylan",
		"master_metadata_album_artist_name": "The National",
		"master_metadata_album_album_name":  "I Am Easy to Find",
		"reason_start":                   "trackdone",
		"reason_end":                     "trackdone",
		"shuffle":                        true,
	}
	for k, want := range checks {
		if r[k] != want {
			t.Errorf("endsong[%q] = %v, want %v", k, r[k], want)
		}
	}
}
