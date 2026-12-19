package window

import (
	"github.com/egoist/mygo/ui"

	"testing"
)

// App.tsx: the off-canvas nav is `absolute inset-0 z-50` in the content
// row, the queue panel `fixed … z-20`: where they overlap the drawer and
// its scrim are on top, and a click there closes the drawer. The port drew
// the queue after the row, over the scrim (aria.fm-i24e.19.47).
func TestNavDrawerCoversTheQueue(t *testing.T) {
	s, tt, calls := newTestShell(t, 500, 800, false)
	edit(s, tt, func() { s.queueOpen = true })
	settle(tt)
	closeQueue, ok := tt.Find("Close queue")
	if !ok {
		t.Fatal("setup: no queue panel")
	}
	edit(s, tt, func() { s.navOpen = true })
	settle(tt)
	shot(t, tt, "drawer-over-queue")
	drain(calls)
	// Where the queue's close button is, the scrim is now.
	tt.ClickAt(ui.Point{X: closeQueue.X + closeQueue.W/2, Y: closeQueue.Y + closeQueue.H/2})
	settle(tt)
	if !s.queueOpen {
		t.Errorf("a click through the drawer's scrim closed the queue under it")
	}
	if s.navOpen {
		t.Errorf("a click on the scrim, over the queue, left the drawer open")
	}
}

// The drawer covers the content row and stops at the bar, which stays live
// under it; over the bar the queue panel is still the one on top.
func TestNavDrawerStopsAtTheBar(t *testing.T) {
	s, tt, calls := newTestShell(t, 500, 800, false)
	edit(s, tt, func() { s.navOpen = true })
	settle(tt)
	drain(calls)
	if err := tt.Click("Pause"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := pbQuiet(calls); !hasCall(got, "pause") {
		t.Errorf("with the drawer open, the bar's Pause called %q", got)
	}
	if !s.navOpen {
		t.Errorf("a click on the bar closed the drawer")
	}
	scrim, ok := tt.Find("Close navigation")
	if !ok {
		t.Fatal("no scrim")
	}
	if bottom := scrim.Y + scrim.H; bottom > 800-barH+1 {
		t.Errorf("the drawer's scrim runs to y=%v, over the bar (which starts at %v)", bottom, 800-barH)
	}
	if !tt.HasText("sign out") {
		t.Errorf("the drawer's sidebar has no footer: %q", tt.Texts())
	}
}
