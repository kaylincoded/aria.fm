package window

import (
	"testing"
	"time"

	"aria.fm/pkg/types"
)

// Lists keyed by an id that can repeat: two rows under one key share one
// state, so a hover lights both and a click fires both, and the Tester
// panics where the app only logs. Each list carries what tells its rows
// apart, as the playlist page's does (aria.fm-i24e.19.48).
func TestListsSurviveARepeatedID(t *testing.T) {
	dup := fixtureSongs[0]
	cases := []struct {
		name  string
		setup func(rb *rowsBackend, s *Shell)
		// label is what the list's rows are named, and rows how many of
		// them there must be (0: the two album cards, by their names).
		label string
		rows  int
	}{
		{"artist top tracks (the same URI twice)", func(rb *rowsBackend, s *Shell) {
			rb.top = []types.Track{dup, dup}
			s.update(func() { s.navigate(route{kind: "artist", id: fixtureArtistID}) })
		}, dup.Name, 2},
		{"artist albums (one id, two names)", func(rb *rowsBackend, s *Shell) {
			rb.artistAlbums = []types.Album{
				{ID: "same", Name: "One", AlbumType: "album", ReleaseDate: "2020"},
				{ID: "same", Name: "Two", AlbumType: "album", ReleaseDate: "2021"},
			}
			s.update(func() { s.navigate(route{kind: "artist", id: fixtureArtistID}) })
		}, "", 0},
		{"related artists (the same id twice)", func(rb *rowsBackend, s *Shell) {
			rb.related = []types.Artist{{ID: "r", Name: "Related Twice"}, {ID: "r", Name: "Related Twice"}}
			s.update(func() { s.navigate(route{kind: "artist", id: fixtureArtistID}) })
		}, "Related Twice", 2},
		{"Liked Songs (the same track twice in one page)", func(rb *rowsBackend, s *Shell) {
			s.update(func() {
				s.setLikedSongs(&types.SavedTracksPage{Items: []types.SavedTrack{{Track: dup}, {Track: fixtureSongs[1]}, {Track: dup}}, Total: 3})
			})
		}, dup.Name, 2},
		{"Liked Songs (two tracks with no URI)", func(rb *rowsBackend, s *Shell) {
			a, b := types.Track{Name: "Local File"}, types.Track{Name: "Local File"}
			s.update(func() {
				s.setLikedSongs(&types.SavedTracksPage{Items: []types.SavedTrack{{Track: a}, {Track: b}}, Total: 2})
			})
		}, "Local File", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Tall enough for the artist page's last section: it builds the
			// rows in view (aria.fm-i24e.32).
			s, tt, _, rb := rowsShell(t, 1280, 2600, true)
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%.200v", r)
				}
			}()
			tc.setup(rb, s)
			settle(tt)
			tt.Advance(time.Second)
			settle(tt)
			if tc.rows == 0 {
				for _, want := range []string{"One", "Two"} {
					if !tt.HasText(want) {
						t.Errorf("no card for %q", want)
					}
				}
				return
			}
			n := 0
			for _, x := range tt.Texts() {
				if x == tc.label {
					n++
				}
			}
			if n < tc.rows {
				t.Errorf("%q is on screen %d times, want a row for each of %d", tc.label, n, tc.rows)
			}
		})
	}
}
