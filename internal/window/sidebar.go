package window

import "github.com/egoist/mygo/ui"

// The sidebar's width is the listener's (aria.fm-0hrx.11): its edge drags,
// a double click on it switches between the rail and the labels, and with
// the keyboard's focus on it the arrows move it.

// sidebarWidth is how wide the labeled sidebar stands in a window w wide:
// the width it came with until the listener moves it, and then theirs,
// less whatever of the room they added the page needs back.
func (s *Shell) sidebarWidth(w float32) float32 {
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

// sidebarEdge is the docked sidebar's right edge as a handle, drawn over
// the edge in the content row. It is 7 wide around the sidebar's 1px
// border, which is all there is to see of it until the pointer or the
// keyboard is on it.
func (s *Shell) sidebarEdge(c *ui.Context, w float32) {
	k := &s.k
	rail := s.sidebarCollapsed(w)
	at := s.sidebarWidth(w)
	if rail {
		at = railW
	}
	// KeepFocus: a press on the edge is not a move of the keyboard, or the
	// arrows would go on resizing after a drag in place of seeking. Tab
	// comes to it after the page and before the bar: what is placed by
	// hand takes its turn after its siblings.
	h := ui.ButtonBase(c.Key("sidebar-edge")).Absolute().Top(0).Bottom(0).Left(at - 4).Width(7).
		Label("Resize sidebar").Cursor(ui.CursorResizeColumn).KeepFocus()
	// Dragged, not Pressed, says the edge is held: a press stops being
	// one as the pointer leaves the 7 DIPs it began on, and goes on
	// dragging.
	dx, _, held := h.Dragged()
	switch {
	case !held:
		if s.sidebarPulling {
			s.saveUIPrefs()
		}
		s.sidebarPull, s.sidebarPulling = 0, false
	default:
		// The pull is counted from the press, so the few DIPs a click
		// moves by are not a drag, and a drag past a limit comes back
		// from where the pointer is and not from the limit.
		s.sidebarPull += dx
		if !s.sidebarPulling && (s.sidebarPull >= 3 || s.sidebarPull <= -3) {
			s.sidebarPulling, s.sidebarPull = true, at+s.sidebarPull
		}
		if s.sidebarPulling {
			s.setSidebar(sidebarPulled(s.sidebarPull))
		}
	}
	switch {
	case h.DoubleClicked():
		s.setSidebar(!rail, 0)
		s.saveUIPrefs()
	case h.Shortcut(0, ui.KeyLeft) && !rail:
		// Narrower, and from the narrowest the rail.
		s.setSidebar(at <= sidebarMin, max(at-sidebarStep, sidebarMin))
		s.saveUIPrefs()
	case h.Shortcut(0, ui.KeyRight):
		// Wider, and from the rail the labels as they were.
		wide := min(at+sidebarStep, sidebarMax)
		if rail {
			wide = 0
		}
		s.setSidebar(false, wide)
		s.saveUIPrefs()
	}
	if h.Hovered() || held || h.FocusVisible() {
		h.Children(func() {
			ui.Box(c).Absolute().Top(0).Bottom(0).Left(3).Width(2).Background(k.Foreground)
		})
	}
}
