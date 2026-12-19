package window

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
)

// aria.fm-i24e.19.41: the content column is the page, and has to stay the
// same element whatever is drawn before it: the sidebar (gone below 520px),
// the back bar as macOS's title strip, the connection banner. Unkeyed, it
// was child 1 of its row above 520 and child 0 below, so MyGo dropped
// everything it kept under it: a page's scroll, the keyboard focus, and the
// old page lingered beside the new one while its exit ran.

// scrolledArtist opens the artist page and scrolls it well down. It returns
// where its header then is.
func scrolledArtist(t *testing.T, s *Shell, tt *ui.Tester) float32 {
	t.Helper()
	onShell(s, tt, func() { s.navigate(route{kind: "artist", id: "ar-dayseeker"}) })
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
	w, h := 1280, 800
	for range 2 {
		tt.Scroll(ui.Point{X: float32(w) * 0.6, Y: float32(h) / 2}, 0, 300)
		settle(tt)
	}
	tt.Advance(time.Second)
	settle(tt)
	if artistOffset(s) == 0 {
		t.Fatal("setup: the artist page didn't scroll")
	}
	return headerY(t, tt)
}

// headerY is where the artist page's "Singles & EPs" heading is, which
// moves with the page's scroll and is in the window once it is scrolled.
// It was the "ARTIST" eyebrow, which the scroll took out of the window: the
// page built it all the same, and Find gave the zero box of a clipped
// element, the same wherever the page was (aria.fm-i24e.32).
func headerY(t *testing.T, tt *ui.Tester) float32 {
	t.Helper()
	r, ok := tt.Find("Singles & EPs")
	if !ok || r.H == 0 {
		t.Fatalf("no Singles & EPs heading in the window: %q", tt.Texts())
	}
	return r.Y
}

// artistOffset is how far the artist page is scrolled.
func artistOffset(s *Shell) float32 {
	return pageState(s, route{kind: "artist", id: "ar-dayseeker"}, func() *artistState { return &artistState{} }).scroll.Y()
}

func resize(tt *ui.Tester, w, h int) {
	tt.Resize(float32(w), float32(h))
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
}

func TestResizeAcrossTheSidebarBreakpointKeepsThePage(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, true)
	y0 := scrolledArtist(t, s, tt)
	// Within the wide layout the scroll holds: the page's offset, as the
	// grids above the heading reflow at another width.
	at := artistOffset(s)
	resize(tt, 1100, 800)
	if y := artistOffset(s); y != at {
		t.Fatalf("setup: a resize to 1100 moved the page's offset %v → %v", at, y)
	}
	// Across 520 and back.
	resize(tt, 500, 800)
	resize(tt, 1280, 800)
	if y := headerY(t, tt); y != y0 {
		t.Errorf("the artist page was scrolled (header at y=%v) and is at y=%v after the window crossed 520px and came back", y0, y)
	}

	// The library filter keeps the keyboard the same way. From 600 wide,
	// not 1280: the Library's own header is laid out differently below
	// 640px, which is another element's identity and not this one's.
	onShell(s, tt, func() { s.nav.reset("library") })
	resize(tt, 600, 800)
	tt.Key(0, ui.KeySlash)
	settle(tt)
	tt.Type("s")
	settle(tt)
	resize(tt, 500, 800)
	tt.Type("l")
	settle(tt)
	resize(tt, 600, 800)
	tt.Type("e")
	settle(tt)
	if s.songs.filter != "sle" {
		t.Errorf("typing into the focused library filter across 520px and back: the box holds %q, not \"sle\" (focus lost)", s.songs.filter)
	}
}

// On the way back up through 520px the sidebar returns to its place at
// once: the narrow page isn't left drawn over it while an exit runs.
func TestResizeAcrossTheSidebarBreakpointLeavesNoGhost(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, true)
	onShell(s, tt, func() { s.navigate(route{kind: "artist", id: "ar-dayseeker"}) })
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
	resize(tt, 500, 800)
	tt.Resize(1280, 800)
	tt.Frame()
	shot(t, tt, "resize-ghost-back-0ms")
	first := tt.Image()
	tt.Advance(2 * time.Second)
	tt.Frame()
	shot(t, tt, "resize-ghost-back-2s")
	rest := tt.Image()
	// The sidebar's column, above the bar.
	differ := 0
	for y := 0; y < 800-barH; y++ {
		for x := 0; x < sidebarW; x++ {
			if first.RGBAAt(x, y) != rest.RGBAAt(x, y) {
				differ++
			}
		}
	}
	if differ != 0 {
		t.Errorf("in the frame after the window widened past 520px, %d pixels of the sidebar's column aren't the sidebar's", differ)
	}
}

// The connection banner comes and goes above the page without the page
// starting over.
func TestConnectionBannerKeepsThePage(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, true)
	y0 := scrolledArtist(t, s, tt)
	onShell(s, tt, func() {
		s.conn.reach = app.ReachStatePayload{State: app.ReachLost, LastOKUnixMs: testNow(tt).UnixMilli() - 12_000}
	})
	settle(tt)
	if !tt.HasText(reachBannerLabel(12_000, true)) {
		t.Fatalf("setup: no banner: %q", tt.Texts())
	}
	withBanner := headerY(t, tt)
	onShell(s, tt, func() {
		s.conn.reach = app.ReachStatePayload{State: app.ReachOK, LastOKUnixMs: testNow(tt).UnixMilli()}
	})
	settle(tt)
	if y := headerY(t, tt); y != y0 {
		t.Errorf("the banner came and went and the page's header moved %v → %v (%v under the banner)", y0, y, withBanner)
	}
	if withBanner < y0 || withBanner > y0+60 {
		t.Errorf("under the banner the header is at y=%v, from %v: the page started over", withBanner, y0)
	}
}

// macOS: collapsing the sidebar to a rail moves the back bar out of the
// content column to run across the window as the title strip, and expanding
// it moves it back. The page under it stays where it was.
func TestDarwinTitleStripKeepsThePage(t *testing.T) {
	was := darwinShell
	t.Cleanup(func() { darwinShell = was })
	darwinShell = true
	s, tt, _ := newTestShell(t, 1280, 800, true)
	tt.SetTitleBar(ui.TitleBar{Height: 66, Left: 88})
	onShell(s, tt, func() { s.sidebarMode = "expanded" })
	settle(tt)
	y0 := scrolledArtist(t, s, tt)
	at := artistOffset(s)
	if s.stripOn {
		t.Fatal("setup: the title strip is on with the sidebar expanded")
	}
	onShell(s, tt, func() { s.sidebarMode = "rail" })
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
	if !s.stripOn {
		t.Fatal("setup: no title strip with the rail")
	}
	// The rail widens the page, which reflows its grids: its offset holds.
	rail := artistOffset(s)
	onShell(s, tt, func() { s.sidebarMode = "expanded" })
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
	if y := headerY(t, tt); y != y0 || rail != at {
		t.Errorf("the page's heading was at y=%v and is at %v after the title strip came and went, its offset %v and %v with the strip on: the page started over", y0, y, at, rail)
	}
}

// The Library's tabs and filter are a row from 640px and a column below it.
// The web restacks the same elements, so a filter being typed into keeps
// the keyboard when the window crosses 640px (and 520px with it) and comes
// back. QA's repro crossed both from 1280 wide; the test above starts at
// 600 and covers 520px alone (aria.fm-i24e.19.41).
func TestLibraryFilterKeepsTheKeyboardAcross640(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	settle(tt)
	tt.Key(0, ui.KeySlash)
	settle(tt)
	tt.Type("s")
	settle(tt)
	resize(tt, 500, 800)
	tt.Type("l")
	settle(tt)
	resize(tt, 1280, 800)
	tt.Type("e")
	settle(tt)
	if s.songs.filter != "sle" {
		t.Errorf("typing into the focused library filter from 1280 wide through 640px and 520px and back: the box holds %q, not \"sle\" (focus lost)", s.songs.filter)
	}
	resize(tt, 700, 800)
	tt.Type("e")
	settle(tt)
	resize(tt, 600, 800)
	tt.Type("p")
	settle(tt)
	if s.songs.filter != "sleep" {
		t.Errorf("typing across 640px alone (700 to 600 wide): the box holds %q, not \"sleep\"", s.songs.filter)
	}
}
