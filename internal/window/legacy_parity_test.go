package window

import (
	"slices"
	"testing"

	sdk "aria.fm/sdk/schema/v1alpha1"
)

// lib/legacy.test.ts (aria.fm-cb0f.8, aria.fm-lf48.3). The native UI only
// converts one way, SDK to legacy, where a provider's answer lands
// (page_search_results.go); it never builds SDK objects from legacy ones.
//
// N/A: "maps a track, with refs carrying the URI as the id" — sdkTrack, the
// legacy → SDK direction, has no native counterpart.
// N/A: "returns the same object for the same input" — the conversion cache
// exists for React's memoized TrackRow; nothing here compares identities.
//
// The rest take the SDK objects sdkAlbum, sdkArtist, sdkPlaylist and
// sdkTrack would have built from the test's legacy fixtures.

func legacyParityAlbum() *sdk.Album {
	return &sdk.Album{
		Refs:        sdkRef(sdk.EntityKind_ENTITY_KIND_ALBUM, "svc:album:al1"),
		Title:       "Album",
		Artists:     []*sdk.ArtistCredit{{Refs: sdkRef(sdk.EntityKind_ENTITY_KIND_ARTIST, "svc:artist:ar1"), Name: "Artist"}},
		AlbumType:   sdk.AlbumType_ALBUM_TYPE_SINGLE,
		ReleaseDate: &sdk.Date{Year: 1981},
		TotalTracks: 2,
		RecordLabel: "Label",
		Artwork:     &sdk.Artwork{Images: []*sdk.Image{{Url: "https://i.example/a.jpg", Width: 640, Height: 640}}},
	}
}

func legacyParityPlaylist(owned bool) *sdk.Playlist {
	return &sdk.Playlist{
		Refs:            sdkRef(sdk.EntityKind_ENTITY_KIND_PLAYLIST, "svc:playlist:p1"),
		Title:           "Mix",
		Description:     "d",
		Owner:           &sdk.Owner{DisplayName: "Me"},
		TotalItems:      42,
		Public:          true,
		OwnedByListener: owned,
	}
}

// legacy → SDK: keeps a year-only release date year-only (aria.fm-px0i)
//
// Ported as its intent in the direction the native UI converts: a
// year-only SDK date comes back "1981", precision "year".
func TestLegacyKeepsAYearOnlyReleaseDateYearOnly(t *testing.T) {
	a := legacyAlbum(legacyParityAlbum())
	if a.ReleaseDate != "1981" || a.ReleaseDatePrecision != "year" {
		t.Errorf("release date %q, precision %q", a.ReleaseDate, a.ReleaseDatePrecision)
	}
	if a.AlbumType != "single" {
		t.Errorf("album type %q", a.AlbumType)
	}
	if a.Label != "Label" {
		t.Errorf("label %q", a.Label)
	}
}

// legacy → SDK: decides ownedByListener per listener
//
// Ported as its intent: the provider's ownedByListener reaches the legacy
// playlist as the listener's own id, which the playlist menu compares, and
// a playlist the listener doesn't own carries no one's.
func TestLegacyDecidesOwnedByListenerPerListener(t *testing.T) {
	if got := legacyPlaylist(legacyParityPlaylist(true), "me").Owner.ID; got != "me" {
		t.Errorf("owned: owner id %q, want %q", got, "me")
	}
	if got := legacyPlaylist(legacyParityPlaylist(false), "someone").Owner.ID; got == "someone" {
		t.Errorf("not owned: owner id %q reads as the listener's", got)
	}
	if got := legacyPlaylist(legacyParityPlaylist(true), "me").Tracks.Total; got != 42 {
		t.Errorf("total %d, want 42", got)
	}
}

// SDK → legacy ids and objects: gives back the URI and the bare id
func TestLegacyGivesBackTheURIAndTheBareID(t *testing.T) {
	refs := sdkRef(sdk.EntityKind_ENTITY_KIND_TRACK, "svc:track:t1")
	if got := legacyURI(refs); got != "svc:track:t1" {
		t.Errorf("legacyURI = %q", got)
	}
	if got := legacyID(refs); got != "t1" {
		t.Errorf("legacyID = %q", got)
	}
	if got := legacyID(nil); got != "" {
		t.Errorf("legacyID(nil) = %q", got)
	}
	if got := legacyURI([]*sdk.EntityRef{}); got != "" {
		t.Errorf("legacyURI([]) = %q", got)
	}
}

// SDK → legacy ids and objects: round-trips the fields the hint cache and credits use
func TestLegacyRoundTripsTheFieldsHintCacheAndCreditsUse(t *testing.T) {
	a := legacyAlbum(legacyParityAlbum())
	if a.ID != "al1" || a.Name != "Album" || a.URI != "svc:album:al1" || a.ReleaseDate != "1981" ||
		a.ReleaseDatePrecision != "year" || a.AlbumType != "single" || a.TotalTracks != 2 || a.Label != "Label" {
		t.Errorf("album %+v", a)
	}
	if len(a.Artists) == 0 || a.Artists[0].ID != "ar1" || a.Artists[0].Name != "Artist" || a.Artists[0].URI != "svc:artist:ar1" {
		t.Errorf("album artists %+v", a.Artists)
	}
	ar := legacyArtist(&sdk.Artist{Refs: sdkRef(sdk.EntityKind_ENTITY_KIND_ARTIST, "svc:artist:ar1"), Name: "Artist", Genres: []string{"house"}})
	if ar.ID != "ar1" || ar.Name != "Artist" || !slices.Equal(ar.Genres, []string{"house"}) {
		t.Errorf("artist %+v", ar)
	}
	p := legacyPlaylist(legacyParityPlaylist(true), "me")
	if p.ID != "p1" || p.Name != "Mix" || p.Tracks == nil || p.Tracks.Total != 42 {
		t.Errorf("playlist %+v", p)
	}
	tr := legacyTrack(&sdk.Track{
		Refs:        sdkRef(sdk.EntityKind_ENTITY_KIND_TRACK, "svc:track:t1"),
		Title:       "Track",
		DurationMs:  1000,
		Explicit:    true,
		TrackNumber: 3,
		Album:       &sdk.AlbumSummary{Refs: sdkRef(sdk.EntityKind_ENTITY_KIND_ALBUM, "svc:album:al1"), Title: "Album"},
	})
	if tr.ID != "t1" || tr.Name != "Track" || tr.URI != "svc:track:t1" || tr.DurationMs != 1000 || tr.TrackNumber != 3 ||
		tr.Album.ID != "al1" || tr.Album.Name != "Album" {
		t.Errorf("track %+v", tr)
	}
}
