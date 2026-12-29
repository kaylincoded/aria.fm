package window

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The wordmark is in its own face, in the sidebar and on the sign-in
// stage. A text size sets the body's font, and one put on after the
// wordmark's own took it away (aria.fm-bfit).
func TestTheWordmarkIsInItsOwnFace(t *testing.T) {
	wide := func(font string) float32 {
		return ui.ShapeText("aria", style.Of(style.Font(font), style.FontSize(textXL.px), style.LetterSpacing(-0.5)), 0).Width
	}
	check := func(t *testing.T, tt *ui.Tester) {
		t.Helper()
		own, body := wide(fontWordmark), wide(fontSans)
		if math.Abs(float64(own-body)) < 1 {
			t.Fatalf("the faces measure alike (%v, %v): nothing to tell them apart by", own, body)
		}
		if got := place(t, tt, "aria").W; math.Abs(float64(got-own)) > 0.6 {
			t.Errorf("aria is %v wide, want the wordmark face's %v, not the body's %v", got, own, body)
		}
	}
	t.Run("sidebar", func(t *testing.T) {
		_, tt, _ := newTestShell(t, 1280, 800, false)
		check(t, tt)
		shot(t, tt, "wordmark-sidebar")
	})
	t.Run("sign-in", func(t *testing.T) {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		onShell(s, tt, func() { s.acct.signedIn = false })
		settle(tt)
		check(t, tt)
		shot(t, tt, "wordmark-signin")
	})
}
