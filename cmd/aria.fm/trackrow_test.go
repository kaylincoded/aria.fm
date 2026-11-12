package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// popularRows opens the fixture artist's page with tracks as its Popular
// list: rows with the track number, a wrapping title and, from 768 wide,
// the album column.
func popularRows(t *testing.T, w, h int, tracks ...types.Track) (*shell, *ui.Tester, chan string) {
	t.Helper()
	s, tt, calls, rb := rowsShell(t, w, h, false)
	rb.top = tracks
	s.navigate(route{kind: "artist", id: fixtureArtistID})
	settle(tt)
	return s, tt, calls
}

// rowTrack is a fixture track with its name and album name replaced.
func rowTrack(i int, name, album string) types.Track {
	t := fixtureTopTracks[i]
	t.ID, t.URI = "row-"+itoa(i), "spotify:track:row-"+itoa(i)
	if name != "" {
		t.Name = name
	}
	if album != "" {
		t.Album.Name = album
	}
	return t
}

// rowHeart is where a row's heart is from 768 wide, by TrackRow's own
// geometry (every heart shares one label, so Find can't pick a row's): the
// duration is the row's last cell, 48 wide, and before it, a 12 gap apart,
// come the 26-wide add-to-queue button and the 26-wide heart.
func rowHeart(row ui.Rect) ui.Rect {
	const dur, gap, btn = 48, 12, 26
	right := row.X + row.W - 8 // the row's own padding
	x := right - dur - gap - btn - gap - btn
	return ui.Rect{X: x, Y: row.Y, W: btn, H: row.H}
}

// TrackRow's album column is `min-w-0 flex-1 truncate` with a `truncate
// max-w-full` button in it: a name wider than the column ends inside it
// (aria.fm-i24e.19.14).
func TestAlbumColumnStaysInItsCell(t *testing.T) {
	const long = "Creature In The Black Night (Deluxe Tenth Anniversary Edition) [Remastered and Expanded, With Demos and Live Sessions]"
	for _, w := range []int{1100, 800} {
		_, tt, _ := popularRows(t, w, 800,
			rowTrack(0, "Plain Title", long),
			rowTrack(1, "Another Title", "Short"),
		)
		shot(t, tt, "row-long-album-"+itoa(w))
		album, ok := tt.Find(long)
		if !ok {
			t.Fatalf("%d: no album column for the long name: %q", w, tt.Texts())
		}
		row, ok := tt.Find("Plain Title")
		if !ok {
			t.Fatalf("%d: no row", w)
		}
		heart := rowHeart(row)
		t.Logf("%d: album x=%.0f..%.0f, heart x=%.0f, row ends x=%.0f", w, album.X, album.X+album.W, heart.X, row.X+row.W)
		if album.X+album.W > heart.X {
			t.Errorf("%d wide: the album name runs %.0fpx past the heart's left edge (ends x=%.0f, row ends x=%.0f)",
				w, album.X+album.W-heart.X, album.X+album.W, row.X+row.W)
		}
		if album.W < 40 {
			t.Errorf("%d wide: the album column is %.0fpx wide", w, album.W)
		}
	}
}
