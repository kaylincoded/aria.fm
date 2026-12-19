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
	tt := ui.NewTester(func() {
		c := ui.Current()
		// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
		w1, h1 := c.MeasureText(0, span)
		hOne = h1
		avail = w1 * 0.85 // too narrow for one line: it wraps once
		_, hAvail = c.MeasureText(avail, span)
		got = balancedWidth(avail, span)
		_, hGot = c.MeasureText(got, span)
	}, 800, 600)
	tt.Frame()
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
