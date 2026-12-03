package window

import (
	"net/url"
	"testing"
)

// lib/spotifyURL.test.ts, case for case (aria.fm-cb0f.8): the links the
// share menu copies. A wrong path segment loads someone else's entity type.

// share URL builders: puts each id under its own entity path
func TestShareURLPutsEachIDUnderItsOwnEntityPath(t *testing.T) {
	for got, want := range map[string]string{
		trackURL("abc"):    "https://open.spotify.com/track/abc",
		albumURL("abc"):    "https://open.spotify.com/album/abc",
		artistURL("abc"):   "https://open.spotify.com/artist/abc",
		playlistURL("abc"): "https://open.spotify.com/playlist/abc",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// share URL builders: always targets open.spotify.com over https
func TestShareURLAlwaysTargetsOpenSpotifyOverHTTPS(t *testing.T) {
	for _, raw := range []string{trackURL("x"), albumURL("x"), artistURL("x"), playlistURL("x")} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("%q: %v", raw, err)
		}
		if u.Scheme != "https" || u.Host != "open.spotify.com" {
			t.Errorf("%q: scheme %q, host %q", raw, u.Scheme, u.Host)
		}
	}
}
