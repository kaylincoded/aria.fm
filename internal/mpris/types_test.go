package mpris

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

// The first tests this package has had — it sat at 0.0% with no test files
// while holding the translation every media-key UI and desktop widget reads
// (aria.fm-6dr5).

// mpris:trackid must be a valid D-Bus object path. Spotify ids are
// alphanumeric, but the URI form carries colons, and a malformed path makes
// the client's parse fail rather than degrading.
func TestBuildMetadataTrackIDIsAValidObjectPath(t *testing.T) {
	for _, id := range []string{
		"4cOdK2wGLETKBW3PvgPWqT",
		"spotify:track:4cOdK2wGLETKBW3PvgPWqT",
		"has-dashes",
		"has.dots",
		"",
		"unicode—emdash",
	} {
		m := BuildMetadata(id, "t", "a", []string{"x"}, nil, 1000, "")
		v, ok := m["mpris:trackid"]
		if !ok {
			t.Fatalf("id %q: no mpris:trackid", id)
		}
		path, ok := v.Value().(dbus.ObjectPath)
		if !ok {
			t.Fatalf("id %q: trackid is %T, want dbus.ObjectPath", id, v.Value())
		}
		if !path.IsValid() {
			t.Errorf("id %q produced an invalid object path %q", id, path)
		}
	}
}

// albumArtists falls back to artists — a nil there must not publish an empty
// list, which reads to a client as "no album artist" rather than "same".
func TestBuildMetadataAlbumArtistsFallBackToArtists(t *testing.T) {
	artists := []string{"First", "Second"}
	m := BuildMetadata("id", "t", "a", artists, nil, 1000, "")

	got, ok := m["xesam:albumArtist"].Value().([]string)
	if !ok {
		t.Fatalf("xesam:albumArtist is %T, want []string", m["xesam:albumArtist"].Value())
	}
	if len(got) != 2 || got[0] != "First" {
		t.Fatalf("albumArtist = %v, want it to fall back to %v", got, artists)
	}
}

func TestBuildMetadataExplicitAlbumArtistsWin(t *testing.T) {
	m := BuildMetadata("id", "t", "a", []string{"Performer"}, []string{"Composer"}, 1000, "")
	got := m["xesam:albumArtist"].Value().([]string)
	if len(got) != 1 || got[0] != "Composer" {
		t.Fatalf("albumArtist = %v, want the explicit value", got)
	}
}

// mpris:artUrl is omitted rather than published empty: a client shown an
// empty string may render a broken-image placeholder.
func TestBuildMetadataOmitsEmptyArtURL(t *testing.T) {
	m := BuildMetadata("id", "t", "a", []string{"x"}, nil, 1000, "")
	if _, present := m["mpris:artUrl"]; present {
		t.Error("mpris:artUrl published with an empty URL")
	}

	withArt := BuildMetadata("id", "t", "a", []string{"x"}, nil, 1000, "https://i.scdn.co/image/x")
	if got := withArt["mpris:artUrl"].Value().(string); got != "https://i.scdn.co/image/x" {
		t.Errorf("mpris:artUrl = %q", got)
	}
}

// mpris:length is microseconds. Publishing milliseconds makes every client
// show a track a thousand times shorter than it is.
func TestBuildMetadataLengthIsMicroseconds(t *testing.T) {
	m := BuildMetadata("id", "t", "a", []string{"x"}, nil, 210_000_000, "")
	got, ok := m["mpris:length"].Value().(int64)
	if !ok {
		t.Fatalf("mpris:length is %T, want int64", m["mpris:length"].Value())
	}
	if got != 210_000_000 {
		t.Fatalf("mpris:length = %d, want 210000000", got)
	}
}

func TestSafeObjectPathSegment(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"abc123", "abc123"},
		{"spotify:track:abc", "spotify_track_abc"},
		{"a-b.c", "a_b_c"},
	} {
		if got := safeObjectPathSegment(tc.in); got != tc.want {
			t.Errorf("safeObjectPathSegment(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
