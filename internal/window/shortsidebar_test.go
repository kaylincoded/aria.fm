package window

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// In a short window the footer's readouts were drawn over the Stats row
// (aria.fm-305e): they give way to the rows, and then the rows scroll.
func TestAShortSidebarOverlapsNothing(t *testing.T) {
	for _, rail := range []bool{false, true} {
		s, tt, _ := newTestShell(t, 980, 800, false)
		if rail {
			edit(s, tt, func() { s.sidebarMode = "rail" })
		}
		find := func(label string) ui.Rect {
			t.Helper()
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("rail %v: no %q", rail, label)
			}
			return r
		}
		for h := float32(800); h >= 200; h -= 4 {
			tt.Resize(980, h)
			settle(tt)
			if h == 800 || h == 328 || h == 200 {
				shot(t, tt, fmt.Sprintf("short-sidebar-%v-%v", rail, h))
			}
			stats, out := find("Stats"), find("Sign out")
			top := out.Y
			shown := tt.HasText("AUTH:OK · READY")
			if shown {
				top = find("AUTH:OK · READY").Y
			}
			if (shown || h >= 328) && stats.Y+stats.H > top {
				t.Fatalf("rail %v, %v tall: Stats ends at %v, over the footer at %v", rail, h, stats.Y+stats.H, top)
			}
			if h == 800 && shown == rail {
				t.Errorf("rail %v: the readouts shown is %v in a tall window", rail, shown)
			}
			if h == 200 && shown {
				t.Errorf("the readouts are still there at 200 tall")
			}
			if bar := find("Next"); out.Y+out.H > bar.Y {
				t.Fatalf("rail %v, %v tall: Sign out ends at %v, under the bar", rail, h, out.Y+out.H)
			}
			lib := find("Library")
			if lib.Y < 0 || lib.Y+lib.H/2 > out.Y {
				t.Fatalf("rail %v, %v tall: Library is at %+v, Sign out at %+v", rail, h, lib, out)
			}
		}
	}
}
