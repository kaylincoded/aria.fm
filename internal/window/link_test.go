package window

import (
	"strings"
	"testing"
)

// The cases are Spotifast's own for src/link.rs (aria.fm-4ppe.2).
func TestParseLink(t *testing.T) {
	const id = "4uLU6hMCjMI75M1A2tKUQC"
	for link, want := range map[string]string{
		"spotify:track:" + id:                                   "track",
		"spotify:playlist:" + id:                                "playlist",
		"spotify:user:someone:playlist:" + id:                   "playlist",
		"spotify://album/" + id:                                 "album",
		"spotify://open.spotify.com/artist/" + id:               "artist",
		"https://open.spotify.com/track/" + id:                  "track",
		"https://open.spotify.com/track/" + id + "?si=abc&nd=1": "track",
		"https://open.spotify.com/intl-it/album/" + id + "/":    "album",
		"https://open.spotify.com/user/someone/playlist/" + id:  "playlist",
		"http://play.spotify.com/show/" + id:                    "show",
		"https://OPEN.SPOTIFY.COM/episode/" + id + "#top":       "episode",
		"  spotify:Artist:" + id + "\n":                         "artist",
	} {
		if kind, got, ok := parseLink(link); !ok || kind != want || got != id {
			t.Errorf("parseLink(%q) = %q, %q, %v; want %q, %q", link, kind, got, ok, want, id)
		}
	}
	for _, link := range []string{
		"", "spotify:", "spotify:track", "spotify:track:", "spotify:user:someone",
		"spotify:station:track:" + id, "spotify:local:Artist:Album:Song:180", "spotify:track:a b",
		"spotify:track:" + id + "/../etc", "https://example.com/track/" + id, "https://open.spotify.com/",
		"https://open.spotify.com.evil/track/" + id, "https://user@open.spotify.com/track/" + id,
		"https://open.spotify.com/user/someone", "https://open.spotify.com/intl-it/", "file:///etc/passwd", id,
		"spotify:track:" + strings.Repeat("x", 65),
	} {
		if kind, got, ok := parseLink(link); ok {
			t.Errorf("parseLink(%q) = %q, %q; want none", link, kind, got)
		}
	}
}

func TestLinkSearch(t *testing.T) {
	for link, want := range map[string]string{
		"https://open.spotify.com/search/here%20comes%20the%20sun":                 "here comes the sun",
		"https://open.spotify.com/intl-de/search/artist%3ABj%C3%B6rk?si=share#top": "artist:Björk",
		"spotify:search:artist:Radiohead year:1997":                                "artist:Radiohead year:1997",
		"spotify://search/%E6%9D%B1%E4%BA%AC":                                      "東京",
		"spotify://open.spotify.com/search/AC%2FDC":                                "AC/DC",
		"http://play.spotify.com/search/C%2B%2B+100%25":                            "C+++100%",
		"spotify:search:%2520":                                                     "%20",
		"https://open.spotify.com/search":                                          "",
	} {
		if got, ok := linkSearch(link); !ok || got != want {
			t.Errorf("linkSearch(%q) = %q, %v; want %q", link, got, ok, want)
		}
	}
	for _, link := range []string{
		"https://example.com/search/song", "https://open.spotify.com.evil/search/song", "file:///search/song",
		"spotify:search:bad%FFutf8", "https://open.spotify.com/search/line%0Abreak", "spotify:track:abc", "bad friends",
	} {
		if got, ok := linkSearch(link); ok {
			t.Errorf("linkSearch(%q) = %q; want none", link, got)
		}
	}
}
