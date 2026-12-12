package window

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// sidebarShell is a signed-in window whose UI preferences are kept in a
// file of the test's.
func sidebarShell(t *testing.T, w int, path string) (*Shell, *ui.Tester) {
	t.Helper()
	s, tt, _ := newTestShell(t, w, 800, false)
	s.uiPrefs = loadUIPrefs(path)
	s.applyUIPrefs()
	settle(tt)
	return s, tt
}

// The labeled sidebar's width within its limits, and what a pull of its
// edge asks for.
func TestTheSidebarsWidthAndItsLimits(t *testing.T) {
	s, _, _ := newTestShell(t, 1280, 800, false)
	for _, c := range []struct{ wide, window, want float32 }{
		{0, 1280, sidebarW},           // as it came
		{300, 1280, 300},              // the listener's
		{100, 1280, sidebarMin},       // a width from under the limits
		{900, 1280, sidebarMax},       // and from over them
		{360, 800, 320},               // what was added gives way to the page
		{360, 600, sidebarW},          // down to the width it came with
		{sidebarMin, 600, sidebarMin}, // a narrower one is nobody's to widen
	} {
		s.sidebarWide = c.wide
		if got := s.sidebarWidth(c.window); got != c.want {
			t.Errorf("a sidebar left %v wide in a window of %v stands %v wide, want %v", c.wide, c.window, got, c.want)
		}
	}
	for _, c := range []struct {
		x    float32
		rail bool
		wide float32
	}{
		{0, true, 0}, {127, true, 0}, {128, false, sidebarMin}, {199, false, sidebarMin},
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
		tt.Move(to, y)
		settle(tt)
	}
	stands := func(what string, wide float32) {
		t.Helper()
		back, edge := found(t, tt, "Back"), found(t, tt, "Resize sidebar")
		if got := s.sidebarWidth(1280); got != wide || s.sidebarCollapsed(1280) || !near1(back.X, wide+8) || !near1(edge.X+4, wide) {
			t.Errorf("%s: the sidebar is %v wide (rail=%v), Back at %v and the edge at %v; want %v wide", what, got, s.sidebarCollapsed(1280), back.X, edge.X, wide)
		}
		if got := s.pageWidth(1280); got != 1280-wide {
			t.Errorf("%s: the page is drawn for %v, want %v", what, got, 1280-wide)
		}
	}

	// A press that barely moves is a click, and changes nothing.
	tt.Press(x, y)
	pull(x + 2)
	tt.Release(x+2, y)
	settle(tt)
	if s.sidebarWide != 0 || s.sidebarMode != "auto" {
		t.Fatalf("a click on the edge left the sidebar %v wide, %q", s.sidebarWide, s.sidebarMode)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("a click on the edge wrote the preferences")
	}

	// Later, so that the press is not the second of a double click.
	tt.Advance(2 * time.Second)
	tt.Press(x, y)
	pull(x + 60)
	stands("pulled out by 60", sidebarW+60)
	pull(x + 900)
	stands("pulled past the widest", sidebarMax)
	pull(x - 60)
	stands("pulled in under the narrowest", sidebarMin)
	pull(100)
	if !s.sidebarCollapsed(1280) || s.sidebarMode != "rail" {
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
	tt.Release(x+76, y)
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

// A double click on the edge switches between the rail and the labels,
// which come back as wide as they were.
func TestADoubleClickOnTheSidebarsEdge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui.json")
	s, tt := sidebarShell(t, 1280, path)
	s.sidebarWide = 300
	settle(tt)
	twice := func() {
		t.Helper()
		edge := found(t, tt, "Resize sidebar")
		x, y := edge.X+edge.W/2, float32(400)
		tt.ClickAt(x, y)
		tt.ClickAt(x, y)
		settle(tt)
	}
	twice()
	if s.sidebarMode != "rail" || s.sidebarWide != 300 {
		t.Fatalf("a double click on the edge of the labels: %q, %v wide", s.sidebarMode, s.sidebarWide)
	}
	if p := loadUIPrefs(path); p.sidebarMode() != "rail" || p.file.SidebarWidth != 300 {
		t.Errorf("stored %+v, want the rail and 300", p.file)
	}
	twice()
	if s.sidebarMode != "expanded" || s.sidebarWidth(1280) != 300 {
		t.Errorf("a double click on the edge of the rail: %q, %v wide; want the labels at 300", s.sidebarMode, s.sidebarWidth(1280))
	}
}

// With the keyboard's focus on the edge the arrows move it a step, to the
// rail from the narrowest and back from the rail.
func TestTheArrowsMoveTheSidebarsEdge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui.json")
	s, tt := sidebarShell(t, 1280, path)
	// A press on the edge is no move of the keyboard: the arrows go on
	// seeking after a drag.
	edge := found(t, tt, "Resize sidebar")
	tt.ClickAt(edge.X+edge.W/2, 400)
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
	key(ui.KeyLeft)
	if s.sidebarMode != "rail" || s.sidebarWide != sidebarMin {
		t.Errorf("← from the narrowest: %q, %v wide; want the rail", s.sidebarMode, s.sidebarWide)
	}
	key(ui.KeyLeft)
	key(ui.KeyRight)
	if s.sidebarMode != "expanded" || s.sidebarWide != sidebarMin {
		t.Errorf("→ from the rail: %q, %v wide; want the labels as they were", s.sidebarMode, s.sidebarWide)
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
