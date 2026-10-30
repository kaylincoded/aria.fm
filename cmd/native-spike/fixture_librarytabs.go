package main

import (
	"fmt"

	"aria.fm/pkg/types"
)

// The Library tabs' fixture data (aria.fm-epux.5): a Liked Songs
// collection long enough that the pager has something to page, and the
// saved albums, followed artists and playlists the other three tabs read.

// fixtureSavedTotal is how many tracks the fixture's Liked Songs holds —
// several pages of them, so the list's paging and its windowing are what
// the tests and the screenshots actually exercise.
const fixtureSavedTotal = 412

// fixtureSavedAll is the whole Liked Songs collection: the named tracks
// the other tests click on first, then enough beyond them to page.
func fixtureSavedAll() []types.Track {
	all := make([]types.Track, 0, fixtureSavedTotal)
	all = append(all, fixtureSongs...)
	words := []string{
		"Hollow", "Ember", "Static", "Vellum", "Glass", "Harrow", "Lantern",
		"Nocturne", "Pallid", "Quarry", "Rift", "Saltwater", "Tideline",
		"Umbra", "Vesper", "Wither", "Yearling", "Zephyr",
	}
	tails := []string{"Hymn", "Parade", "Winter", "Signal", "Chorus", "Ruin", "Lullaby", "Engine"}
	for i := len(all); i < fixtureSavedTotal; i++ {
		n := i - len(fixtureSongs)
		name := fmt.Sprintf("%s %s", words[n%len(words)], tails[(n/len(words))%len(tails)])
		if n >= len(words)*len(tails) {
			name = fmt.Sprintf("%s %s %d", words[n%len(words)], tails[(n/len(words))%len(tails)], n)
		}
		all = append(all, fixtureTrack(name, fixtureAlbumNames[n%len(fixtureAlbumNames)], 180_000+(n%90)*1000, n%3))
	}
	return all
}

var fixtureAlbumNames = []string{"Sleeptalk (Deluxe)", "Creature In The Black Night", "Dark Sun"}

// fixtureSavedTracks is one page of the collection, as /v1/me/tracks pages
// it: newest first, limit and offset honored, so the pager's cursor has
// something real to walk.
func fixtureSavedTracks(limit, offset int) *types.SavedTracksPage {
	all := fixtureSavedAll()
	page := &types.SavedTracksPage{Limit: limit, Offset: offset, Total: len(all)}
	for i := offset; i < min(offset+limit, len(all)); i++ {
		page.Items = append(page.Items, types.SavedTrack{Track: all[i]})
	}
	return page
}

func (f *fixture) GetSavedTracksAll() ([]types.SavedTrack, error) {
	all := fixtureSavedAll()
	out := make([]types.SavedTrack, 0, len(all))
	for _, t := range all {
		out = append(out, types.SavedTrack{Track: t})
	}
	return out, nil
}

// Play is the explicit-URI play the filter's "Shuffle matches" makes, and
// the context play a detail page makes; which one it was is what the
// record names.
func (f *fixture) Play(req types.PlayRequest) error {
	if len(req.URIs) > 0 {
		f.record("play-uris")
	} else {
		f.record("play-context")
	}
	return nil
}

func (f *fixture) SaveAlbums([]string) error        { f.record("save-album"); return nil }
func (f *fixture) RemoveSavedAlbums([]string) error { f.record("unsave-album"); return nil }
func (f *fixture) FollowArtists([]string) error     { f.record("follow"); return nil }
func (f *fixture) UnfollowArtists([]string) error   { f.record("unfollow"); return nil }
func (f *fixture) FollowPlaylist(string) error      { f.record("follow-playlist"); return nil }
func (f *fixture) UnfollowPlaylist(string) error    { f.record("unfollow-playlist"); return nil }

func (f *fixture) GetSavedAlbumsAll() ([]types.Album, error) { return fixtureAlbums, nil }

func (f *fixture) GetFollowedArtistsAll() ([]types.Artist, error) { return fixtureArtists, nil }

// fixtureArtists are the followed artists, and the artists the saved
// albums are credited to.
var fixtureArtists = []types.Artist{
	fixtureArtist("ar-dayseeker", "Dayseeker", 0),
	fixtureArtist("ar-holding-absence", "Holding Absence", 1),
	fixtureArtist("ar-loathe", "Loathe", 2),
	fixtureArtist("ar-sleep-token", "Sleep Token", 3),
	fixtureArtist("ar-boygenius", "boygenius", 4),
	fixtureArtist("ar-beyonce", "Beyoncé", 5),
	fixtureArtist("ar-lo-spirit", "Lø Spirit", 6),
	fixtureArtist("ar-deftones", "Deftones", 7),
	fixtureArtist("ar-chelsea-wolfe", "Chelsea Wolfe", 8),
	fixtureArtist("ar-svalbard", "Svalbard", 9),
	fixtureArtist("ar-wednesday", "Wednesday", 0),
	fixtureArtist("ar-narrow-head", "Narrow Head", 1),
}

func fixtureArtist(id, name string, cover int) types.Artist {
	return types.Artist{
		ID: id, URI: "spotify:artist:" + id, Name: name,
		Images: []types.Image{{URL: fmt.Sprintf("fixture:cover:%d", cover)}},
	}
}

// fixtureAlbums are the saved albums, with the release dates the cards'
// second line reads a year from.
var fixtureAlbums = buildFixtureAlbums()

func buildFixtureAlbums() []types.Album {
	titles := []struct {
		name, artist, date string
	}{
		{"Dark Sun", "ar-dayseeker", "2022-11-11"},
		{"Sleeptalk (Deluxe)", "ar-dayseeker", "2020-05-15"},
		{"The Greatest Mistake Of My Life", "ar-holding-absence", "2021-04-16"},
		{"I Let It In And It Took Everything", "ar-loathe", "2020-04-10"},
		{"Take Me Back To Eden", "ar-sleep-token", "2023-05-19"},
		{"the record", "ar-boygenius", "2023-03-31"},
		{"RENAISSANCE", "ar-beyonce", "2022-07-29"},
		{"Nothing Lasts Forever", "ar-lo-spirit", "2021-09-03"},
		{"Ohms", "ar-deftones", "2020-09-25"},
		{"Birth Of Violence", "ar-chelsea-wolfe", "2019-09-13"},
		{"When I Die, Will I Get Better?", "ar-svalbard", "2020-09-25"},
		{"Rat Saw God", "ar-wednesday", "2023-04-07"},
		{"Moments Of Clarity", "ar-narrow-head", "2023-02-10"},
		{"Creature In The Black Night", "ar-dayseeker", "2024-10-11"},
	}
	out := make([]types.Album, 0, len(titles))
	for i, t := range titles {
		var credit types.Artist
		for _, a := range fixtureArtists {
			if a.ID == t.artist {
				credit = a
				break
			}
		}
		id := fmt.Sprintf("al-saved-%d", i)
		out = append(out, types.Album{
			ID: id, URI: "spotify:album:" + id, Name: t.name,
			Artists:     []types.Artist{credit},
			ReleaseDate: t.date,
			Images:      []types.Image{{URL: fmt.Sprintf("fixture:cover:%d", i%len(fixtureHues))}},
		})
	}
	return out
}

// fixturePlaylists are the listener's playlists; the last two are someone
// else's, as a followed playlist is, so the card menus differ.
var fixturePlaylists = []types.Playlist{
	fixturePlaylist("pl-1", "Late Night Drive", "listener", "Kaylin", 0),
	fixturePlaylist("pl-2", "Gym", "listener", "Kaylin", 1),
	fixturePlaylist("pl-3", "Slowcore Sunday", "listener", "Kaylin", 2),
	fixturePlaylist("pl-4", "Winter Tour Van", "listener", "Kaylin", 3),
	fixturePlaylist("pl-5", "Songs To Stare At A Wall To", "listener", "Kaylin", 4),
	fixturePlaylist("pl-6", "Heavy Rotation", "listener", "Kaylin", 5),
	fixturePlaylist("pl-7", "Dayseeker Radio", "spotify", "Spotify", 6),
	fixturePlaylist("pl-8", "Shoegaze Classics", "spotify", "Spotify", 7),
}

func fixturePlaylist(id, name, ownerID, owner string, cover int) types.Playlist {
	return types.Playlist{
		ID: id, URI: "spotify:playlist:" + id, Name: name,
		Owner:  types.UserRef{ID: ownerID, DisplayName: owner, URI: "spotify:user:" + ownerID},
		Images: []types.Image{{URL: fmt.Sprintf("fixture:cover:%d", cover%len(fixtureHues))}},
	}
}
