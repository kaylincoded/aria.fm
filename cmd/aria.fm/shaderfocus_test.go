package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// ShaderBackdrop.tsx (aria.fm-i24e.19.43): "rAF paused on document.hidden
// and window blur". Its onBlur cancels the frame it has out and its onFocus
// starts the loop again with `last = 0`, so the field resumes where it
// stopped rather than jumping.
//
// The Tester draws on the CPU, where the field stands aside
// (TestShaderBackdropIsFreeOnTheCPU), so these have it draw anyway, in a
// small rectangle, to see what it asks for.

// fieldProbe draws one shader backdrop as if on a GPU.
func fieldProbe(t *testing.T) (*shell, *ui.Tester, *shaderField) {
	t.Helper()
	registerFonts()
	was := fieldAccelerated
	fieldAccelerated = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { fieldAccelerated = was })
	s := newShell(newFixture(), func(fn func()) { testUpdates <- fn })
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(0, 0, 0)).Children(func() {
			s.shaderBackdrop(c, "probe", &fixturePalette, true, 0.5)
		})
	}, 64, 36)
	tt.Frame()
	st := featureState(s, "shader:probe", func() *shaderField { return nil })
	if st == nil {
		t.Fatal("no field state")
	}
	return s, tt, st
}

// pbFocusWindow is the two listeners watchWindowFocus takes of a window.
type pbFocusWindow struct{ focus, blur func() }

func (w *pbFocusWindow) OnFocus(fn func()) func() { w.focus = fn; return func() {} }
func (w *pbFocusWindow) OnBlur(fn func()) func()  { w.blur = fn; return func() {} }

// land runs what a listener sent to the main thread, and the frame after.
func land(t *testing.T, tt *ui.Tester) {
	t.Helper()
	select {
	case fn := <-testUpdates:
		fn()
	case <-time.After(time.Second):
		t.Fatal("the listener updated nothing")
	}
	tt.Frame()
}

func TestShaderFieldStopsWhileTheWindowIsUnfocused(t *testing.T) {
	s, tt, st := fieldProbe(t)
	win := &pbFocusWindow{}
	watchWindowFocus(win, s, s.update)

	// Focused, it runs: a frame asked for on every paint, its clock moving.
	if !tt.FramePending() {
		t.Fatal("setup: focused, the field asks for no frames")
	}
	t0 := st.time
	tt.Advance(500 * time.Millisecond)
	if st.time-t0 < 0.3 {
		t.Fatalf("setup: focused, the field's clock moved %vs in 500ms", st.time-t0)
	}

	// The window loses the focus.
	win.blur()
	land(t, tt)
	if !s.windowBlurred {
		t.Fatal("OnBlur didn't reach the shell")
	}
	if tt.FramePending() {
		t.Errorf("unfocused, the field still asks for frames")
	}
	frozen := st.time
	tt.Advance(5 * time.Second)
	tt.Frame() // something else repaints the window
	tt.Frame()
	if st.time != frozen {
		t.Errorf("unfocused, the field's clock moved %vs", st.time-frozen)
	}
	if tt.FramePending() {
		t.Errorf("unfocused and repainted, the field asks for frames again")
	}

	// And gets it back: the loop starts again, from where it stopped.
	win.focus()
	land(t, tt)
	if s.windowBlurred {
		t.Fatal("OnFocus didn't reach the shell")
	}
	if !tt.FramePending() {
		t.Errorf("focused again, the field asks for no frames")
	}
	if jump := st.time - frozen; jump > 0.02 {
		t.Errorf("the first frame back jumped the field %vs; the component restarts its delta (last = 0)", jump)
	}
	tt.Advance(500 * time.Millisecond)
	if st.time-frozen < 0.3 {
		t.Errorf("focused again, the field's clock moved %vs in 500ms", st.time-frozen)
	}
}

// The colors don't ease while it is stopped either: no tick runs.
func TestShaderFieldHoldsItsColorsWhileUnfocused(t *testing.T) {
	s, tt, st := fieldProbe(t)
	s.windowBlurred = true
	tt.Frame()
	// Still on its way from the default palette to the cover's.
	before := st.cur
	if before == fixturePalette {
		t.Fatal("setup: the field has already arrived")
	}
	for range 10 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	if st.cur != before {
		t.Errorf("unfocused, the field's colors moved %v → %v", before, st.cur)
	}
}
