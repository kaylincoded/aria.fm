package window

import (
	"fmt"

	"aria.fm/pkg/types"
)

// The fixture's albums and playlists, for the Album and Playlist pages
// (aria.fm-epux.2). al-1 holds more tracks than its first page and pl-1
// more items than its own, so the second fetch each page makes has
// something to add; pl-1 also carries an item Spotify returned without a
// track, which the page drops.

var fixtureArtist = types.Artist{
	ID: "ar-dayseeker", URI: "spotify:artist:ar-dayseeker", Name: "Dayseeker",
	Images: []types.Image{{URL: "fixture:cover:1", Width: 640, Height: 640}},
}

// fixtureAlbumMeta is each fixture album's type, release date and how
// many tracks it has in all.
var fixtureAlbumMeta = map[string]struct {
	kind, released, precision string
	total                     int
}{
	"al-0": {"album", "2019-09-06", "day", 11},
	"al-1": {"album", "2015-10", "month", 14},
	"al-2": {"single", "2022", "year", 3},
}

func (f *fixture) albumTrackAlbum(id string) (*types.Album, error) {
	f.record("album")
	// al-hint is what a list or search response carries: no track list at
	// all, which the page must survive.
	if id == "al-hint" {
		return &types.Album{
			ID: id, URI: "spotify:album:" + id, Name: "Hinted Only", AlbumType: "compilation",
			Artists: []types.Artist{{ID: fixtureArtist.ID, URI: fixtureArtist.URI, Name: fixtureArtist.Name}},
		}, nil
	}
	meta, ok := fixtureAlbumMeta[id]
	if !ok {
		return nil, fixtureMissing("spotify 404: no album " + id)
	}
	all := f.onDiscs(id, fixtureAlbumTracks(id, meta.total))
	page := min(len(all), fixtureAlbumPage)
	if day, ok := f.albumReleased[id]; ok {
		meta.released, meta.precision = day, "day"
	}
	return &types.Album{
		ID: id, URI: "spotify:album:" + id, Name: fixtureAlbumName(id),
		Images:      []types.Image{{URL: fixtureCoverURL(id), Width: 640, Height: 640}},
		Artists:     []types.Artist{{ID: fixtureArtist.ID, URI: fixtureArtist.URI, Name: fixtureArtist.Name}},
		ReleaseDate: meta.released, ReleaseDatePrecision: meta.precision,
		AlbumType: meta.kind, TotalTracks: meta.total,
		Tracks: &types.AlbumTracksPage{Items: all[:page], Total: meta.total},
	}, nil
}

func (f *fixture) GetAlbumTracksAll(id string, offset int) ([]types.Track, error) {
	f.record("album-rest")
	meta := fixtureAlbumMeta[id]
	all := f.onDiscs(id, fixtureAlbumTracks(id, meta.total))
	if offset >= len(all) {
		return nil, nil
	}
	return all[offset:], nil
}

func (f *fixture) albumTrackArtist(id string) (*types.Artist, error) {
	f.record("artist")
	a := fixtureArtist
	a.ID, a.URI = id, "spotify:artist:"+id
	return &a, nil
}

// fixtureAlbumPage is how many tracks GetAlbum returns inline, as
// Spotify's own first page is capped.
const fixtureAlbumPage = 10

func fixtureAlbumName(id string) string {
	for _, t := range fixtureSongs {
		if t.Album.ID == id {
			return t.Album.Name
		}
	}
	return "Unknown Album"
}

func fixtureCoverURL(id string) string {
	for _, t := range fixtureSongs {
		if t.Album.ID == id {
			return artURL(t.Album.Images, "large")
		}
	}
	return ""
}

// fixtureAlbumTracks is the album's full track list: the liked songs that
// belong to it first, then filler up to its total.
func fixtureAlbumTracks(id string, total int) []types.Track {
	out := make([]types.Track, 0, total)
	for _, t := range fixtureSongs {
		if t.Album.ID == id {
			t.TrackNumber = len(out) + 1
			out = append(out, t)
		}
	}
	for len(out) < total {
		n := len(out) + 1
		t := fixtureTrack(fmt.Sprintf("Deep Cut %d", n), fixtureAlbumName(id), 180_000+n*3_000, fixtureCoverIndex(id))
		t.TrackNumber = n
		out = append(out, t)
	}
	return out[:total]
}

// onDiscs numbers an album's tracks as the response does: every track
// says its disc, and the numbers start again on each. An album the test
// did not split (albumDiscs) is one disc.
func (f *fixture) onDiscs(id string, tracks []types.Track) []types.Track {
	first, split := f.albumDiscs[id]
	for i := range tracks {
		tracks[i].DiscNumber = 1
		if split && i >= first {
			tracks[i].DiscNumber, tracks[i].TrackNumber = 2, i-first+1
		}
	}
	return tracks
}

func fixtureCoverIndex(id string) int {
	switch id {
	case "al-1":
		return 1
	case "al-2":
		return 2
	}
	return 0
}

// fixturePlaylists are the two the fixture's GetMyPlaylistsAll lists, as
// their detail endpoint returns them.
func (f *fixture) GetPlaylist(id string) (*types.Playlist, error) {
	f.record("playlist")
	switch id {
	case "pl-1":
		all := fixturePlaylistItems(9)
		return &types.Playlist{
			ID: id, URI: "spotify:playlist:" + id, Name: "Late Night Drive",
			Description: "Headlights &amp; <a href=\"#\">long roads</a>.",
			Owner:       types.UserRef{ID: "listener", DisplayName: "Kaylin", URI: "spotify:user:listener"},
			Public:      false,
			Tracks:      &types.PlaylistTracksPage{Items: all[:6], Total: 9},
		}, nil
	case "pl-2":
		all := fixturePlaylistItems(4)
		return &types.Playlist{
			ID: id, URI: "spotify:playlist:" + id, Name: "Gym",
			Images: []types.Image{{URL: "fixture:cover:2", Width: 640, Height: 640}},
			Owner:  types.UserRef{ID: "someone-else", DisplayName: "Spotify", URI: "spotify:user:someone-else"},
			Public: true,
			Tracks: &types.PlaylistTracksPage{Items: all, Total: len(all)},
		}, nil
	}
	return nil, fixtureMissing("spotify 404: no playlist " + id)
}

func (f *fixture) GetPlaylistTracksAll(id string, offset, total int) ([]types.PlaylistTrack, error) {
	f.record("playlist-rest")
	all := fixturePlaylistItems(total)
	if offset >= len(all) {
		return nil, nil
	}
	return all[offset:], nil
}

func (f *fixture) CreatePlaylist(name, description string) (*types.Playlist, error) {
	f.record("create-playlist")
	return &types.Playlist{
		ID: "pl-new", URI: "spotify:playlist:pl-new", Name: name, Description: description,
		Owner:  types.UserRef{ID: "listener", DisplayName: "Kaylin", URI: "spotify:user:listener"},
		Tracks: &types.PlaylistTracksPage{},
	}, nil
}

func (f *fixture) ChangePlaylistDetails(playlistID, name, description string, public bool) error {
	f.record("change-playlist")
	return nil
}

func (f *fixture) UnfollowPlaylist(playlistID string) error {
	f.record("unfollow-playlist")
	return nil
}

// fixturePlaylistItems is a playlist's items: the liked songs, repeated
// to length, with the fourth one missing its track as Spotify returns a
// pulled one.
func fixturePlaylistItems(total int) []types.PlaylistTrack {
	out := make([]types.PlaylistTrack, 0, total)
	for i := range total {
		if i == 3 {
			out = append(out, types.PlaylistTrack{AddedBy: types.UserRef{ID: "listener"}})
			continue
		}
		t := fixtureSongs[i%len(fixtureSongs)]
		out = append(out, types.PlaylistTrack{
			AddedAt: "2026-01-0" + itoa(i%9+1) + "T00:00:00Z",
			AddedBy: types.UserRef{ID: "listener"},
			Track:   &t,
		})
	}
	return out
}
