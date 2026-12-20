package window

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A word space in a small label reads as one: "Play top 24" and "All time"
// read as one word at 13px when the face's quarter-em space was hinted to
// 3px and the body's tracking took from it (aria.fm-5ne8). 13px text takes
// the wider-spaced copy of the face, at every zoom the page has; 12 and
// 14px keep the face's own, which already spaces as the 0.8.x app did, so
// a name that fit its card there still does and a description wraps where
// it did.
func TestSmallTextHasAVisibleWordSpace(t *testing.T) {
	RegisterFonts()
	space := func(font string, px float32) float32 {
		st := style.Of(style.Font(font), style.FontSize(px), style.LetterSpacing(bodyTracking))
		return ui.ShapeText("a a", st, 0).Width - ui.ShapeText("aa", st, 0).Width
	}
	for _, px := range []float32{13, 13.5} {
		for _, zoom := range []float32{1, 1.1, 1.25, 1.5} {
			if w, was := space(fontFor(px), px*zoom), space(fontSans, px*zoom); w < was+1 {
				t.Errorf("%gpx text at zoom %g: a word space is %.2f DIPs, the face's own %.2f: want a pixel more", px, zoom, w, was)
			}
		}
	}
	for px, want := range map[float32]string{11: fontSans, 12: fontSans, 13: fontSansText, 14: fontSans, 16: fontSans, 60: fontSans} {
		if got := fontFor(px); got != want {
			t.Errorf("fontFor(%g) = %q, want %q", px, got, want)
		}
	}
}

// The Stats header's labels, as the listener reads them: each word apart.
func TestStatsHeaderLabelsKeepTheirSpaces(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	onShell(s, tt, func() { s.navigate(route{kind: "stats"}) })
	settle(tt)
	for _, label := range []string{"All time", "This year"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q among %q", label, tt.Texts())
		}
		if r.W <= 0 {
			t.Errorf("%q has no width", label)
		}
	}
	shot(t, tt, "stats-header-spaces")
}
