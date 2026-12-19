package window

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// text-wrap: balance: the narrowest width that keeps the line count, so a
// wrapped headline breaks into lines of near-equal length, not a full line
// and an orphan.
func TestBalancedWidth(t *testing.T) {
	RegisterFonts()
	const size = 50
	span := ui.Span{Text: signInHeadline, Style: s.Of(s.Font(fontSans), s.FontSize(size), s.FontWeight(300), s.LetterSpacing(-0.028*size))}
	var avail, got, hAvail, hGot, hOne float32
	// ui.ShapeRichText lays the text out as v0.11's c.MeasureText did, with
	// no window needed.
	measure := func(width float32) (w, h float32) {
		l := ui.ShapeRichText([]ui.Span{span}, s.Of(), width)
		return l.Width, l.Height
	}
	w1, h1 := measure(0)
	hOne = h1
	avail = w1 * 0.85 // too narrow for one line: it wraps once
	_, hAvail = measure(avail)
	got = balancedWidth(avail, span)
	_, hGot = measure(got)
	if hAvail <= hOne {
		t.Fatalf("the headline doesn't wrap at %v", avail)
	}
	if hGot != hAvail {
		t.Errorf("balanced at %v the headline is %v tall, %v unbalanced: lines changed", got, hGot, hAvail)
	}
	if got > avail*0.75 {
		t.Errorf("balanced width %v of %v: not balanced", got, avail)
	}
	t.Logf("avail %.0f → balanced %.0f", avail, got)
}
