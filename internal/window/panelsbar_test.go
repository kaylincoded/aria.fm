package window

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// panelBody is the box of the open panel's body, which runs down to the
// panel's bottom: the first scrolling element after the panel's close
// button.
func panelBody(t *testing.T, tt *ui.Tester, closeLabel string) ui.Rect {
	t.Helper()
	in := false
	for _, a := range tt.AccessAll() {
		in = in || a.Name == closeLabel
		if in && (a.Role == ui.RoleScroll || a.Role == ui.RoleList) && a.Bounds.H > 0 {
			return a.Bounds
		}
	}
	t.Fatalf("no body under %q", closeLabel)
	return ui.Rect{}
}

// Every side panel ends at the top of the playback bar, as the sidebar
// does, and leaves the bar whole: none runs under or over it
// (aria.fm-0hrx.25).
func TestSidePanelsStopAtTheBar(t *testing.T) {
	for _, w := range []int{1280, 900, 420} {
		for _, idle := range []bool{false, true} {
			for _, p := range []struct{ name, close string }{
				{panelQueue, "Close queue"},
				{panelDevices, "Close devices"},
				{panelNowPlaying, "Close now playing"},
			} {
				t.Run(fmt.Sprintf("%s-%d-idle=%v", p.name, w, idle), func(t *testing.T) {
					const h = 800
					s, tt, _ := newTestShell(t, w, h, idle)
					edit(s, tt, func() { s.showPanel(p.name) })
					arrive(tt)
					want := float32(barH)
					if idle {
						want = stripH
					}
					if s.barNow != want {
						t.Fatalf("the bar stands %v tall, want %v", s.barNow, want)
					}
					top := h - s.barNow
					body := panelBody(t, tt, p.close)
					if bottom := body.Y + body.H; !near1(bottom, top) {
						t.Errorf("the panel ends at y=%v; the bar's top is at %v", bottom, top)
					}
					if body.X < float32(w)-320 || body.X+body.W > float32(w) {
						t.Errorf("the panel's body is at %+v, outside its 320 at the window's right", body)
					}
				})
			}
		}
	}
}
