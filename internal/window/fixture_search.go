package window

import (
	"fmt"
	"strings"

	sdk "aria.fm/sdk/schema/v1alpha1"
)

// The fixture's answers for the Search page and the command palette
// (aria.fm-epux.4): a canned catalog the provider "finds", so the page and
// the palette can be looked at without an account. The listener's own
// library — the saved tracks, albums, artists and playlists the palette
// pins above it — is the Library tabs' (fixture_librarytabs.go).

// Search matches the canned catalog on the title, the artists and the
// album, as a stub provider: enough of each kind for the four tabs and the
// palette's four groups, none of it in the fixture's library, which the
// palette drops from the catalog groups (P4).
func (f *fixture) Search(query string, kinds []string, limit, offset int) (*sdk.SearchResponse, error) {
	f.record("search")
	q := normQuery(query)
	r := &sdk.SearchResponse{}
	n := 0
	for _, t := range fixtureCatalogTracks {
		if n < limit && catalogHit(q, t.GetTitle(), t.GetAlbum().GetTitle(), t.GetArtists()) {
			r.Items = append(r.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Track{Track: t}})
			n++
		}
	}
	n = 0
	for _, a := range fixtureCatalogArtists {
		if n < limit && catalogHit(q, a.GetName(), "", nil) {
			r.Items = append(r.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Artist{Artist: a}})
			n++
		}
	}
	n = 0
	for _, a := range fixtureCatalogAlbums {
		if n < limit && catalogHit(q, a.GetTitle(), "", a.GetArtists()) {
			r.Items = append(r.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Album{Album: a}})
			n++
		}
	}
	n = 0
	for _, p := range fixtureCatalogPlaylists {
		if n < limit && catalogHit(q, p.GetTitle(), "", nil) {
			r.Items = append(r.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Playlist{Playlist: p}})
			n++
		}
	}
	return r, nil
}

func catalogHit(q, title, album string, artists []*sdk.ArtistCredit) bool {
	hay := title + " " + album
	for _, a := range artists {
		hay += " " + a.GetName()
	}
	return strings.Contains(normQuery(hay), q)
}

// sdkRef is the one place the fixture knows a Spotify ref's id is its URI,
// as lib/legacy.ts was in the 0.8.x app.
func sdkRef(kind sdk.EntityKind, uri string) []*sdk.EntityRef {
	return []*sdk.EntityRef{{Provider: "spotify", Kind: kind, Id: uri, Scope: sdk.RefScope_REF_SCOPE_CATALOG}}
}

func sdkArt(url string) *sdk.Artwork {
	return &sdk.Artwork{Images: []*sdk.Image{{Url: url, Width: 640, Height: 640}}}
}

func sdkCredit(id, name string) *sdk.ArtistCredit {
	return &sdk.ArtistCredit{Refs: sdkRef(sdk.EntityKind_ENTITY_KIND_ARTIST, "spotify:artist:"+id), Name: name}
}

var (
	fixtureCatalogTracks = []*sdk.Track{
		catalogTrack("ct-1", "The Summoning", "Take Me Back To Eden", "ar-sleeptoken", "Sleep Token", 390_000, 0),
		catalogTrack("ct-2", "Chokehold", "Take Me Back To Eden", "ar-sleeptoken", "Sleep Token", 232_000, 0),
		catalogTrack("ct-3", "Crystal Bones", "Gloom", "ar-hiatus", "Hiatus Kaiyote", 248_000, 1),
		catalogTrack("ct-4", "Lantern Year", "Gloom", "ar-hiatus", "Hiatus Kaiyote", 201_000, 1),
		catalogTrack("ct-5", "Night Terror", "Nightjar", "ar-vowws", "VOWWS", 219_000, 2),
	}
	fixtureCatalogArtists = []*sdk.Artist{
		{Refs: sdkRef(sdk.EntityKind_ENTITY_KIND_ARTIST, "spotify:artist:ar-hiatus"), Name: "Hiatus Kaiyote", Artwork: sdkArt("fixture:cover:1")},
		{Refs: sdkRef(sdk.EntityKind_ENTITY_KIND_ARTIST, "spotify:artist:ar-vowws"), Name: "VOWWS", Artwork: sdkArt("fixture:cover:2")},
		{Refs: sdkRef(sdk.EntityKind_ENTITY_KIND_ARTIST, "spotify:artist:ar-nightverses"), Name: "Night Verses", Artwork: sdkArt("fixture:cover:0")},
	}
	// Several albums answer one query, so the results grid has rows to
	// pack rather than a single card.
	fixtureCatalogAlbums = []*sdk.Album{
		catalogAlbum("ca-1", "Take Me Back To Eden", "ar-sleeptoken", "Sleep Token", 2023, 0),
		catalogAlbum("ca-2", "Gloom", "ar-hiatus", "Hiatus Kaiyote", 2022, 1),
		catalogAlbum("ca-3", "Nightjar", "ar-vowws", "VOWWS", 2020, 2),
		catalogAlbum("ca-4", "Night Cartography", "ar-hiatus", "Hiatus Kaiyote", 2021, 0),
		catalogAlbum("ca-5", "The Night Pilot", "ar-nightverses", "Night Verses", 2018, 1),
		catalogAlbum("ca-6", "Nightswimming", "ar-vowws", "VOWWS", 2016, 2),
		catalogAlbum("ca-7", "Last Night On Earth", "ar-sleeptoken", "Sleep Token", 2019, 0),
	}
	fixtureCatalogPlaylists = []*sdk.Playlist{
		{Refs: sdkRef(sdk.EntityKind_ENTITY_KIND_PLAYLIST, "spotify:playlist:cp-1"), Title: "Night Shift",
			Owner: &sdk.Owner{DisplayName: "aria.fm"}, TotalItems: 64, Artwork: sdkArt("fixture:cover:2")},
		{Refs: sdkRef(sdk.EntityKind_ENTITY_KIND_PLAYLIST, "spotify:playlist:cp-2"), Title: "Slow Burn",
			Owner: &sdk.Owner{DisplayName: "aria.fm"}, TotalItems: 48, Artwork: sdkArt("fixture:cover:0")},
	}
)

func catalogTrack(id, title, album, artistID, artist string, ms, cover int) *sdk.Track {
	return &sdk.Track{
		Refs:       sdkRef(sdk.EntityKind_ENTITY_KIND_TRACK, "spotify:track:"+id),
		Title:      title,
		Artists:    []*sdk.ArtistCredit{sdkCredit(artistID, artist)},
		DurationMs: uint32(ms),
		Album: &sdk.AlbumSummary{
			Refs:    sdkRef(sdk.EntityKind_ENTITY_KIND_ALBUM, "spotify:album:ca-"+itoa(cover+1)),
			Title:   album,
			Artwork: sdkArt(fmt.Sprintf("fixture:cover:%d", cover)),
		},
	}
}

func catalogAlbum(id, title, artistID, artist string, year, cover int) *sdk.Album {
	return &sdk.Album{
		Refs:        sdkRef(sdk.EntityKind_ENTITY_KIND_ALBUM, "spotify:album:"+id),
		Title:       title,
		Artists:     []*sdk.ArtistCredit{sdkCredit(artistID, artist)},
		AlbumType:   sdk.AlbumType_ALBUM_TYPE_ALBUM,
		ReleaseDate: &sdk.Date{Year: uint32(year), Month: 5, Day: 12},
		TotalTracks: 12,
		Artwork:     sdkArt(fmt.Sprintf("fixture:cover:%d", cover)),
	}
}
