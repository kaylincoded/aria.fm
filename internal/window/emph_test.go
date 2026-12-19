package window

import (
	"image"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// The filter's emphasis on a muted line steps up to the THEME's foreground:
// Emph is "font-medium text-foreground" (lib/libraryFilter.tsx:125), and
// text-foreground is whatever theme is on (aria.fm-i24e.19.36).
func TestEmphFollowsTheTheme(t *testing.T) {
	s, tt, _ := newTestShell(t, 1100, 800, false)
	for _, ref := range []string{"builtin:nord", "builtin:gruvbox-dark", "builtin:dracula"} {
		onShell(s, tt, func() { s.applyTheme(ref) })
		settle(tt)
		if s.k.Foreground == theme.AriaTokens.Foreground {
			t.Fatalf("%s has the default theme's foreground: it can't tell the two apart", ref)
		}
		spans := emphSpans("Dayseeker", "day", s.k.MutedForeground, true)
		if len(spans) != 3 {
			t.Fatalf("spans: %d", len(spans))
		}
		if spanInk(spans[1]) != s.k.Foreground {
			t.Errorf("%s: emphasized run drawn in %v, the theme's foreground is %v", ref, spanInk(spans[1]), s.k.Foreground)
		}
		// The run that isn't emphasized keeps the ink it was given.
		if spanInk(spans[2]) != s.k.MutedForeground {
			t.Errorf("%s: the rest of the line drawn in %v, not the ink %v", ref, spanInk(spans[2]), s.k.MutedForeground)
		}
	}
}

// The same on screen: with a theme on, a filtered Library draws the matched
// run of each artist line in that theme's foreground, and nothing in the
// default theme's (aria.fm-i24e.19.36).
func TestEmphOnScreenFollowsTheTheme(t *testing.T) {
	s, tt, _ := newTestShell(t, 1100, 800, false)
	onShell(s, tt, func() { s.applyTheme("builtin:solarized-dark") })
	settle(tt)
	if s.k.Foreground == theme.AriaTokens.Foreground {
		t.Fatal("solarized-dark has the default theme's foreground")
	}
	typeFilter(t, tt, "day")
	shot(t, tt, "emph-solarized-1100")
	// The artist line of the first rows: "Dayseeker", muted, its "Day"
	// emphasized. Count the pixels of each foreground in the list.
	img := tt.Image()
	sc := float32(img.Bounds().Dx()) / 1100
	area := image.Rect(int(300*sc), int(190*sc), int(700*sc), int(700*sc))
	themed, stock := countColor(img, area, s.k.Foreground), countColor(img, area, theme.AriaTokens.Foreground)
	if stock > 0 {
		t.Errorf("%d pixels of the default theme's foreground %v under solarized-dark: the emphasized run ignores the theme", stock, theme.AriaTokens.Foreground)
	}
	if themed == 0 {
		t.Errorf("no pixel of the theme's foreground %v in the filtered list", s.k.Foreground)
	}
}

// A picked theme cross-fades, and the emphasized run fades with the rest of
// the text: it is this frame's foreground, not the theme's final one.
func TestEmphFollowsAThemeFade(t *testing.T) {
	s, tt, _ := newTestShell(t, 1100, 800, false)
	from := s.k.Foreground
	onShell(s, tt, func() { s.fadeTheme("builtin:solarized-dark") })
	tt.Advance(themeFadeDur / 2)
	tt.Frame()
	mid := s.k.Foreground
	if mid == from || s.theme().fade == nil {
		t.Fatalf("not mid-fade: foreground %v, from %v", mid, from)
	}
	if got := spanInk(emphSpans("Dayseeker", "day", s.k.MutedForeground, true)[1]); got != mid {
		t.Errorf("mid-fade the emphasized run is %v, the frame's foreground is %v", got, mid)
	}
}

// spanInk is the text color a span's style sets: what v0.11's Span held
// as its Color field, which mygo 1.0 folds into the span's Style.
func spanInk(sp ui.Span) style.Color { return style.Resolve(sp.Style).TextColor() }

// countColor is how many pixels of area are exactly c.
func countColor(img *image.RGBA, area image.Rectangle, c style.Color) int {
	n := 0
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if px := img.RGBAAt(x, y); px.R == c.R && px.G == c.G && px.B == c.B {
				n++
			}
		}
	}
	return n
}
