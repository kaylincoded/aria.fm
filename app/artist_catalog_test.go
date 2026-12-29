package app

import (
	"errors"
	"strings"
	"testing"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// Trimmed from what pathfinder answered on 2026-12-26 (aria.fm-gq6v).
const (
	topTracksAnswer = `{"data":{"artistUnion":{"discography":{"topTracks":{"items":[
{"track":{"albumOfTrack":{"coverArt":{"sources":[{"url":"https://i.scdn.co/image/a"}]},"uri":"spotify:album:al1"},
 "artists":{"items":[{"profile":{"name":"Hollywood Undead"},"uri":"spotify:artist:ar1"}]},
 "contentRating":{"label":"EXPLICIT"},"duration":{"totalMilliseconds":170109},"id":"t1","name":"HAPPY FEELS LIKE",
 "playability":{"playable":true},"uri":"spotify:track:t1"}},
{"track":{"albumOfTrack":{"uri":"spotify:album:al2"},"contentRating":{"label":"NONE"},"id":"t2","name":"ONE MORE TIME","uri":"spotify:track:t2"}}
]}}}}}`
	discographyAnswer = `{"data":{"artistUnion":{"discography":{"all":{"totalCount":140,"items":[
{"releases":{"items":[{"coverArt":{"sources":[{"height":300,"url":"m","width":300},{"height":64,"url":"s","width":64},{"height":640,"url":"l","width":640}]},
 "date":{"isoString":"2026-11-06T00:00:00Z","precision":"DAY"},"id":"al2","name":"ONE MORE TIME","playability":{"playable":true},"tracks":{"totalCount":1},"type":"SINGLE","uri":"spotify:album:al2"}]}},
{"releases":{"items":[{"date":{"isoString":"2019-01-01T00:00:00Z","precision":"YEAR"},"id":"al3","name":"An EP","tracks":{"totalCount":5},"type":"EP","uri":"spotify:album:al3"}]}},
{"releases":{"items":[{"date":{"isoString":"2018-01-01T00:00:00Z","precision":"DAY"},"id":"al4","name":"Not here","playability":{"playable":false},"type":"ALBUM","uri":"spotify:album:al4"}]}}
]}}}}}`
)

func refusedArtistApp(t *testing.T, bodies ...string) (*App, *fakeAPI, *overviewPlayer) {
	p := &overviewPlayer{bodies: bodies}
	a := overviewApp(t, p)
	api := newFakeAPI()
	a.api = api
	a.spotifyUserCountry = "US"
	api.err["GetArtistTopTracks"] = &webapi.APIError{Status: 403, Message: "Forbidden"}
	api.err["GetArtistAlbums"] = &webapi.APIError{Status: 400, Message: "Invalid limit"}
	return a, api, p
}

func TestTopTracksComeFromTheSessionWhenTheClientIDIsRefused(t *testing.T) {
	a, api, _ := refusedArtistApp(t, topTracksAnswer, topTracksAnswer)
	api.ret["GetTracks"] = []types.Track{{ID: "t1", Name: "HAPPY FEELS LIKE", Album: types.Album{Name: "Its album"}}}
	got, err := a.GetArtistTopTracks("ar1")
	if err != nil || len(got) != 2 || got[0].Album.Name != "Its album" {
		t.Fatalf("got %+v, %v; want both songs, the first with its album named", got, err)
	}
	// What could not be read by id stands as the session had it.
	if got[1].Name != "ONE MORE TIME" || got[1].Album.ID != "al2" || got[1].Explicit {
		t.Errorf("second: %+v", got[1])
	}
	delete(api.ret, "GetTracks")
	api.err["GetTracks"] = errors.New("down")
	got, err = a.GetArtistTopTracks("ar1")
	if err != nil || len(got) != 2 || !got[0].Explicit || got[0].DurationMs != 170109 || got[0].Artists[0].ID != "ar1" {
		t.Errorf("without the read by id: %+v, %v", got, err)
	}
	if n := api.count("GetArtistTopTracks"); n != 1 {
		t.Errorf("the refused call was made %d times, want once", n)
	}
}

func TestReleasesComeFromTheSessionWhenTheClientIDIsRefused(t *testing.T) {
	album := strings.NewReplacer("SINGLE", "ALBUM", "al2", "al9", "EP", "ALBUM", "al3", "al8").Replace(discographyAnswer)
	a, api, p := refusedArtistApp(t, discographyAnswer, discographyAnswer, album)
	api.ret["GetArtist"] = &types.Artist{ID: "ar1", Name: "Hollywood Undead"}
	page, err := a.GetArtistAlbums("ar1", "album,single,compilation", 50, 0)
	if err != nil || page.Total != 140 || len(page.Items) != 6 || p.calls != 3 {
		t.Fatalf("got %+v, %v; want the two of each of three pages that can be played, of 140", page, err)
	}
	one, ep := page.Items[0], page.Items[1]
	if one.ReleaseDate != "2026-11-06" || one.AlbumType != "single" || one.Images[0].Width != 640 || one.Images[2].Width != 64 || one.Artists[0].Name != "Hollywood Undead" {
		t.Errorf("first: %+v", one)
	}
	if ep.ReleaseDate != "2019" || ep.ReleaseDatePrecision != "year" || ep.AlbumType != "single" || ep.TotalTracks != 5 {
		t.Errorf("the EP: %+v", ep)
	}
	// The albums are past the newest fifty.
	if page.Items[4].AlbumType != "album" || !strings.Contains(p.urls[2], "offset%22%3A100") {
		t.Errorf("the last page: %+v, asked %s", page.Items[4], p.urls[2])
	}
	if !strings.Contains(p.urls[0], "queryArtistDiscographyAll") {
		t.Errorf("asked %s", p.urls[0])
	}
}

// An account our own Client ID serves, and a failure that is no refusal,
// never reach the session.
func TestArtistReadsStayOnTheWebAPIUnlessRefused(t *testing.T) {
	a, api, p := refusedArtistApp(t, topTracksAnswer)
	delete(api.err, "GetArtistTopTracks")
	api.ret["GetArtistTopTracks"] = []types.Track{{ID: "web"}}
	if got, err := a.GetArtistTopTracks("ar1"); err != nil || got[0].ID != "web" {
		t.Errorf("got %+v, %v", got, err)
	}
	api.err["GetArtistTopTracks"] = &webapi.APIError{Status: 500}
	if _, err := a.GetArtistTopTracks("ar1"); err == nil || p.calls != 0 {
		t.Errorf("err %v, %d asks of the session", err, p.calls)
	}
	// Too many requests is for now, not for good.
	api.err["GetArtistTopTracks"] = &webapi.APIError{Status: 429}
	if got, err := a.GetArtistTopTracks("ar1"); err != nil || len(got) != 2 || a.artistReadsRefused.Load() {
		t.Errorf("after a 429: %d songs, %v, remembered %v", len(got), err, a.artistReadsRefused.Load())
	}
}
