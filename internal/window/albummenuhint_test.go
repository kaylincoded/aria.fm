package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The album menu of a Library card, of an artist page's card and of the
// bar's cover goes to the artist with no hint in the TSX (LibraryGrids.tsx:95,
// ArtistPage.tsx:228, NowPlayingBar.tsx:407 pass a navArtist that only
// navigates), so the artist page opened on its whole skeleton while the
// palette's and the album page's menus paint its header at once. Every album
// menu hints now (aria.fm-i24e.33, PARITY.md, decided native).
func TestEveryAlbumMenuGoToArtistPaintsTheHeader(t *testing.T) {
	track := fixtureSongs[3] // what the fixture plays
	if len(track.Artists) == 0 {
		t.Fatal("setup: the playing track has no artists")
	}
	for _, c := range []struct {
		where  string
		open   func(s *Shell, tt *ui.Tester)
		artist string
	}{
		{"a Library card", func(s *Shell, tt *ui.Tester) {
			s.tab = "albums"
			retouch(s)
			restPage(tt)
			if err := tt.RightClick("Ohms"); err != nil {
				t.Fatal(err)
			}
		}, ""},
		{"the bar's cover", func(s *Shell, tt *ui.Tester) {
			// The fixture's playing track's album lists no artists; give
			// it the track's.
			tr := *s.st.track
			tr.Album.Artists = tr.Artists
			s.st.track = &tr
			retouch(s)
			restPage(tt)
			cover, ok := tt.Find("Go to album " + track.Album.Name)
			if !ok {
				t.Fatalf("the bar has no cover: %q", tt.Texts())
			}
			tt.RightClickAt(ui.Point{X: cover.X + cover.W/2, Y: cover.Y + cover.H/2})
		}, ""},
	} {
		s, tt, _ := newTestShell(t, 1280, 1200, false)
		holdEntities(t, s)
		c.open(s, tt)
		settle(tt)
		if err := tt.Click("Go to artist"); err != nil {
			t.Fatalf("%s: %v (the menu: %q)", c.where, err, tt.Texts())
		}
		id := c.artist
		if id == "" {
			id = s.nav.current().id
		}
		hintedFrame(t, s, tt, c.where+"'s album menu", "artist", id, "ARTIST")
	}
}
