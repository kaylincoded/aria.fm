package window

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// aria.fm-i24e.19.7: the app is dark-only (globals.css pins `color-scheme:
// dark`) and draws from its own tokens, so nothing may change with the
// desktop's appearance: not its light or dark setting, its accent color or
// its contrast setting. MyGo's default theme follows all three, and
// everything MyGo draws itself reads that theme: tooltips, scroll bar
// thumbs, an input's placeholder, caret, selection and border.

// desktop is one desktop appearance a window can open on.
type desktop struct {
	name  string
	dark  bool
	prefs ui.Preferences
}

// desktops are the appearances every scene is drawn on; the first is the
// reference the others must match pixel for pixel. The headless tester's
// own default is the light one.
var desktops = []desktop{
	{name: "dark", dark: true, prefs: ui.Preferences{TextScale: 1}},
	{name: "light", dark: false, prefs: ui.Preferences{TextScale: 1}},
	{name: "dark-accent-contrast", dark: true, prefs: ui.Preferences{TextScale: 1, HighContrast: true, Accent: style.RGB(230, 120, 0)}},
	{name: "light-accent-contrast", dark: false, prefs: ui.Preferences{TextScale: 1, HighContrast: true, Accent: style.RGB(0, 160, 60)}},
}

// onDesktop opens the fixture shell on d.
func onDesktop(t *testing.T, d desktop, w, h int) (*Shell, *ui.Tester) {
	t.Helper()
	s, tt, _ := newTestShell(t, w, h, false)
	tt.SetDark(d.dark)
	tt.SetPreferences(d.prefs)
	// Paused, so that nothing in the frame rides the wall clock the tester
	// started at (the playing row's bars, the seek line): two windows then
	// differ only in what their desktops made them draw.
	s.update(func() { s.st.playerEvent(false, ui.Current().Now()) })
	settleMotion(tt)
	return s, tt
}

// hoverTip rests the pointer on label until its tooltip shows.
func hoverTip(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no %q", label)
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	settle(tt)
	tt.Advance(1200 * time.Millisecond)
	settle(tt)
	return r
}

// appearanceScenes are frames holding something MyGo draws from its theme.
var appearanceScenes = []struct {
	name string
	draw func(t *testing.T, d desktop) *image.RGBA
}{
	// The bar's Queue tooltip: Element.Tooltip, the theme's inverse pair.
	{"tooltip", func(t *testing.T, d desktop) *image.RGBA {
		_, tt := onDesktop(t, d, 1280, 800)
		hoverTip(t, tt, "Toggle queue")
		return tt.Image()
	}},
	// The Library with the pointer over the list: its scroll bar thumb, and
	// the filter's placeholder.
	{"library-scrollbar", func(t *testing.T, d desktop) *image.RGBA {
		_, tt := onDesktop(t, d, 1100, 500)
		tt.MoveTo(ui.Point{X: 700, Y: 300})
		settle(tt)
		return tt.Image()
	}},
	// The filter focused and typed into, all of it selected: the caret's
	// color and the selection's.
	{"filter-selected", func(t *testing.T, d desktop) *image.RGBA {
		_, tt := onDesktop(t, d, 1100, 800)
		if err := tt.Click("Filter library"); err != nil {
			t.Fatal(err)
		}
		tt.Type("day")
		settle(tt)
		tt.Advance(400 * time.Millisecond)
		settle(tt)
		tt.Key(ui.Cmd, ui.KeyA)
		settle(tt)
		return tt.Image()
	}},
	// The filter focused and empty: the caret beside the placeholder.
	{"filter-caret", func(t *testing.T, d desktop) *image.RGBA {
		_, tt := onDesktop(t, d, 1100, 800)
		if err := tt.Click("Filter library"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		return tt.Image()
	}},
	// The palette: its input's placeholder, in the overlay layer.
	{"palette", func(t *testing.T, d desktop) *image.RGBA {
		s, tt := onDesktop(t, d, 1280, 800)
		s.update(func() { s.openPalette() })
		settle(tt)
		return tt.Image()
	}},
	// Preferences ▸ Playback with the pointer over the pane, which
	// overflows: a scroll bar in the overlay layer.
	{"preferences-scrollbar", func(t *testing.T, d desktop) *image.RGBA {
		s, tt := onDesktop(t, d, 1280, 560)
		s.update(func() { s.preferencesOpen = true })
		settle(tt)
		s.update(func() {
			s.prefs().tab = "playback"
			s.prefs().settings.Audio.EQ.Enabled = true
		})
		settle(tt)
		tt.MoveTo(ui.Point{X: 760, Y: 300})
		settle(tt)
		return tt.Image()
	}},
	// The new-playlist prompt: a bordered input with the focus, the one
	// place the theme's input border shows.
	{"new-playlist", func(t *testing.T, d desktop) *image.RGBA {
		s, tt := onDesktop(t, d, 1280, 800)
		s.update(func() { s.newPlaylistOpen = true })
		settle(tt)
		return tt.Image()
	}},
}

// diffPixels counts the pixels two frames differ in, and bounds them.
func diffPixels(a, b *image.RGBA) (n int, box image.Rectangle) {
	if a.Bounds() != b.Bounds() {
		return -1, image.Rectangle{}
	}
	r := a.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				n++
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return n, box
}

func TestDesktopAppearanceDoesNotReachTheApp(t *testing.T) {
	for _, sc := range appearanceScenes {
		var ref *image.RGBA
		for i, d := range desktops {
			img := sc.draw(t, d)
			shotImage(t, img, fmt.Sprintf("os-%s-%s", sc.name, d.name))
			if i == 0 {
				ref = img
				continue
			}
			if n, box := diffPixels(ref, img); n != 0 {
				t.Errorf("%s: on the %s desktop %d pixels differ from the %s one, within %v",
					sc.name, d.name, n, desktops[0].name, box)
			}
		}
	}
}

// shotImage is shot for a frame already taken.
func shotImage(t *testing.T, img *image.RGBA, name string) {
	t.Helper()
	dir := os.Getenv("ARIA_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// luma is a pixel's brightness, 0 to 255.
func luma(p color.RGBA) int { return (299*int(p.R) + 587*int(p.G) + 114*int(p.B)) / 1000 }

// A tooltip wears the app's inverse pair, as the rail's own tip does: the
// foreground as its fill and the background as its ink. On a light desktop
// it was the app's near-white text on MyGo's white.
func TestTooltipWearsTheAppsInverse(t *testing.T) {
	for _, d := range desktops[:2] {
		s, tt := onDesktop(t, d, 1280, 800)
		r := hoverTip(t, tt, "Toggle queue")
		if !tt.HasText("Queue") {
			t.Fatalf("%s: no tooltip: %q", d.name, tt.Texts())
		}
		img := tt.Image()
		// The tip sits above the button: its fill is the foreground token,
		// and the text inside it the background token.
		fill, ink := toRGBA(s.k.Foreground), toRGBA(s.k.Background)
		box := image.Rectangle{}
		for y := int(r.Y) - 48; y < int(r.Y); y++ {
			for x := int(r.X) - 100; x < int(r.X+r.W)+100; x++ {
				if img.RGBAAt(x, y) == fill {
					box = box.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		if box.Empty() {
			t.Errorf("%s: no tooltip filled with the foreground token above the queue button", d.name)
			continue
		}
		// Inside its rounded corners, where only the fill and the text are.
		box = box.Inset(4)
		darkest := 255
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				darkest = min(darkest, luma(img.RGBAAt(x, y)))
			}
		}
		if darkest > luma(ink)+40 {
			t.Errorf("%s: the tooltip's text is unreadable: the darkest pixel inside its %dx%d fill is %d, the ink token %d",
				d.name, box.Dx(), box.Dy(), darkest, luma(ink))
		}
	}
}

// globals.css's scroll bar thumb is --color-border, 6px of it; the light
// theme's is black at 32%, which is nothing at all on the app's ground.
func TestScrollbarThumbIsTheBorderToken(t *testing.T) {
	for _, d := range desktops[:2] {
		s, tt := onDesktop(t, d, 1100, 500)
		tt.MoveTo(ui.Point{X: 700, Y: 300})
		settle(tt)
		img := tt.Image()
		want := toRGBA(s.k.Border)
		// The Library's list runs to the window's right edge: the thumb is
		// in its last few columns.
		n := 0
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y-barH; y++ {
			for x := b.Max.X - 12; x < b.Max.X; x++ {
				if img.RGBAAt(x, y) == want {
					n++
				}
			}
		}
		if n < 6*20 {
			t.Errorf("%s: %d pixels of the border token at the list's right edge: no scroll bar thumb to see", d.name, n)
		}
	}
}

// LibraryPage's `placeholder:text-muted-foreground/60`, the same in Search
// and the palette: the placeholder's ink is the app's, not the desktop's
// secondary text.
func TestPlaceholderInkIsTheAppsMuted(t *testing.T) {
	for _, d := range desktops[:2] {
		s, tt := onDesktop(t, d, 1100, 800)
		r, ok := tt.Find("Filter library")
		if !ok {
			t.Fatal("no filter")
		}
		img := tt.Image()
		// Muted at 60% over the field's card.
		want := luma(toRGBA(over(theme.WithAlpha(s.k.MutedForeground, 0.6), s.k.Card)))
		peak := 0
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				peak = max(peak, luma(img.RGBAAt(x, y)))
			}
		}
		if d := peak - want; d < -6 || d > 6 {
			t.Errorf("the placeholder's brightest pixel is %d, want muted-foreground at 60%% over the card, %d", peak, want)
		}
	}
}

// toRGBA is a token as the frame holds it.
func toRGBA(c style.Color) color.RGBA { return color.RGBA{c.R, c.G, c.B, c.A} }

// over is top painted over an opaque ground.
func over(top, ground style.Color) style.Color {
	a := float64(top.A) / 255
	mix := func(t, g uint8) uint8 { return uint8(float64(t)*a + float64(g)*(1-a) + 0.5) }
	// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
	return style.Color{R: mix(top.R, ground.R), G: mix(top.G, ground.G), B: mix(top.B, ground.B), A: 255}
}
