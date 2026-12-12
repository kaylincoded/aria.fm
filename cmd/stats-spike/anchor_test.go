package main

import (
	"fmt"
	"image"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The Overview's scroll anchor (scroll_anchor.go, aria.fm-gt8g.1): what the
// user looks at stays where it is on screen as the window resizes.

// viewTop is where the Overview's scroll view starts in the window.
func viewTop(s *Shell) float32 { return s.anchor.view.LayoutBounds().Y }

// scrollToPlace scrolls the Overview so that at, a box read from the last
// frame, is off below the view's top, and lets the scroll settle and go
// quiet, as a user would before dragging the window's edge.
func scrollToPlace(t *testing.T, tt *ui.Tester, s *Shell, at func() (ui.Rect, bool), off float32) {
	t.Helper()
	for range 3 {
		r, ok := at()
		if !ok {
			t.Fatalf("nothing to scroll to; texts %q", tt.Texts())
		}
		y := ui.Untrack(s.anchor.state.Y)
		s.anchor.state.ScrollTo(0, y+(r.Y-viewTop(s))-off)
		settle(t, tt, s, "")
	}
	tt.Advance(300 * time.Millisecond)
}

// anchorShots are the widths the albums' drag is saved at.
var anchorShots = []float32{1200, 1000, 800, 700}

// widthSteps are the widths of a drag from 1600 to 700 and back, step
// pixels a frame.
func widthSteps(step float32) []float32 {
	var ws []float32
	for w := float32(1600) - step; w > 700; w -= step {
		ws = append(ws, w)
	}
	ws = append(ws, 700)
	for w := float32(700) + step; w < 1600; w += step {
		ws = append(ws, w)
	}
	return append(ws, 1600)
}

// inkDiffers is the share of the pixels of the r-sized boxes at a in img
// and at b in ref that differ by more than antialiasing does.
func inkDiffers(img, ref *image.RGBA, a, b image.Point, w, h int) float64 {
	differ, all := 0, 0
	for y := range h {
		for x := range w {
			p, q := img.RGBAAt(a.X+x, a.Y+y), ref.RGBAAt(b.X+x, b.Y+y)
			d := max(absDiff(p.R, q.R), absDiff(p.G, q.G), absDiff(p.B, q.B))
			if d > 60 {
				differ++
			}
			all++
		}
	}
	return float64(differ) / float64(max(all, 1))
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// A width-only drag, scrolled to each part of the Overview, keeps the part
// the user looks at where it was on screen at every frame of the drag: the
// box's layout and, in the frame's own pixels, its ink. The correction is
// laid out and painted in the frame that resizes, so no frame shows the
// page slid under the user.
func TestScrollAnchorHoldsAWidthDrag(t *testing.T) {
	type place struct {
		name   string
		height float32
		// target is the box that must hold still, and ink whether its
		// pixels are the same at every width (a text that does not
		// reflow).
		target func(tt *ui.Tester, s *Shell) (ui.Rect, bool)
		off    float32
		ink    bool
	}
	text := func(s string) func(tt *ui.Tester, _ *Shell) (ui.Rect, bool) {
		return func(tt *ui.Tester, _ *Shell) (ui.Rect, bool) { return tt.Find(s) }
	}
	places := []place{
		{"top artists", 1000, text("Top artists"), 23, true},
		{"top tracks", 1000, text("Afterlife"), -9, true},
		{"top albums", 600, text("Top albums"), 5, true},
		// The calendar is the page's end: in a window this low its weeks
		// cross the view's top with page left under them. Its rows change
		// their text and gaps with the card's width, so the anchor, a week,
		// is held, not the line under the calendar.
		{"calendar", 400, text("Choose a day to see what you played."), 150, false},
	}
	for _, step := range []float32{4, 24} {
		for _, pl := range places {
			t.Run(fmt.Sprintf("%s at %vpx a frame", pl.name, step), func(t *testing.T) {
				s := spikeShell(t)
				tt := ui.NewTester(s.root, 1600, pl.height)
				defer tt.Close()
				settle(t, tt, s, "Top artists")
				scrollToPlace(t, tt, s, func() (ui.Rect, bool) { return pl.target(tt, s) }, pl.off)
				target := pl.target
				if !pl.ink {
					// The box held is the anchor's own.
					el, _, ok := s.anchor.choose()
					if !ok {
						t.Fatal("no candidate for the anchor")
					}
					target = func(*ui.Tester, *Shell) (ui.Rect, bool) { return el.LayoutBounds(), true }
				}
				r0, _ := target(tt, s)
				at0 := r0.Y - viewTop(s)
				el0, a0, _ := s.anchor.choose()
				anchorAt0 := a0.Y - viewTop(s)
				// A week of a whole period's calendar shares out the room the
				// month's steps would take: between 44 and 70 high.
				if pl.name == "calendar" && (a0.H < statsCalRow || a0.H > 70 || a0.W > statsCalMax) {
					t.Errorf("the anchor is %v, not a week of the calendar", a0)
				}
				ref := tt.Image()
				y0 := ui.Untrack(s.anchor.state.Y)
				if y0 <= 0 {
					t.Fatalf("not scrolled: Y %v", y0)
				}
				var anchor ui.Element
				shot := 0
				if step == 24 && pl.name == "top albums" {
					save(t, tt, "anchor-albums-1600.png")
				}
				worst := float32(0)
				for i, w := range widthSteps(step) {
					// One frame: the resize, laid out, corrected and painted.
					tt.Resize(w, pl.height)
					if i == 0 {
						anchor = s.anchor.at
					}
					if a := el0.LayoutBounds(); math.Abs(float64(a.Y-viewTop(s)-anchorAt0)) > 1 {
						t.Errorf("at %v wide the anchor is %.1f below the view's top, was %.1f", w, a.Y-viewTop(s), anchorAt0)
					}
					r, ok := target(tt, s)
					if !ok {
						t.Fatalf("at %v the target is gone", w)
					}
					at := r.Y - viewTop(s)
					worst = max(worst, float32(math.Abs(float64(at-at0))))
					if math.Abs(float64(at-at0)) > 1 {
						t.Errorf("at %v wide the target is %.1f below the view's top, was %.1f (Y %.1f of %.1f)", w, at, at0, ui.Untrack(s.anchor.state.Y), ui.Untrack(s.anchor.state.MaxY))
						continue
					}
					if pl.ink {
						img := tt.Image()
						vt := int(math.Round(float64(viewTop(s))))
						vt0 := int(math.Round(float64(r0.Y - at0)))
						a := image.Pt(int(math.Round(float64(r.X))), vt+int(math.Round(float64(at0))))
						b := image.Pt(int(math.Round(float64(r0.X))), vt0+int(math.Round(float64(at0))))
						if d := inkDiffers(img, ref, a, b, int(r0.W), int(r0.H)); d > 0.03 {
							t.Errorf("at %v wide the frame painted the target elsewhere: %.0f%% of its pixels differ", w, 100*d)
						}
					}
					// Frames of the drag down, to look at: the first at or under
					// each of these widths.
					if step == 24 && pl.name == "top albums" && shot < len(anchorShots) && w <= anchorShots[shot] && i < len(widthSteps(step))/2 {
						save(t, tt, fmt.Sprintf("anchor-albums-%v.png", w))
						shot++
					}
				}
				if anchor == (ui.Element{}) {
					t.Errorf("no anchor was picked")
				}
				t.Logf("anchor corrections %d; target held to within %.2fpx", s.anchor.corrections, worst)
				if u, w, e := tt.Untracked(), tt.OwnedWrites(), tt.StaticEffects(); len(u)+len(w)+len(e) > 0 {
					t.Errorf("untracked reads %v, owned writes %v, static effects %v", u, w, e)
				}
			})
		}
	}
}

// At the very top the page stays at the top through a drag: Y 0 stays 0.
func TestScrollAnchorLeavesTheTopAtTheTop(t *testing.T) {
	s := spikeShell(t)
	tt := ui.NewTester(s.root, 1600, 1000)
	defer tt.Close()
	settle(t, tt, s, "Top artists")
	for _, w := range widthSteps(24) {
		tt.Resize(w, 1000)
		if y := ui.Untrack(s.anchor.state.Y); y != 0 {
			t.Fatalf("at %v wide the page scrolled to %v", w, y)
		}
	}
	if s.anchor.corrections != 0 {
		t.Errorf("the anchor scrolled %d times at the top", s.anchor.corrections)
	}
}

// A height-only drag keeps the top's anchor where it was too, and a drag
// started while the user is still scrolling leaves the scroll alone.
func TestScrollAnchorHoldsAHeightDragAndStandsBackWhileScrolling(t *testing.T) {
	s := spikeShell(t)
	tt := ui.NewTester(s.root, 1600, 1000)
	defer tt.Close()
	settle(t, tt, s, "Top artists")
	find := func() (ui.Rect, bool) { return tt.Find("Top tracks") }
	scrollToPlace(t, tt, s, find, 40)
	r0, _ := find()
	at0 := r0.Y - viewTop(s)
	for h := float32(1000); h >= 600; h -= 24 {
		tt.Resize(1600, h)
		if r, _ := find(); math.Abs(float64(r.Y-viewTop(s)-at0)) > 1 {
			t.Errorf("at %v high the heading is %.1f below the view's top, was %.1f", h, r.Y-viewTop(s), at0)
		}
	}
	tt.Resize(1600, 1000)
	tt.Advance(300 * time.Millisecond)

	// The user scrolls and drags the window's edge in the same moment.
	before := s.anchor.corrections
	tt.Wheel(ui.Point{X: 800, Y: 600}, 0, 120, true, 0)
	for _, w := range []float32{1500, 1400, 1300} {
		tt.Resize(w, 1000)
	}
	if s.anchor.corrections != before {
		t.Errorf("the anchor scrolled %d times while the user scrolled", s.anchor.corrections-before)
	}
}
