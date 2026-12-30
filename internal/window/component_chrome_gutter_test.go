package window

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// gutterBox is a 200x195 scroller whose content is a square as wide as the
// scroller less its right padding: 200 tall without the gutter, which
// overflows by 5, and 190 with it, which fits. The Now playing panel's
// square cover is this case (aria.fm-gt8g).
func gutterBox(seen *[]float32, release func() any) func() {
	return func() {
		ui.Box().Style(style.Width(200), style.Height(195)).Children(func() {
			body := ui.ScrollView().Key("body")
			var g func() float32
			if release != nil {
				g = overflowGutter(body, ui.NewScrollState(), release)
			} else {
				g = overflowGutter(body, ui.NewScrollState())
			}
			body.Style(style.Width(200), style.Height(195), style.PaddingRight(func() float32 {
				v := g()
				*seen = append(*seen, v)
				return v
			}))
			body.Children(func() {
				ui.Box().Style(style.Width(style.Fill), style.AspectRatio(1))
			})
		})
	}
}

// A scroller that fits only once its gutter is there keeps the gutter, as
// Chromium keeps the bar it laid out: it does not flip the gutter, and the
// layout with it, on every frame while the window is idle.
func TestTheOverflowGutterHoldsWhereItEndsTheOverflow(t *testing.T) {
	var seen []float32
	tt := ui.NewTester(gutterBox(&seen, nil), 300, 300)
	t.Cleanup(tt.Close)
	checksReactivity(t, tt)
	tt.Advance(time.Second)
	before, n := tt.Stats().Frames, len(seen)
	tt.Advance(time.Second)
	if worked := tt.Stats().Frames - before; worked > 1 {
		t.Errorf("idle for a second the scroller laid out %d frames; its gutter went %v", worked, seen[n:])
	}
	if got := seen[len(seen)-1]; got != scrollGutter {
		t.Errorf("at rest the gutter is %v, want %v: the content overflows without it", got, float32(scrollGutter))
	}
	if tt.FrameRequested() {
		t.Error("the idle scroller still asks for frames")
	}
}

// The held gutter goes when the release key changes, so content that
// then fits without it (the next song's shorter panel) takes it back; with
// the key unchanged the gutter holds, as the content's own change is not
// seen while it fits.
func TestTheOverflowGutterLetsGoOnItsReleaseKey(t *testing.T) {
	var seen []float32
	key, tall := ui.NewSignal(1), ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(200), style.Height(195)).Children(func() {
			body := ui.ScrollView().Key("body")
			g := overflowGutter(body, ui.NewScrollState(), func() any { return key.Get() })
			body.Style(style.Width(200), style.Height(195), style.PaddingRight(func() float32 {
				v := g()
				seen = append(seen, v)
				return v
			}))
			body.Children(func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(func() float32 {
					if tall.Get() {
						return 400
					}
					return 100
				}))
			})
		})
	}, 300, 300)
	t.Cleanup(tt.Close)
	checksReactivity(t, tt)
	tt.Advance(time.Second)
	if got := seen[len(seen)-1]; got != scrollGutter {
		t.Fatalf("overflowing, the gutter is %v", got)
	}
	tall.Set(false)
	tt.Advance(time.Second)
	if got := seen[len(seen)-1]; got != scrollGutter {
		t.Errorf("with the key unchanged the gutter went (%v): it holds", got)
	}
	key.Set(2)
	tt.Advance(time.Second)
	if got := seen[len(seen)-1]; got != 0 {
		t.Errorf("after the key changed, content that fits keeps a gutter of %v", got)
	}
}

// Content that changes with its key, as a Preferences tab does, is judged
// by its own overflow: the scroller still reports the old content's as the
// key changes, and that must not hold the gutter for content that fits
// (aria.fm-gt8g).
func TestTheOverflowGutterJudgesNewContentByItsOwnOverflow(t *testing.T) {
	var seen []float32
	key := ui.NewSignal(1)
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(200), style.Height(195)).Children(func() {
			body := ui.ScrollView().Key("body")
			g := overflowGutter(body, ui.NewScrollState(), func() any { return key.Get() })
			body.Style(style.Width(200), style.Height(195), style.PaddingRight(func() float32 {
				v := g()
				seen = append(seen, v)
				return v
			}))
			body.Children(func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(func() float32 {
					if key.Get() == 1 {
						return 400
					}
					return 100
				}))
			})
		})
	}, 300, 300)
	t.Cleanup(tt.Close)
	checksReactivity(t, tt)
	tt.Advance(time.Second)
	if got := seen[len(seen)-1]; got != scrollGutter {
		t.Fatalf("overflowing, the gutter is %v", got)
	}
	key.Set(2)
	tt.Advance(time.Second)
	if got := seen[len(seen)-1]; got != 0 {
		t.Errorf("new content that fits keeps a gutter of %v: the old content's overflow held it", got)
	}
}
