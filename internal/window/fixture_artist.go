package window

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"net/http"
	"strings"

	"aria.fm/internal/theme"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// The canned catalog behind the Artist and Station pages (aria.fm-epux.3):
// one artist with a hero photo, ten top tracks, a discography across all
// three release groups, twelve related artists, and a station snapshot.

const fixtureArtistID = "ar-dayseeker"

func init() {
	// The hero the artist page registers with the backdrop, and the frost
	// panel shows through its track list.
	fixtureArt = append(fixtureArt, func(a *artwork) {
		a.putImage(fixtureHeroURL, fixtureHeroImage())
	})
}

const fixtureHeroURL = "fixture:hero:dayseeker"

func (f *fixture) artistTrackArtist(id string) (*types.Artist, error) {
	if id != fixtureArtistID {
		if a, ok := fixtureRelated[id]; ok {
			return &a, nil
		}
		return nil, fixtureMissing("spotify 404: artist not found")
	}
	return &types.Artist{
		ID:   fixtureArtistID,
		URI:  "spotify:artist:" + fixtureArtistID,
		Name: "Dayseeker",
		// Largest first, as the Web API lists them: the hero, then the
		// medium avatar a card shows.
		Images: []types.Image{{URL: fixtureHeroURL, Width: 640, Height: 640}, {URL: "fixture:cover:1", Width: 160, Height: 160}},
		Genres: []string{"post-hardcore", "metalcore", "alternative metal", "emo"},
	}, nil
}

func (f *fixture) GetArtistMonthlyListeners(id string) (int64, error) {
	if id != fixtureArtistID {
		return 0, nil
	}
	return 1_284_000, nil
}

func (f *fixture) GetArtistAbout(id string) (*types.ArtistAbout, error) {
	if id != fixtureArtistID {
		return &types.ArtistAbout{}, nil
	}
	return fixtureAbout, nil
}

// fixtureAbout is made up, in the shape the service's answers have: an
// artist named in it, several paragraphs, five cities.
var fixtureAbout = &types.ArtistAbout{
	Followers: 486_213,
	BioOwn:    true,
	Bio: []types.BioParagraph{
		{{Text: "Dayseeker write heavy songs about quiet things: grief, distance, and the long drive home after both. What began as a post-hardcore band in a borrowed garage has grown softer at the edges and larger in the middle, without losing the voice at its center."}},
		{{Text: "The last two records were made at night, with the synthesizers left on. On the road they have shared stages with "}, {Text: "Spiritbox", ArtistID: "ar-spiritbox"}, {Text: " and played to rooms that knew every word before the record was out."}},
		{{Text: "They are at work on the next one. It will be louder, they say, and it will be sadder, and they do not see a contradiction in that."}},
	},
	Cities: []types.ArtistCity{
		{Name: "Los Angeles", Country: "US", Listeners: 21_480},
		{Name: "London", Country: "GB", Listeners: 18_902},
		{Name: "Sydney", Country: "AU", Listeners: 17_355},
		{Name: "São Paulo", Country: "BR", Listeners: 12_071},
		{Name: "Berlin", Country: "DE", Listeners: 9_648},
	},
	Links: []types.ArtistLink{
		{Name: "Instagram", URL: "https://instagram.com/example"},
		{Name: "Facebook", URL: "https://facebook.com/example"},
		{Name: "X", URL: "https://twitter.com/example"},
	},
}

func (f *fixture) GetArtistTopTracks(id string) ([]types.Track, error) {
	if id != fixtureArtistID {
		return nil, nil
	}
	return fixtureTopTracks, nil
}

func (f *fixture) GetArtistAlbums(id, includeGroups string, limit, offset int) (*types.AlbumsPage, error) {
	if id != fixtureArtistID {
		return &types.AlbumsPage{}, nil
	}
	items := fixtureDiscography
	return &types.AlbumsPage{Items: items, Limit: limit, Offset: offset, Total: len(items)}, nil
}

func (f *fixture) GetArtistRelated(id string) []types.Artist {
	if id != fixtureArtistID {
		return nil
	}
	return fixtureRelatedOrder
}

func (f *fixture) GetStation(seedURI string) (*types.StationView, error) {
	if seedURI != fixtureStationSeed {
		return nil, errors.New("spotify 404: no station for that seed")
	}
	return &types.StationView{
		Seed:     seedURI,
		Name:     "Dayseeker Radio",
		ImageURL: fixtureHeroURL,
		Tracks:   append(append([]types.Track{}, fixtureTopTracks...), fixtureSongs[:2]...),
	}, nil
}

func (f *fixture) PlayStation(string, []string) error { f.record("play-station"); return nil }
func (f *fixture) FollowArtists([]string) error       { f.record("follow"); return nil }
func (f *fixture) UnfollowArtists([]string) error     { f.record("unfollow"); return nil }
func (f *fixture) artistTrackAlbum(id string) (*types.Album, error) {
	for _, a := range fixtureDiscography {
		if a.ID == id {
			return &a, nil
		}
	}
	return nil, fixtureMissing("spotify 404: album not found")
}

const fixtureStationSeed = "spotify:artist:" + fixtureArtistID

// fixtureTopTracks are the artist's popular tracks: ten, so Show all has
// something to reveal past the five shown collapsed. The second is marked
// explicit, so the list shows an E among rows without one
// (aria.fm-0hrx.32).
var fixtureTopTracks = []types.Track{
	fixtureTrack("Sleeptalk", "Sleeptalk (Deluxe)", 223_000, 0),
	fixtureExplicit(fixtureTrack("Crawl Back To My Coffin", "Creature In The Black Night", 242_000, 1)),
	fixtureTrack("Without Me", "Dark Sun", 224_000, 2),
	fixtureTrack("Burial Plot", "Sleeptalk (Deluxe)", 205_000, 0),
	fixtureTrack("Neon Grave", "Dark Sun", 240_000, 2),
	fixtureTrack("Pale Moonlight", "Creature In The Black Night", 220_000, 1),
	fixtureTrack("Dreamstate", "Dark Sun", 218_000, 2),
	fixtureTrack("Midnight Lucidity", "Creature In The Black Night", 231_000, 1),
	fixtureTrack("Six Feet Of Static", "Sleeptalk (Deluxe)", 198_000, 0),
	fixtureTrack("Hollow Hymn", "Dark Sun", 236_000, 2),
}

// fixtureExplicit is t marked explicit.
func fixtureExplicit(t types.Track) types.Track {
	t.Explicit = true
	return t
}

// fixtureDiscography covers all three release groups, and carries a
// duplicate release so dedupeAlbums has something to collapse.
var fixtureDiscography = []types.Album{
	fixtureAlbum("al-0", "Sleeptalk (Deluxe)", "album", "2019-09-27", 0),
	fixtureAlbum("al-1", "Creature In The Black Night", "album", "2022-02-25", 1),
	fixtureAlbum("al-2", "Dark Sun", "album", "2024-10-04", 2),
	fixtureAlbum("al-2-eu", "Dark Sun", "album", "2024-10-11", 2),
	fixtureAlbum("al-3", "Without Me", "single", "2024-06-14", 1),
	fixtureAlbum("al-4", "Crash & Burn", "single", "2023-03-03", 0),
	fixtureAlbum("al-5", "The Deep End", "compilation", "2021-11-05", 2),
}

func fixtureAlbum(id, name, kind, released string, cover int) types.Album {
	return types.Album{
		ID: id, URI: "spotify:album:" + id, Name: name,
		AlbumType: kind, ReleaseDate: released, ReleaseDatePrecision: "day",
		Images:  []types.Image{{URL: fmt.Sprintf("fixture:cover:%d", cover)}},
		Artists: []types.Artist{{ID: fixtureArtistID, URI: "spotify:artist:" + fixtureArtistID, Name: "Dayseeker"}},
	}
}

// fixtureRelatedOrder is "Fans also like": twelve, so two complete rows
// leave something behind up to five cards to a row.
var fixtureRelatedOrder = []types.Artist{
	fixtureRelatedArtist("ar-holding-absence", "Holding Absence", 0),
	fixtureRelatedArtist("ar-bad-omens", "Bad Omens", 1),
	fixtureRelatedArtist("ar-erra", "ERRA", 2),
	fixtureRelatedArtist("ar-currents", "Currents", 0),
	fixtureRelatedArtist("ar-invent-animate", "Invent Animate", 1),
	fixtureRelatedArtist("ar-make-them-suffer", "Make Them Suffer", 2),
	fixtureRelatedArtist("ar-silent-planet", "Silent Planet", 0),
	fixtureRelatedArtist("ar-wage-war", "Wage War", 1),
	fixtureRelatedArtist("ar-the-plot-in-you", "The Plot In You", 2),
	fixtureRelatedArtist("ar-northlane", "Northlane", 0),
	fixtureRelatedArtist("ar-spiritbox", "Spiritbox", 1),
	fixtureRelatedArtist("ar-polaris", "Polaris", 2),
}

var fixtureRelated = func() map[string]types.Artist {
	m := map[string]types.Artist{}
	for _, a := range fixtureRelatedOrder {
		m[a.ID] = a
	}
	return m
}()

func fixtureRelatedArtist(id, name string, cover int) types.Artist {
	return types.Artist{
		ID: id, URI: "spotify:artist:" + id, Name: name,
		Images: []types.Image{{URL: fmt.Sprintf("fixture:cover:%d", cover)}},
	}
}

// fixtureHeroImage is a stand-in hero photo: wider than tall, so the
// backdrop's cover crop has something to crop, with a bright pool up top
// where the header's text sits.
func fixtureHeroImage() image.Image {
	const w, h = 960, 640
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			t := float64(y) / h
			c := theme.HSL(338+28*t, 42, 10+26*(1-t))
			r, g, b := float64(c.R), float64(c.G), float64(c.B)
			d := math.Hypot(float64(x)-w*0.46, float64(y)-h*0.3) / (w * 0.3)
			if d < 1 {
				k := (1 - d) * (1 - d)
				r, g, b = r+(246-r)*k, g+(226-g)*k, b+(214-b)*k
			}
			img.Set(x, y, color.RGBA{uint8(r), uint8(g), uint8(b), 255})
		}
	}
	return img
}

// fixtureMissing is the answer for something the fixture does not have: the
// 404 a page reads as nothing being there (aria.fm-0hrx.11). said is the
// error as it reads, its status first.
func fixtureMissing(said string) error {
	_, msg, _ := strings.Cut(said, ": ")
	return &webapi.APIError{Status: http.StatusNotFound, Message: msg}
}
