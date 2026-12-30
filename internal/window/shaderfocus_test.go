package window

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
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
func fieldProbe(t *testing.T) (*Shell, *ui.Tester, *shaderField) {
	t.Helper()
	RegisterFonts()
	was := fieldAccelerated
	fieldAccelerated = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { fieldAccelerated = was })
	newFlight()
	s := newShell(newFixture(), func(fn func()) { testUpdates <- fn })
	tt := ui.NewTester(func() {
		// What a listener hands to update lands in this window
		// (landUpdate), as the Shell's own view would arrange.
		s.post = ui.Current().Post
		testPost = s.post
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(0, 0, 0))).Children(func() {
			s.shaderBackdrop("probe", fixedPalette, true, 0.5)
		})
	}, 64, 36)
	t.Cleanup(tt.Close)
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
		landUpdate(fn)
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
	if !tt.FrameRequested() {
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
	if tt.FrameRequested() {
		t.Errorf("unfocused, the field still asks for frames")
	}
	frozen := st.time
	tt.Advance(5 * time.Second)
	tt.Frame() // something else repaints the window
	tt.Frame()
	if st.time != frozen {
		t.Errorf("unfocused, the field's clock moved %vs", st.time-frozen)
	}
	if tt.FrameRequested() {
		t.Errorf("unfocused and repainted, the field asks for frames again")
	}

	// And gets it back: the loop starts again, from where it stopped.
	win.focus()
	land(t, tt)
	if s.windowBlurred {
		t.Fatal("OnFocus didn't reach the shell")
	}
	if !tt.FrameRequested() {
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
	edit(s, tt, func() { s.windowBlurred = true })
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

// The seek line under an unfocused window (aria.fm-i24e.24). Unfocused is not
// hidden: the line goes on gliding, as the 0.8.x app's rAF loop does on blur.
// What it must not do is take the stopped field with it. MyGo v0.7.3 paints
// a frame that only a Draw asked for by running that Draw alone
// (ui/repaint.go), so the field's own Draw is not called; and its renderers
// redraw only where the scene changed, grown by any backdrop-reading effect
// the change touches, whole (scene.Differ.AddBackdrops). The field is such
// an effect, and its box ran the window's height from the top of the stage,
// under the bar: the line's two pixels met it on every frame, and every
// frame redrew the field.

// fieldPaints has the field's shader record where and with what it would
// draw, in place of running a pixel at a time, as if on a GPU.
type fieldPaints struct {
	n    int
	rect ui.Rect
	o    shader.Options
}

func recordField(t *testing.T) *fieldPaints {
	t.Helper()
	rec := &fieldPaints{}
	accel, paint := fieldAccelerated, fieldPaint
	fieldAccelerated = func(*ui.Painter) bool { return true }
	fieldPaint = func(_ *ui.Painter, r ui.Rect, o shader.Options) { rec.n, rec.rect, rec.o = rec.n+1, r, o }
	t.Cleanup(func() { fieldAccelerated, fieldPaint = accel, paint })
	return rec
}

func TestShaderFieldKeepsClearOfTheSeekLine(t *testing.T) {
	for _, size := range [][2]int{{1600, 900}, {1280, 800}, {700, 500}, {420, 700}} {
		rec := recordField(t)
		s, tt, _ := newCountingShell(t, size[0], size[1])
		edit(s, tt, func() { s.navigate(route{kind: "album", id: "al-2"}) })
		settle(tt)
		for _, blurred := range []bool{false, true} {
			rec.n = 0
			edit(s, tt, func() { s.windowBlurred = blurred }) // and the frame after
			if rec.n == 0 {
				t.Fatalf("%v blurred=%v: the field wasn't drawn", size, blurred)
			}
			seek, ok := tt.Find("Seek")
			if !ok {
				t.Fatal("no seek line")
			}
			// The renderers take a changed operation's box two pixels
			// beyond its edge, five under a transform, and an effect's
			// backdrop one beyond its own.
			if gap := seek.Y - (rec.rect.Y + rec.rect.H); gap < fieldClear {
				t.Errorf("%v blurred=%v: the field is drawn to y=%v and the seek line starts at %v: %v apart, want %v or the line's frames redraw the field",
					size, blurred, rec.rect.Y+rec.rect.H, seek.Y, gap, float32(fieldClear))
			}
			// The part drawn is the same part of the same field: it is
			// still laid out over the window's height.
			lead, _ := rec.o.Uniforms["Lead"].([]float32)
			trail, _ := rec.o.Uniforms["Trail"].([]float32)
			if len(lead) != 2 || len(trail) != 2 {
				t.Fatalf("%v: the field isn't told what part of its box it draws (Lead %v, Trail %v)", size, lead, trail)
			}
			if lead[0] != 0 || lead[1] != 0 {
				t.Errorf("%v: the part drawn starts %v into the field, want its top left corner", size, lead)
			}
			if fw, fh := rec.rect.W+trail[0], rec.rect.H+trail[1]; fw != rec.rect.W || fh != float32(size[1]) {
				t.Errorf("%v: the field is laid out over %v × %v, want the stage's width by the window's height (%v × %v)", size, fw, fh, rec.rect.W, size[1])
			}
		}
	}
}

// Cut short by a clip, the field paints the pixels it painted whole, and
// none in the band it leaves clear.
func TestShaderFieldCutShortPaintsTheSameField(t *testing.T) {
	RegisterFonts()
	was := fieldAccelerated
	fieldAccelerated = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { fieldAccelerated = was })
	const w, h, cut = 64, 36, 24
	render := func(clipped bool) *image.RGBA {
		newFlight()
		s := newShell(newFixture(), func(fn func()) { testUpdates <- fn })
		s.windowBlurred = true // its clock stands, so two windows draw one field
		tt := ui.NewTester(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(0, 0, 0))).Children(func() {
				hold := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(w), style.Height(h))
				if clipped {
					hold.Style(style.Height(cut), style.Overflow(style.Clip))
				}
				hold.Children(func() {
					ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(w), style.Height(h)).Children(func() {
						s.shaderBackdrop("probe", fixedPalette, true, 0.5)
					})
				})
			})
		}, w, h)
		t.Cleanup(tt.Close)
		tt.Frame()
		return tt.Image()
	}
	whole, part := render(false), render(true)
	lit := 0
	for y := range h {
		for x := range w {
			a, b := whole.RGBAAt(x, y), part.RGBAAt(x, y)
			switch {
			case y < cut-fieldClear:
				if a != b {
					t.Fatalf("pixel %d,%d is %v cut short and %v whole: the part drawn isn't the same field", x, y, b, a)
				}
				if a.R > 0 || a.G > 0 || a.B > 0 {
					lit++
				}
			case b.R != 0 || b.G != 0 || b.B != 0:
				t.Fatalf("pixel %d,%d is %v: the field is drawn within %d of where the clip cuts it", x, y, b, fieldClear)
			}
		}
	}
	if lit == 0 {
		t.Fatal("the field painted nothing: nothing was compared")
	}
}

// What an unfocused window costs while music plays, measured: the seek line
// is painted at the display's rate, the view is built once a second for the
// timestamp, and the field is painted with the view, not with the line.
func TestUnfocusedPlaybackPaintsTheSeekLineNotTheField(t *testing.T) {
	rec := recordField(t)
	s, tt, builds := newCountingShell(t, 1280, 800)
	edit(s, tt, func() { s.navigate(route{kind: "album", id: "al-2"}) }) // no row of it is playing
	settle(tt)
	edit(s, tt, func() { s.windowBlurred = true })
	tt.Frame()
	tt.Advance(time.Second) // the slide and the hero's fade are over
	*builds, rec.n = 0, 0
	was := seekFill(t, tt)
	frames := 0
	for range 120 {
		if tt.FrameRequested() {
			frames++
		}
		advance(tt, time.Second/60)
	}
	if frames < 110 {
		t.Errorf("unfocused, the window painted %d frames in 2s: the seek line stopped gliding", frames)
	}
	if got := seekFill(t, tt); got-was < 8 {
		t.Errorf("unfocused, 2s of playback moved the seek line %dpx, want about 12", got-was)
	}
	if *builds > 3 {
		t.Errorf("unfocused, the view was built %d times in 2s", *builds)
	}
	if rec.n > *builds {
		t.Errorf("unfocused, the field was painted %d times in 2s for %d views built: the seek line's frames paint it", rec.n, *builds)
	}
}
