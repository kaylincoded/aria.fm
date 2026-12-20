package window

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A toast can be read and reached before it goes (aria.fm-lyq1): a sticky
// one stays until dismissed, a timed one stops counting while the pointer
// or the focus is on it, and an error's words read as the rest do.

func toastUp(t *testing.T, tt *ui.Tester, msg string) bool {
	t.Helper()
	return len(toastTexts(tt, msg)) == 1
}

func TestAStickyToastStaysUntilDismissed(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	arrive(tt)
	const msg = "A notice that has to be read"
	edit(s, tt, func() { s.toastSticky(msg, toastWarn, "") })
	// What armed its countdown before: a key with a modifier, the pointer.
	tt.Key(ui.Ctrl, ui.KeyA)
	r := place(t, tt, msg)
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.MoveTo(ui.Point{X: 600, Y: 400})
	tt.Advance(time.Minute)
	settle(tt)
	if !toastUp(t, tt, msg) {
		t.Fatalf("the sticky toast left by itself: %q", tt.Texts())
	}
	tap(t, tt, "Dismiss")
	if toastUp(t, tt, msg) {
		t.Error("Dismiss left the sticky toast up")
	}
}

func TestThePointerOnAToastHoldsIt(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	arrive(tt)
	const msg = "Added to the queue"
	edit(s, tt, func() { s.toast(msg, toastInfo, "queue") })
	tt.Advance(toastTTL - time.Second)
	settle(tt)
	r := place(t, tt, msg)
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(30 * time.Second)
	settle(tt)
	if !toastUp(t, tt, msg) {
		t.Fatal("the toast left with the pointer on it")
	}
	// Let go with a second of its time left: it has toastResumeMin.
	tt.MoveTo(ui.Point{X: 600, Y: 400})
	tt.Advance(toastResumeMin - 100*time.Millisecond)
	settle(tt)
	if !toastUp(t, tt, msg) {
		t.Fatal("the toast left at once when the pointer did")
	}
	tt.Advance(200 * time.Millisecond)
	settle(tt)
	if toastUp(t, tt, msg) {
		t.Error("the toast stayed after its time, let go")
	}
}

// A keyboard user reaches a toast's action with F6, as Tab does not go
// into the stack's layer, and while the focus is in the toast it waits.
func TestTheFocusInAToastHoldsIt(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	arrive(tt)
	const msg = "Removed from your library"
	undone := false
	edit(s, tt, func() { s.toastAction(msg, toastInfo, "", "Undo", func() { undone = true }) })
	tt.Key(0, ui.KeyF6)
	settle(tt)
	if !tt.Focused("Undo") {
		t.Fatal("F6 does not take the focus to the toast's Undo")
	}
	tt.Advance(time.Minute)
	settle(tt)
	if !toastUp(t, tt, msg) {
		t.Fatal("the toast left with the focus on its Undo")
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if !undone || toastUp(t, tt, msg) {
		t.Errorf("Enter on Undo: undone=%v, toast up=%v", undone, toastUp(t, tt, msg))
	}
}

// relLum is WCAG's relative luminance.
func relLum(r, g, b uint8) float64 {
	ch := func(v uint8) float64 {
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(r) + 0.7152*ch(g) + 0.0722*ch(b)
}

func contrastOf(a, b color.RGBA) float64 {
	la, lb := relLum(a.R, a.G, a.B), relLum(b.R, b.G, b.B)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

// An error toast's words are at least 4.5:1 on its card, measured on the
// pixels drawn: the most contrasting pixel of the message against the card.
func TestAnErrorToastsWordsAreReadable(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	arrive(tt)
	const msg = "Couldn't load this playlist"
	edit(s, tt, func() { s.toast(msg, toastError, "") })
	r := place(t, tt, msg)
	shot(t, tt, "toast-error")
	img := tt.Image()
	card := toRGBA(s.k.Card)
	best := 1.0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			best = max(best, contrastOf(img.RGBAAt(x, y), card))
		}
	}
	if best < 4.5 {
		t.Errorf("an error toast's words are %.2f:1 on its card at best, want 4.5:1", best)
	}
}
