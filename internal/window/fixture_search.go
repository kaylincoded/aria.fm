package window

import (
	"fmt"
	"slices"
	"strings"

	sdk "aria.fm/sdk/schema/v1alpha1"
)

// The fixture's answers for the Search page and the command palette
// (aria.fm-epux.4): a canned catalog the provider "finds", so the page and
// the palette can be looked at without an account. The listener's own
// library — the saved tracks, albums, artists and playlists the palette
// pins above it — is the Library tabs' (fixture_librarytabs.go).

// Search matches the canned catalog on the title, the artists and the
// album, as a stub provider: enough of each kind for the tabs and the
// palette's four groups, none of it in the fixture's library, which the
// palette drops from the catalog groups (P4).
//
// It pages as the provider does (aria.fm-0hrx.6): limit of each kind asked
// for from offset on, and for a search of one kind where the list goes on
// and how long it is. searchServes, when set, is the most it serves to a
// page whatever it was asked for, which a service is free to do.
func (f *fixture) Search(query string, kinds []string, limit, offset int) (*sdk.SearchResponse, error) {
	if len(kinds) == 1 {
		f.record("search:" + kinds[0] + ":" + itoa(offset))
	} else {
		f.record("search")
	}
	if f.searchErr != nil && offset > 0 {
		return nil, f.searchErr
	}
	q := normQuery(query)
	if f.searchServes > 0 {
		limit = min(limit, f.searchServes)
	}
	r := &sdk.SearchResponse{}
	total := 0
	// list adds the hits of one kind from offset on, limit of them, and
	// counts them all.
	list := func(kind string, n int, hit func(i int) bool, add func(i int)) {
		if len(kinds) > 0 && !slices.Contains(kinds, kind) {
			return
		}
		total = 0
		for i := range n {
			if !hit(i) {
				continue
			}
			if total >= offset && total < offset+limit {
				add(i)
			}
			total++
		}
	}
	list("track", len(fixtureCatalogTracks), func(i int) bool {
		t := fixtureCatalogTracks[i]
		return catalogHit(q, t.GetTitle(), t.GetAlbum().GetTitle(), t.GetArtists())
	}, func(i int) {
		r.Items = append(r.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Track{Track: fixtureCatalogTracks[i]}})
	})
	list("artist", len(fixtureCatalogArtists), func(i int) bool {
		return catalogHit(q, fixtureCatalogArtists[i].GetName(), "", nil)
	}, func(i int) {
		r.Items = append(r.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Artist{Artist: fixtureCatalogArtists[i]}})
	})
	list("album", len(fixtureCatalogAlbums), func(i int) bool {
		a := fixtureCatalogAlbums[i]
		return catalogHit(q, a.GetTitle(), "", a.GetArtists())
	}, func(i int) {
		r.Items = append(r.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Album{Album: fixtureCatalogAlbums[i]}})
	})
	list("playlist", len(fixtureCatalogPlaylists), func(i int) bool {
		return catalogHit(q, fixtureCatalogPlaylists[i].GetTitle(), "", nil)
	}, func(i int) {
		r.Items = append(r.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Playlist{Playlist: fixtureCatalogPlaylists[i]}})
	})
	list("show", len(fixtureShows), func(i int) bool { return catalogHit(q, fixtureShows[i].Name, "", nil) }, func(i int) {
		r.Items = append(r.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Show{Show: catalogShow(&fixtureShows[i])}})
	})
	eps := &fixtureShows[0]
	list("episode", eps.TotalEpisodes, func(i int) bool { return catalogHit(q, fixtureEpisode(eps, i).Name, eps.Name, nil) }, func(i int) {
		e := fixtureEpisode(eps, i)
		r.Items = append(r.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Episode{Episode: catalogEpisode(&e)}})
	})
	if len(kinds) == 1 {
		n := uint32(total)
		r.Page = &sdk.PageInfo{Total: &n}
		if offset+limit < total {
			r.Page.NextCursor = itoa(offset + limit)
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

// A search for "lumen" has more of three kinds than a page holds, so the
// tabs have something to read on into (aria.fm-0hrx.6): forty-five tracks,
// twenty-seven albums and twenty-three artists, each numbered in the
// order the provider ranks it.
func init() {
	for i := range 45 {
		n := pad2(i + 1)
		fixtureCatalogTracks = append(fixtureCatalogTracks,
			catalogTrack("ct-lumen-"+n, "Lumen "+n, "Lumen Atlas", "ar-lumen-01", "Lumen Choir 01", 180_000+i*1_000, i%3))
	}
	for i := range 27 {
		n := pad2(i + 1)
		fixtureCatalogAlbums = append(fixtureCatalogAlbums,
			catalogAlbum("ca-lumen-"+n, "Lumen Atlas "+n, "ar-lumen-01", "Lumen Choir 01", 1990+i, i%3))
	}
	for i := range 23 {
		n := pad2(i + 1)
		fixtureCatalogArtists = append(fixtureCatalogArtists, &sdk.Artist{
			Refs: sdkCredit("ar-lumen-"+n, "").GetRefs(), Name: "Lumen Choir " + n, Artwork: sdkArt(fmt.Sprintf("fixture:cover:%d", i%3)),
		})
	}
}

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
