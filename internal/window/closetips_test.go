package window

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// An icon-only button says what it does when the pointer rests on it, as
// the bar's and the sidebar's do: the side panels' X among them, which
// were the ones left without.
func TestIconButtonsNameThemselvesOnHover(t *testing.T) {
	count := func(tt *ui.Tester, text string) int {
		n := 0
		for _, x := range tt.Texts() {
			if x == text {
				n++
			}
		}
		return n
	}
	rest := func(t *testing.T, tt *ui.Tester, label string) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q among %q", label, tt.Texts())
		}
		before := count(tt, label)
		tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		settle(tt)
		tt.Advance(3 * time.Second)
		settle(tt)
		if after := count(tt, label); after <= before {
			t.Errorf("resting on %q shows no tip: the text is on screen %d times, %d before", label, after, before)
		}
	}
	for _, p := range []struct{ name, label string }{
		{panelQueue, "Close queue"},
		{panelDevices, "Close devices"},
		{panelNowPlaying, "Close now playing"},
	} {
		t.Run(p.name, func(t *testing.T) {
			s, tt, _ := newTestShell(t, 1280, 800, false)
			arrive(tt)
			edit(s, tt, func() { s.showPanel(p.name) })
			settle(tt)
			rest(t, tt, p.label)
			shot(t, tt, "tip-"+p.name)
		})
	}
	// The play button names what a press does, as Previous and Next beside
	// it do.
	t.Run("play", func(t *testing.T) {
		_, tt, _ := newTestShell(t, 1280, 800, false)
		arrive(tt)
		rest(t, tt, "Pause")
	})
	t.Run("stats step", func(t *testing.T) {
		_, tt := statsShort(t, 1280, 800)
		tap(t, tt, "Recap")
		rest(t, tt, "Earlier")
	})
}
