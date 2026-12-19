package window

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// AlbumPage wraps its rows in <FrostPanel heroUrl={artistHero}>
// (AlbumPage.tsx:301), as the artist page's Popular list is: the frosted
// hero shows through the panel (aria.fm-i24e.19.48).
func TestAlbumTrackPanelHasTheFrostedHero(t *testing.T) {
	// The color of the panel between a row's title and its heart, with and
	// without a frost rendition of the hero in the artwork cache: an
	// all-white one, so the 12% it is drawn at shows.
	sample := func(kind, id, row string, withFrost bool) [3]uint8 {
		t.Helper()
		s, tt, _ := newTestShell(t, 1100, 800, false)
		if withFrost {
			white := image.NewRGBA(image.Rect(0, 0, 64, 64))
			for i := range white.Pix {
				white.Pix[i] = 255
			}
			s.art.put("frost:"+fixtureHeroURL, ui.NewBitmap(white))
			retouch(s)
		}
		s.navigate(route{kind: kind, id: id})
		retouch(s)
		for range 2 {
			settle(tt)
			tt.Advance(1500 * time.Millisecond)
			settle(tt)
			tt.Frame()
		}
		r, ok := tt.Find(row)
		if !ok {
			t.Fatalf("%s: no row %q", kind, row)
		}
		if withFrost {
			shot(t, tt, kind+"-panel-frost")
		}
		// The album's panel is drawn a slice a row (albumPanel): under an
		// even frost the slices must read as one card, with no seam and no
		// doubled band where two meet.
		if end, ok := tt.Find("Deep Cut 5"); ok && withFrost && kind == "album" {
			// The backdrop behind the panel shades off gently down the
			// page; a seam or a doubled band is a step from one pixel row
			// to the next.
			img := tt.Image()
			for y := int(r.Y) + 1; y < int(end.Y+end.H); y++ {
				a, b := img.RGBAAt(800, y-1), img.RGBAAt(800, y)
				if d := int(a.R) - int(b.R); d > 6 || d < -6 {
					t.Errorf("the album panel's slices don't tile: a step from %v to %v at y=%d", a, b, y)
					break
				}
			}
		}
		c := tt.Image().RGBAAt(800, int(r.Y+r.H/2))
		return [3]uint8{c.R, c.G, c.B}
	}
	a0, a1 := sample("artist", "ar-dayseeker", "Without Me", false), sample("artist", "ar-dayseeker", "Without Me", true)
	t.Logf("artist Popular panel: without frost %v, with %v", a0, a1)
	if a0 == a1 {
		t.Fatal("the artist panel shows no frost either: the probe is wrong")
	}
	b0, b1 := sample("album", "al-1", "Midnight Lucidity", false), sample("album", "al-1", "Midnight Lucidity", true)
	t.Logf("album panel: without frost %v, with %v", b0, b1)
	if b0 == b1 {
		t.Errorf("the album page's track panel draws no frosted hero (same pixel %v with and without a frost rendition)", b0)
	}
}

// From an artist to one of its albums, the frost is in hand (the album
// shares the artist's hero), and the track panel shows it from the start:
// under the page's cross-fade the slices paint in a layer whose painter has
// moved them, and the frost, placed in the window's coordinates, drew off
// there and jumped home as the transition ended (aria.fm-nkch).
func TestAlbumFromItsArtistHasItsFrostThroughTheTransition(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	s.art.put("frost:"+fixtureHeroURL, frostHero(t))
	retouch(s)
	s.navigate(route{kind: "artist", id: fixtureArtistID})
	retouch(s)
	restPage(tt)
	s.navigate(route{kind: "album", id: "al-1"})
	retouch(s)
	tt.Frame()
	// Answers land without moving the clock, which settle would run past
	// the transition.
	pump := func() {
		for {
			select {
			case fn := <-testUpdates:
				landUpdate(fn)
				tt.Frame()
			case <-time.After(30 * time.Millisecond):
				return
			}
		}
	}
	pump()
	// The panel right of a row's title, where only the panel and its frost
	// paint.
	panel := func() float64 {
		r, ok := tt.Find("Midnight Lucidity")
		if !ok {
			return -1
		}
		img := tt.Image()
		sc := float32(img.Bounds().Dx()) / 1280
		x0, y0 := int((r.X+350)*sc), int((r.Y+2)*sc)
		var sum, n float64
		for y := y0; y < y0+int(10*sc); y++ {
			for x := x0; x < x0+int(50*sc); x++ {
				c := img.RGBAAt(x, y)
				sum += 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
				n++
			}
		}
		return sum / n
	}
	var seen []float64
	for range 40 {
		if v := panel(); v >= 0 {
			seen = append(seen, v)
		}
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		pump()
	}
	if len(seen) == 0 {
		t.Fatalf("the album's rows never showed: %q", tt.Texts())
	}
	rest := seen[len(seen)-1]
	for i, v := range seen {
		if v < rest-1.5 {
			t.Fatalf("the panel read %.1f (frame %d), below where it rests, %.1f: its frost was off during the transition: %.1f", v, i, rest, seen)
		}
	}
}

// A numbered row's duration sits as far in from the row's right edge as its
// number does from the left: the number is centered in its lead square, a
// glyph's margin inside the padding, and the duration, flush to the
// padding, sat half as far in (aria.fm-kifv).
func TestNumberedRowDurationMirrorsTheNumber(t *testing.T) {
	for _, w := range []int{1280, 600} {
		s, tt, _ := newTestShell(t, w, 800, false)
		s.navigate(route{kind: "album", id: "al-1"})
		retouch(s)
		restPage(tt)
		r, ok := tt.Find("Midnight Lucidity") // the row, by its label
		if !ok {
			t.Fatalf("%d: no row: %q", w, tt.Texts())
		}
		img := tt.Image()
		sc := float32(img.Bounds().Dx()) / float32(w)
		lum := func(x, y int) float64 {
			c := img.RGBAAt(x, y)
			return 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
		}
		x0, x1 := int(r.X*sc), int((r.X+r.W)*sc)
		ym := int((r.Y + r.H/2) * sc)
		ground := lum(x0+1, int((r.Y+2)*sc))
		// The first and last columns with ink on the row's middle band:
		// the number on the left, the duration on the right.
		left, right := -1, -1
		for x := x0; x < x1; x++ {
			for y := ym - int(6*sc); y <= ym+int(6*sc); y++ {
				if lum(x, y) > ground+40 {
					if left < 0 {
						left = x
					}
					right = x
					break
				}
			}
		}
		if left < 0 {
			t.Fatalf("%d: no ink on the row", w)
		}
		in := float32(left-x0) / sc
		out := float32(x1-1-right) / sc
		if d := in - out; d > 4 || d < -4 {
			t.Errorf("%d wide: the number is %.0f in from the row's left, the duration %.0f from its right", w, in, out)
		}
	}
}

// An artwork row's duration keeps the numbered rows' margin too, so
// durations end one distance in from the edge across every track list
// (aria.fm-kifv): flush to the padding, it sat 8 DIPs from the row's fill.
func TestArtworkRowDurationKeepsTheMargin(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "library"})
	retouch(s)
	restPage(tt)
	r, ok := tt.Find("Sleeptalk") // the row, by its label
	if !ok {
		t.Fatalf("no row: %q", tt.Texts())
	}
	img := tt.Image()
	sc := float32(img.Bounds().Dx()) / 1280
	lum := func(x, y int) float64 {
		c := img.RGBAAt(x, y)
		return 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
	}
	x1 := int((r.X + r.W) * sc)
	ym := int((r.Y + r.H/2) * sc)
	ground := lum(x1-2, int((r.Y+2)*sc))
	right := -1
	for x := x1 - 1; x > x1-int(120*sc) && right < 0; x-- {
		for y := ym - int(6*sc); y <= ym+int(6*sc); y++ {
			if lum(x, y) > ground+40 {
				right = x
				break
			}
		}
	}
	if right < 0 {
		t.Fatal("no duration at the row's right end")
	}
	if out := float32(x1-1-right) / sc; out < 20 {
		t.Errorf("the duration ends %.0f from the row's right edge, against the numbered rows' ~24", out)
	}
}
