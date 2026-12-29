package window

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The seek handle stands 4px above the bar's top edge, where a side panel
// ends: the panel is under it (aria.fm-hnz1).
func TestTheSeekHandleIsWholeOverASidePanel(t *testing.T) {
	for _, w := range []int{1280, 560} {
		s, tt, _ := newTestShell(t, w, 800, false)
		dot := func(panel string) int {
			poke(s, func() {
				s.showPanel(panel)
				s.st.playing = false
				s.st.clk = startClock(float64(s.st.track.DurationMs)*0.9, s.now, false)
			})
			settle(tt)
			line := place(t, tt, "Seek")
			at := line.X + line.W*0.9
			tt.MoveTo(ui.Point{X: at, Y: line.Y + 8})
			settle(tt)
			shot(t, tt, "seek-handle-"+itoa(w)+"-"+panel)
			return countColor(tt.Image(), image.Rect(int(at)-6, int(line.Y)-5, int(at)+6, int(line.Y)), s.k.Foreground)
		}
		alone := dot("")
		if alone < 10 {
			t.Fatalf("setup: %d pixels of the handle above the bar at %d wide with no panel", alone, w)
		}
		for _, p := range panelOrder {
			if n := dot(p); n != alone {
				t.Errorf("%s at %d wide: %d pixels of the handle above the bar, %d without it", p, w, n, alone)
			}
		}
	}
}

// The sheet over the bar still takes a press on the bar, which closes it.
func TestAPressOnTheBarClosesTheMoreSheet(t *testing.T) {
	s, tt, _ := newTestShell(t, 560, 800, false)
	poke(s, func() { s.moreOpen = true })
	settle(tt)
	was := s.st.playing
	tt.ClickAt(ui.Point{X: 560 / 2, Y: 800 - barH/2})
	settle(tt)
	if s.moreOpen || s.st.playing != was {
		t.Errorf("sheet open %v, playing %v (was %v): want it closed and nothing else pressed", s.moreOpen, s.st.playing, was)
	}
}
