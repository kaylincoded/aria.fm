package window

import (
	"image"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// skeletonProbe draws n skeleton rows at the top left of a window w wide
// and returns the frame.
func skeletonProbe(t *testing.T, w, n int) (*Shell, *image.RGBA) {
	t.Helper()
	RegisterFonts()
	newFlight()
	s := newShell(newFixture(), func(fn func()) { fn() })
	// The window's width, which the shell's view keeps in s.winW and the
	// rows read in 1.0 where v0.11's read c.Size(): the probe draws them
	// without the view (aria.fm-gt8g).
	s.winW = float32(w)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Background(style.RGB(0, 0, 0))).Children(func() {
			s.skeletonRows(n)
		})
	}, float32(w), 400)
	t.Cleanup(tt.Close)
	tt.Frame()
	shot(t, tt, "skeleton-rows-"+itoa(w))
	return s, tt.Image()
}

// SkeletonRow (Skeleton.tsx:4-16) is the shape of a TrackRow: `gap-3 px-2
// py-1.5` around a 40px cover, a title bar half the text column wide over
// a third-width bar at 60%, an album bar (w-32, from md) and a duration
// bar (w-10) at 40% on the right; SkeletonRows stacks them 2 apart
// (aria.fm-i24e.19.48).
func TestSkeletonRowsAreTheFiveBoxes(t *testing.T) {
	for _, w := range []int{1100, 600} {
		_, img := skeletonProbe(t, w, 3)
		lit := func(x, y int) bool { c := img.RGBAAt(x, y); return c.R > 8 || c.G > 8 || c.B > 8 }
		at := func(x, y int) uint8 { return img.RGBAAt(x, y).R }
		const mid = 6 + 20 // the first row's middle line
		// The cover: 40 square, 8 in and 6 down.
		if !lit(8+20, mid) || lit(4, mid) || lit(8+20, 2) {
			t.Errorf("%d wide: no 40px cover at (8, 6)", w)
		}
		// The duration bar: 40 wide, 12 tall, ending 8 from the right.
		if !lit(w-8-20, mid) {
			t.Errorf("%d wide: no duration bar at the row's right end", w)
		}
		// The album bar: 128 wide, a 12 gap before the duration bar, from
		// 768 only.
		albumX := w - 8 - 40 - 12 - 64
		if got, want := lit(albumX, mid), w >= bpMD; got != want {
			t.Errorf("%d wide: album bar drawn %v, want %v", w, got, want)
		}
		// The text column runs from after the cover and its gap to before
		// the right-hand bars and theirs.
		colL, colR := 8+40+12, w-8-40-12
		if w >= bpMD {
			colR -= 128 + 12
		}
		colW := colR - colL
		titleY, subY := 6+20-9+6, 6+20+9-5 // 12 over 10, 6 apart, centered
		if !lit(colL+colW/2-6, titleY) || lit(colL+colW/2+6, titleY) {
			t.Errorf("%d wide: the title bar is not half the text column (%d) wide", w, colW)
		}
		if !lit(colL+colW/3-6, subY) || lit(colL+colW/3+6, subY) {
			t.Errorf("%d wide: the second bar is not a third of the text column (%d) wide", w, colW)
		}
		// 60% and 40% of the secondary: each dimmer than the one before.
		title, sub, dur := at(colL+10, titleY), at(colL+10, subY), at(w-8-20, mid)
		if title <= sub || sub <= dur {
			t.Errorf("%d wide: the bars' strengths are %d, %d, %d; want full, 60%% and 40%%", w, title, sub, dur)
		}
		// The second row starts 52 + 2 down.
		if !lit(8+20, 54+6+2) || lit(8+20, 54+2) || lit(8+20, 52+1) {
			t.Errorf("%d wide: the second row's cover does not start at y=%d (52 high, 2 apart)", w, 54+6)
		}
	}
}

// The Library's skeleton stands where the rows that replace it will: the
// list's padding once, not twice.
func TestLibrarySkeletonSitsWhereTheRowsDo(t *testing.T) {
	s, tt, _ := newTestShell(t, 1100, 800, true)
	row, ok := tt.Find("Sleeptalk")
	if !ok {
		t.Fatal("no first row")
	}
	// The first fetch still out: nothing held, nothing failed. Written as
	// a handler and settled, so the window draws it, as v0.11 drew it on
	// the next frame (aria.fm-gt8g.26).
	poke(s, func() { s.songs.tracks, s.songs.loaded, s.songs.inFlight = nil, false, true })
	settle(tt)
	if _, ok := tt.Find("Sleeptalk"); ok {
		t.Fatal("the loaded rows are still drawn: the skeleton is not showing")
	}
	shot(t, tt, "library-skeleton-1100")
	img := tt.Image()
	y := int(row.Y) + 6 + 20 // the middle of where the first cover was
	left := -1
	for x := int(row.X) - 8; x < int(row.X)+80; x++ {
		if c := img.RGBAAt(x, y); c.R > 14 {
			left = x
			break
		}
	}
	if want := int(row.X) + 8; left != want {
		t.Errorf("the skeleton's first cover starts at x=%d; the row's cover is at x=%d", left, want)
	}
}
