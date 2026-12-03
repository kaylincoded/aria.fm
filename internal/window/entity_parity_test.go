package window

import (
	"slices"
	"testing"

	sdk "aria.fm/sdk/schema/v1alpha1"
)

// lib/entity.test.ts, case for case (aria.fm-cb0f.8). The native UI reads
// the legacy shapes, so each SDK input goes through the same conversion a
// search response does (page_search_results.go) before the reader sees it.

// artUrl: picks by size when every image has one
func TestArtURLPicksBySizeWhenEveryImageHasOne(t *testing.T) {
	art := &sdk.Artwork{Images: []*sdk.Image{
		{Url: "mid", Width: 300, Height: 300},
		{Url: "big", Width: 640, Height: 640},
		{Url: "small", Width: 64, Height: 64},
	}}
	if got := artURL(legacyImages(art), "small"); got != "small" {
		t.Errorf("small = %q, want %q", got, "small")
	}
	if got := artURL(legacyImages(art), "large"); got != "big" {
		t.Errorf("large = %q, want %q", got, "big")
	}
}

// artUrl: falls back to the provider's order, largest first
func TestArtURLFallsBackToProvidersOrderLargestFirst(t *testing.T) {
	art := &sdk.Artwork{Images: []*sdk.Image{{Url: "first"}, {Url: "last"}}}
	if got := artURL(legacyImages(art), "large"); got != "first" {
		t.Errorf("large = %q, want %q", got, "first")
	}
	if got := artURL(legacyImages(art), "small"); got != "last" {
		t.Errorf("small = %q, want %q", got, "last")
	}
	if got := artURL(legacyImages(nil), "large"); got != "" {
		t.Errorf("no artwork = %q, want none", got)
	}
}

// entity readers: keys by provider and id, and joins artist names
//
// N/A in part: refKey is a React list key; rows here are keyed by the
// legacy id, and nothing native builds a provider\x00id key.
func TestEntityReadersJoinArtistNames(t *testing.T) {
	tr := &sdk.Track{
		Refs:    []*sdk.EntityRef{{Provider: "p", Id: "x"}},
		Artists: []*sdk.ArtistCredit{{Name: "A"}, {Name: "B"}},
	}
	if got := artistNames(legacyCredits(tr.GetArtists())); got != "A, B" {
		t.Errorf("artistNames = %q, want %q", got, "A, B")
	}
}

// entity readers: reads a year only when the provider knows it
func TestEntityReadersReadAYearOnlyWhenTheProviderKnowsIt(t *testing.T) {
	year := func(d *sdk.Date) string {
		date, _ := legacyDate(d)
		return releaseYearOf(date)
	}
	if got := year(&sdk.Date{Year: 1981}); got != "1981" {
		t.Errorf("year 1981 = %q", got)
	}
	if got := year(&sdk.Date{}); got != "" {
		t.Errorf("year 0 = %q, want none", got)
	}
	if got := year(nil); got != "" {
		t.Errorf("no date = %q, want none", got)
	}
}

// groupResults: groups by kind, keeping the provider's order within each
func TestGroupResultsGroupsByKindKeepingProvidersOrder(t *testing.T) {
	r := &sdk.SearchResponse{Items: []*sdk.MediaItem{
		{Item: &sdk.MediaItem_Track{Track: &sdk.Track{Title: "t1"}}},
		{Item: &sdk.MediaItem_Album{Album: &sdk.Album{Title: "a1"}}},
		{Item: &sdk.MediaItem_Track{Track: &sdk.Track{Title: "t2"}}},
		{Item: &sdk.MediaItem_Playlist{Playlist: &sdk.Playlist{Title: "p1"}}},
		{Item: &sdk.MediaItem_Artist{Artist: &sdk.Artist{Name: "ar1"}}},
		{Item: &sdk.MediaItem_Station{Station: &sdk.Station{}}},
	}}
	g := groupResults(r, "")
	var tracks, albums, artists, playlists []string
	for _, x := range g.tracks {
		tracks = append(tracks, x.Name)
	}
	for _, x := range g.albums {
		albums = append(albums, x.Name)
	}
	for _, x := range g.artists {
		artists = append(artists, x.Name)
	}
	for _, x := range g.playlists {
		playlists = append(playlists, x.Name)
	}
	for _, c := range []struct {
		kind      string
		got, want []string
	}{
		{"tracks", tracks, []string{"t1", "t2"}},
		{"albums", albums, []string{"a1"}},
		{"artists", artists, []string{"ar1"}},
		{"playlists", playlists, []string{"p1"}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s = %q, want %q", c.kind, c.got, c.want)
		}
	}
}
