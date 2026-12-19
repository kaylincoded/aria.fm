package window

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// The sidebar's width is the listener's (aria.fm-0hrx.11): its edge drags,
// a double click on it folds the labels into the rail, and with the
// keyboard's focus on it the arrows move it.

// sidebarWidth is how wide the labeled sidebar stands in the window: the
// width it came with until the listener moves it, and then theirs, less
// whatever of the room they added the page needs back. It reads Shell
// state, so it is read in a binding.
func (s *Shell) sidebarWidth() float32 {
	w := s.winW
	wide := s.sidebarWide
	if wide == 0 {
		return sidebarW
	}
	wide = min(max(wide, sidebarMin), sidebarMax)
	if wide > sidebarW {
		wide = max(sidebarW, min(wide, w-sidebarPageMin))
	}
	return wide
}

// sidebarPulled is the sidebar a pull of its edge to x asks for: the rail
// from nearer the rail's width than the narrowest labels', and the labels
// at x, within their limits, from there on.
func sidebarPulled(x float32) (rail bool, wide float32) {
	if x < (railW+sidebarMin)/2 {
		return true, 0
	}
	return false, min(max(x, sidebarMin), sidebarMax)
}

// setSidebar is the sidebar as its edge leaves it: the rail, or the labels
// wide wide, 0 for as wide as they were. Either is the listener's choice
// from then on, as the collapse button's is, at every width of the window.
func (s *Shell) setSidebar(rail bool, wide float32) {
	if rail {
		s.sidebarMode = "rail"
		return
	}
	s.sidebarMode = "expanded"
	if wide != 0 {
		s.sidebarWide = wide
	}
}

// sidebarEdge is the labeled sidebar's right edge as a handle, drawn over
// the edge in the content row. It is 7 wide around the sidebar's 1px
// border, which is all there is to see of it until the pointer or the
// keyboard is on it: then that border is drawn in the quiet ink a hovered
// border takes elsewhere, and the pointer is the column-resize cursor.
//
// The rail has no handle: nothing on it resizes, so nothing there says it
// would (aria.fm-0hrx.26). Its Expand button brings the labels back. A
// drag that pulls the labels into the rail keeps its handle until it lets
// go, so the same drag can pull them out again.
func (s *Shell) sidebarEdge() {
	k := &s.k
	rail := s.when(func() bool { return s.sidebarCollapsed() })
	at := bind(s, func() float32 {
		if rail() {
			return railW
		}
		return s.sidebarWidth()
	})
	ui.Show(s.when(func() bool { return !rail() || s.sidebarPulling }), func() {
		// KeepFocus: a press on the edge is not a move of the keyboard, or
		// the arrows would go on resizing after a drag in place of seeking.
		// Tab comes to it after the page and before the bar: what is
		// placed by hand takes its turn after its siblings.
		h := ui.ButtonBase().Key("sidebar-edge").Label("Resize sidebar").KeepFocus().Group()
		// Above the content column made after it: in 1.0 later siblings
		// take the pointer first, and the edge's right half lies over the
		// page, where it is grabbed (aria.fm-gt8g).
		h.Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(func() float32 { return at() - 4 }), style.Width(7), style.Cursor(style.CursorResizeColumn),
			style.ZIndex(1))
		// The press captures the pointer, so the edge is held wherever the
		// pointer goes until it lets go. The sidebar follows where the
		// pointer is in the window, not the sum of its moves, so a move
		// missed or read twice leaves it nowhere but under the pointer
		// (aria.fm-0hrx.26).
		h.OnPointer(func(ev ui.PointerEvent) {
			x := ev.Window.X
			switch ev.Kind {
			case ui.PointerPress:
				s.act(func() {
					if ev.Clicks == 2 && !s.sidebarCollapsed() {
						// A double click folds the labels into the rail.
						s.setSidebar(true, 0)
						s.saveUIPrefs()
					}
					// The press: the edge is pulled from where it was
					// grabbed, so the few DIPs a click moves by are not a
					// drag, and the sidebar keeps the pointer where on the
					// edge it took it.
					s.sidebarPressed, s.sidebarPressX, s.sidebarGrab = true, x, at()-x
				})()
			case ui.PointerMove:
				if !s.sidebarPressed {
					return
				}
				s.act(func() {
					if !s.sidebarPulling && (x-s.sidebarPressX >= 3 || x-s.sidebarPressX <= -3) {
						s.sidebarPulling = true
					}
					if s.sidebarPulling {
						s.setSidebar(sidebarPulled(x + s.sidebarGrab))
					}
				})()
			case ui.PointerRelease, ui.PointerCancel:
				s.act(func() {
					if s.sidebarPulling {
						s.saveUIPrefs()
					}
					s.sidebarPressed, s.sidebarPulling = false, false
				})()
			}
		})
		// With the keyboard's focus on it the arrows move it; the rail has
		// no handle to take them.
		h.OnShortcut(0, ui.KeyLeft, s.act(func() {
			if !s.sidebarCollapsed() {
				// Narrower, down to the narrowest: the rail, which has no
				// handle, would take the keyboard's focus with it.
				s.setSidebar(false, max(s.sidebarWidth()-sidebarStep, sidebarMin))
				s.saveUIPrefs()
			}
		}))
		h.OnShortcut(0, ui.KeyRight, s.act(func() {
			if !s.sidebarCollapsed() {
				s.setSidebar(false, min(s.sidebarWidth()+sidebarStep, sidebarMax))
				s.saveUIPrefs()
			}
		}))
		// The border lights while the edge is hovered, held or has the
		// keyboard's focus (a press keeps the focus where it was, so only
		// the keyboard brings it here).
		h.Children(func() {
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(3), style.Width(1),
				style.Dynamic(bind(s, func() style.Attr {
					lit := style.Background(theme.WithAlpha(k.MutedForeground, 0.4))
					if s.sidebarPressed {
						return lit
					}
					return style.Of(style.GroupHover(lit), style.GroupFocusWithin(lit))
				})))
		})
	})
}
