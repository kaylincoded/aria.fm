package window

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// sidebarShell is a signed-in window whose UI preferences are kept in a
// file of the test's.
func sidebarShell(t *testing.T, w int, path string) (*Shell, *ui.Tester) {
	t.Helper()
	s, tt, _ := newTestShell(t, w, 800, false)
	s.update(func() {
		s.uiPrefs = loadUIPrefs(path)
		s.applyUIPrefs()
	})
	settle(tt)
	return s, tt
}

// The labeled sidebar's width within its limits, and what a pull of its
// edge asks for.
func TestTheSidebarsWidthAndItsLimits(t *testing.T) {
	s, _, _ := newTestShell(t, 1280, 800, false)
	for _, c := range []struct{ wide, window, want float32 }{
		{0, 1280, sidebarW},     // as it came
		{300, 1280, 300},        // the listener's
		{100, 1280, sidebarMin}, // a width from under the limits
		{900, 1280, sidebarMax}, // and from over them
		{360, 800, 320},         // what was added gives way to the page
		{360, 600, sidebarW},    // down to the width it came with
	} {
		s.sidebarWide = c.wide
		if got := sidebarWidthAt(s, c.window); got != c.want {
			t.Errorf("a sidebar left %v wide in a window of %v stands %v wide, want %v", c.wide, c.window, got, c.want)
		}
	}
	for _, c := range []struct {
		x    float32
		rail bool
		wide float32
	}{
		{0, true, 0}, {139, true, 0}, {140, false, sidebarMin}, {223, false, sidebarMin},
		{250, false, 250}, {360, false, 360}, {2000, false, sidebarMax},
	} {
		if rail, wide := sidebarPulled(c.x); rail != c.rail || wide != c.wide {
			t.Errorf("pulled to %v: rail=%v, %v wide; want rail=%v, %v wide", c.x, rail, wide, c.rail, c.wide)
		}
	}
}

// The sidebar's edge drags: the sidebar and the page beside it follow the
// pointer between the limits, a pull far enough in leaves the rail, and
// the width is kept when the pointer lets go, not before.
func TestTheSidebarsEdgeDrags(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui.json")
	s, tt := sidebarShell(t, 1280, path)
	edge := found(t, tt, "Resize sidebar")
	if !near1(edge.X+4, sidebarW) || edge.W != 7 || edge.H < 600 {
		t.Fatalf("the edge is at %+v; the sidebar ends at %d", edge, sidebarW)
	}
	x, y := edge.X+edge.W/2, float32(400)
	pull := func(to float32) {
		t.Helper()
		tt.MoveTo(ui.Point{X: to, Y: y})
		settle(tt)
	}
	stands := func(what string, wide float32) {
		t.Helper()
		back, edge := found(t, tt, "Back"), found(t, tt, "Resize sidebar")
		if got := sidebarWidthAt(s, 1280); got != wide || collapsedAt(s, 1280) || !near1(back.X, wide+8) || !near1(edge.X+4, wide) {
			t.Errorf("%s: the sidebar is %v wide (rail=%v), Back at %v and the edge at %v; want %v wide", what, got, collapsedAt(s, 1280), back.X, edge.X, wide)
		}
		if got := pageWidthAt(s, 1280); got != 1280-wide {
			t.Errorf("%s: the page is drawn for %v, want %v", what, got, 1280-wide)
		}
	}

	// A press that barely moves is a click, and changes nothing.
	tt.Press(ui.Point{X: x, Y: y}, 0)
	pull(x + 2)
	tt.Release(ui.Point{X: x + 2, Y: y})
	settle(tt)
	if s.sidebarWide != 0 || s.sidebarMode != "auto" {
		t.Fatalf("a click on the edge left the sidebar %v wide, %q", s.sidebarWide, s.sidebarMode)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("a click on the edge wrote the preferences")
	}

	// Later, so that the press is not the second of a double click.
	tt.Advance(2 * time.Second)
	tt.Press(ui.Point{X: x, Y: y}, 0)
	pull(x + 60)
	stands("pulled out by 60", sidebarW+60)
	pull(x + 900)
	stands("pulled past the widest", sidebarMax)
	pull(x - 60)
	stands("pulled in under the narrowest", sidebarMin)
	pull(100)
	if !collapsedAt(s, 1280) || s.sidebarMode != "rail" {
		t.Errorf("pulled in to 100 the sidebar is %q, want the rail", s.sidebarMode)
	}
	if edge := found(t, tt, "Resize sidebar"); !near1(edge.X+4, railW) {
		t.Errorf("beside the rail the edge is at %v, want %d", edge.X+4, railW)
	}
	pull(x + 76)
	stands("pulled back out", sidebarW+76)
	if _, err := os.Stat(path); err == nil {
		t.Error("the width was written while the pointer still held the edge")
	}
	tt.Release(ui.Point{X: x + 76, Y: y})
	settle(tt)
	stands("let go", sidebarW+76)

	again, tt2 := sidebarShell(t, 1280, path)
	if again.sidebarWide != sidebarW+76 || again.sidebarMode != "expanded" {
		t.Errorf("after a restart the sidebar is %v wide, %q; want %d, expanded", again.sidebarWide, again.sidebarMode, sidebarW+76)
	}
	if edge := found(t, tt2, "Resize sidebar"); !near1(edge.X+4, sidebarW+76) {
		t.Errorf("after a restart the edge is at %v", edge.X+4)
	}
}

// A double click on the edge folds the labels into the rail. The rail has
// no edge to drag or double click (aria.fm-0hrx.26): nothing there shows
// the resize cursor or the edge's line, and its Expand button brings the
// labels back as wide as they were.
func TestADoubleClickOnTheSidebarsEdge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui.json")
	s, tt := sidebarShell(t, 1280, path)
	s.update(func() { s.sidebarWide = 300 })
	settle(tt)
	edge := found(t, tt, "Resize sidebar")
	x, y := edge.X+edge.W/2, float32(400)
	// The second press of the pair, as the platform counts it: 1.0's
	// tester counts no clicks of its own (aria.fm-gt8g).
	tt.ClickAt(ui.Point{X: x, Y: y})
	tt.ClickCount(ui.Point{X: x, Y: y}, 2)
	settle(tt)
	if s.sidebarMode != "rail" || s.sidebarWide != 300 {
		t.Fatalf("a double click on the edge of the labels: %q, %v wide", s.sidebarMode, s.sidebarWide)
	}
	if p := loadUIPrefs(path); p.sidebarMode() != "rail" || p.file.SidebarWidth != 300 {
		t.Errorf("stored %+v, want the rail and 300", p.file)
	}
	if r, ok := tt.Find("Resize sidebar"); ok {
		t.Errorf("the rail has an edge to resize it at %+v", r)
	}
	for _, x := range []float32{railW - 4, railW - 1, railW, railW + 2} {
		tt.MoveTo(ui.Point{X: x, Y: y})
		settle(tt)
		if got := tt.Cursor(); got == style.CursorResizeColumn {
			t.Errorf("at x=%v beside the rail the pointer is the resize cursor", x)
		}
	}
	// The rail's edge pressed and pulled moves nothing.
	tt.Advance(2 * time.Second)
	tt.Press(ui.Point{X: railW - 1, Y: y}, 0)
	tt.MoveTo(ui.Point{X: railW + 120, Y: y})
	settle(tt)
	tt.Release(ui.Point{X: railW + 120, Y: y})
	settle(tt)
	if s.sidebarMode != "rail" {
		t.Errorf("a pull at the rail's edge left the sidebar %q", s.sidebarMode)
	}
	tap(t, tt, "Expand sidebar")
	if s.sidebarMode != "expanded" || sidebarWidthAt(s, 1280) != 300 {
		t.Errorf("expanded from the rail: %q, %v wide; want the labels at 300", s.sidebarMode, sidebarWidthAt(s, 1280))
	}
}

// The edge's line is the sidebar's own 1px border drawn in the quiet ink
// of a hovered border, not the foreground's white, and only while the
// pointer is on the edge, with the column-resize cursor (aria.fm-0hrx.26).
func TestTheSidebarsEdgeIsQuiet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui.json")
	s, tt := sidebarShell(t, 1280, path)
	k := &s.k
	edge := found(t, tt, "Resize sidebar")
	px := func(x int) color.RGBA { return tt.Image().RGBAAt(x, 400) }
	line, beside := int(sidebarW)-1, int(sidebarW)
	restLine, restBeside := px(line), px(beside)
	tt.MoveTo(ui.Point{X: edge.X + edge.W/2, Y: 400})
	settle(tt)
	if got := tt.Cursor(); got != style.CursorResizeColumn {
		t.Errorf("on the edge the cursor is %v, want the column-resize cursor", got)
	}
	// Over the border it stands on.
	ink := toRGBA(over(theme.WithAlpha(k.MutedForeground, 0.4), style.Color{R: restLine.R, G: restLine.G, B: restLine.B, A: 255}))
	if got := px(line); got == restLine || !nearRGBA(got, ink) {
		t.Errorf("hovered, the edge's line is %v (%v at rest), want %v", got, restLine, ink)
	}
	if got := px(beside); got != restBeside {
		t.Errorf("hovered, the pixel right of the line went from %v to %v: the line is wider than 1px", restBeside, got)
	}
	if inkIn(tt, edge, k.Foreground) {
		t.Error("the hovered edge is drawn in the foreground's white")
	}
	tt.MoveTo(ui.Point{X: 600, Y: 400})
	settle(tt)
	if got := px(line); got != restLine {
		t.Errorf("with the pointer gone the line is %v, want %v as at rest", got, restLine)
	}
}

// nearRGBA is whether two colors are within a step of rounding of each other.
func nearRGBA(a, b color.RGBA) bool {
	d := func(x, y uint8) bool { return x-y <= 2 || y-x <= 2 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B)
}

// The sidebar's edge goes where the pointer goes, as a real pointer moves
// it: hovered first, pressed right of the border over the page beside it,
// moved a few DIPs a frame and many moves to a frame, and outrun by the
// pointer, it ends under the pointer where it was grabbed.
func TestTheSidebarsEdgeFollowsThePointer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui.json")
	s, tt := sidebarShell(t, 1280, path)
	y := float32(500)
	grab := float32(sidebarW + 2) // over the page, right of the border
	tt.MoveTo(ui.Point{X: grab - 30, Y: y})
	settle(tt)
	tt.MoveTo(ui.Point{X: grab, Y: y})
	settle(tt)
	tt.Press(ui.Point{X: grab, Y: y}, 0)
	tt.Advance(16 * time.Millisecond)
	x := grab
	for range 20 {
		x++
		tt.MoveTo(ui.Point{X: x, Y: y})
		tt.Advance(16 * time.Millisecond)
	}
	for range 10 {
		for range 4 {
			x += 1.5
			tt.MoveTo(ui.Point{X: x, Y: y})
		}
		tt.Advance(16 * time.Millisecond)
	}
	x += 40 // further than the edge, in one move
	tt.MoveTo(ui.Point{X: x, Y: y})
	settle(tt)
	if want := x - 2; sidebarWidthAt(s, 1280) != want {
		t.Errorf("pulled to x=%v from 2 right of the border, the sidebar is %v wide, want %v", x, sidebarWidthAt(s, 1280), want)
	}
	tt.Release(ui.Point{X: x, Y: y})
	settle(tt)
	if p := loadUIPrefs(path); p.file.SidebarWidth != x-2 {
		t.Errorf("let go at %v, stored %+v", x, p.file)
	}
}

// With the keyboard's focus on the edge the arrows move it a step, down
// to the narrowest labels.
func TestTheArrowsMoveTheSidebarsEdge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui.json")
	s, tt := sidebarShell(t, 1280, path)
	// A press on the edge is no move of the keyboard: the arrows go on
	// seeking after a drag.
	edge := found(t, tt, "Resize sidebar")
	tt.ClickAt(ui.Point{X: edge.X + edge.W/2, Y: 400})
	settle(tt)
	if tt.Focused("Resize sidebar") {
		t.Fatal("a click on the edge took the keyboard's focus")
	}
	// Tab comes to it between the page and the bar, so backward from the
	// window's first stop it is a few stops in.
	for range 40 {
		if tt.Focused("Resize sidebar") {
			break
		}
		tt.Key(ui.Shift, ui.KeyTab)
		settle(tt)
	}
	if !tt.Focused("Resize sidebar") {
		t.Fatal("Shift+Tab never reaches the sidebar's edge")
	}
	key := func(k ui.Key) {
		tt.Key(0, k)
		settle(tt)
	}
	key(ui.KeyRight)
	if s.sidebarWide != sidebarW+sidebarStep || s.sidebarMode != "expanded" {
		t.Fatalf("→ on the edge: %v wide, %q", s.sidebarWide, s.sidebarMode)
	}
	if p := loadUIPrefs(path); p.file.SidebarWidth != sidebarW+sidebarStep {
		t.Errorf("stored %+v after →", p.file)
	}
	for range 20 {
		key(ui.KeyRight)
	}
	if s.sidebarWide != sidebarMax {
		t.Errorf("→ past the widest: %v", s.sidebarWide)
	}
	for s.sidebarWide > sidebarMin {
		was := s.sidebarWide
		key(ui.KeyLeft)
		if s.sidebarWide >= was {
			t.Fatalf("← left the sidebar %v wide from %v", s.sidebarWide, was)
		}
	}
	if s.sidebarMode != "expanded" {
		t.Fatalf("at the narrowest the sidebar is %q", s.sidebarMode)
	}
	// The rail has no edge, so the arrows stop at the narrowest labels,
	// where the edge keeps the keyboard's focus (aria.fm-0hrx.26).
	key(ui.KeyLeft)
	if s.sidebarMode != "expanded" || s.sidebarWide != sidebarMin || !tt.Focused("Resize sidebar") {
		t.Errorf("← from the narrowest: %q, %v wide, focused %v; want the narrowest labels, still focused", s.sidebarMode, s.sidebarWide, tt.Focused("Resize sidebar"))
	}
	key(ui.KeyRight)
	if s.sidebarMode != "expanded" || s.sidebarWide != sidebarMin+sidebarStep {
		t.Errorf("→ from the narrowest: %q, %v wide; want a step wider", s.sidebarMode, s.sidebarWide)
	}
	// The arrows were the edge's: nothing was sought, and no page left.
	if s.nav.current().kind != "library" {
		t.Errorf("the arrows on the edge moved the page to %+v", s.nav.current())
	}
}

// Below xs there is no docked sidebar, and no edge to drag; a width out
// of the limits in the file is not taken.
func TestNoSidebarEdgeWithoutASidebar(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui.json")
	if err := os.WriteFile(path, []byte(`{"sidebarWidth":5000}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, tt := sidebarShell(t, 420, path)
	if _, ok := tt.Find("Resize sidebar"); ok {
		t.Error("below xs there is an edge to drag")
	}
	if s.sidebarWide != 0 {
		t.Errorf("a width of 5000 in the file was taken: %v", s.sidebarWide)
	}
}

// The labeled sidebar stands only where the page keeps the room it has at
// the md breakpoint, chosen or not; narrower, the rail stands and Expand
// lays the labels over the page as the drawer, the choice kept
// (aria.fm-0hrx.33).
func TestTheSidebarGivesWayToThePage(t *testing.T) {
	s, _, _ := newTestShell(t, 1280, 800, false)
	for _, tc := range []struct {
		mode string
		w    float32
		rail bool
	}{
		{"auto", bpMD, false}, {"auto", bpMD - 1, true},
		{"expanded", 1024, false}, {"expanded", bpMD, false},
		{"expanded", 700, true}, {"expanded", 590, true},
		{"rail", 1280, true},
	} {
		s.sidebarMode = tc.mode
		if got := collapsedAt(s, tc.w); got != tc.rail {
			t.Errorf("%s at %v: rail %v, want %v", tc.mode, tc.w, got, tc.rail)
		}
	}
	// A sidebar pulled wider folds sooner: the page keeps its room.
	s.sidebarMode, s.sidebarWide = "expanded", 300
	if !collapsedAt(s, bpMD+40) {
		t.Errorf("a 300px sidebar stands beside a page of %v", bpMD+40-sidebarWidthAt(s, bpMD+40))
	}
}

func TestExpandWhereTheLabelsDontFitOpensTheDrawer(t *testing.T) {
	s, tt, _ := newTestShell(t, 590, 900, false)
	s.update(func() { s.sidebarMode = "rail" })
	settle(tt)
	if err := tt.Click("Expand sidebar"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !s.navOpen || s.sidebarMode != "expanded" {
		t.Fatalf("after Expand at 590: drawer %v, mode %q", s.navOpen, s.sidebarMode)
	}
	if pageWidthAt(s, 590) != 590-railW {
		t.Errorf("the page is %v wide under the drawer, want the rail's %v", pageWidthAt(s, 590), 590-railW)
	}
	if err := tt.Click("Close navigation"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if s.navOpen {
		t.Error("the drawer stayed open")
	}
}

// sidebarWidthAt, collapsedAt and pageWidthAt ask the sidebar's sums for a
// window w wide: in 1.0 the width is Shell state (s.winW), not a parameter
// (aria.fm-gt8g). Each puts the window's own width back.
func sidebarWidthAt(s *Shell, w float32) float32 {
	defer func(was float32) { s.winW = was }(s.winW)
	s.winW = w
	return s.sidebarWidth()
}

func collapsedAt(s *Shell, w float32) bool {
	defer func(was float32) { s.winW = was }(s.winW)
	s.winW = w
	return s.sidebarCollapsed()
}

func pageWidthAt(s *Shell, w float32) float32 {
	defer func(was float32) { s.winW = was }(s.winW)
	s.winW = w
	return s.pageWidth()
}

// The rows are as tall with their labels as in the rail, so no glyph moves
// up or down when the sidebar is toggled (aria.fm-c9rw).
func TestTogglingTheSidebarMovesNoRow(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	at := func(mode string) (rows [3]ui.Rect) {
		edit(s, tt, func() { s.sidebarMode = mode })
		arrive(tt)
		shot(t, tt, "sidebar-rows-"+mode)
		for i, label := range []string{"Library", "Search", "Stats"} {
			rows[i] = place(t, tt, label)
		}
		return rows
	}
	rail, labeled := at("rail"), at("expanded")
	for i := range rail {
		if rail[i].Y != labeled[i].Y || rail[i].H != labeled[i].H {
			t.Errorf("row %d is at %+v in the rail and %+v with its label", i, rail[i], labeled[i])
		}
	}
	if d := labeled[1].Y - labeled[0].Y; d != 30 {
		t.Errorf("the rows are %v apart, want 30", d)
	}
}

// Nor does one move sideways: a resting glyph is drawn the same, pixel for
// pixel, in the rail and beside its label, at every scale a display has. Half
// a pixel between them was seen as a step to the right (aria.fm-c9rw).
func TestTogglingTheSidebarMovesNoGlyph(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		tt.SetScale(scale)
		// The glyphs of Search and Stats, which are not the page shown.
		glyphs := func(mode string) *image.RGBA {
			edit(s, tt, func() { s.sidebarMode = mode })
			arrive(tt)
			search, stats := place(t, tt, "Search"), place(t, tt, "Stats")
			px := func(v float32) int { return int(v * scale) }
			out := image.NewRGBA(image.Rect(0, 0, px(28), px(stats.Y+stats.H-search.Y)))
			draw.Draw(out, out.Bounds(), tt.Image(), image.Pt(px(14), px(search.Y)), draw.Src)
			return out
		}
		rail, labeled := glyphs("rail"), glyphs("expanded")
		if !bytes.Equal(rail.Pix, labeled.Pix) {
			t.Errorf("at %vx the glyphs are not drawn in the same place", scale)
		}
		if blank := image.NewUniform(rail.At(0, 0)); func() bool {
			for i := 0; i < len(rail.Pix); i += 4 {
				if r, _, _, _ := blank.RGBA(); rail.Pix[i] != uint8(r>>8) {
					return false
				}
			}
			return true
		}() {
			t.Fatalf("at %vx there is no glyph where the test looks", scale)
		}
	}
}
