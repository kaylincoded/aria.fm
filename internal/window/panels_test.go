package window

import "testing"

// One side panel is open at a time: opening another closes it, and the
// one open closes when asked for again.
func TestOneSidePanelAtATime(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	arrive(tt)
	if got := s.openPanel(); got != "" {
		t.Fatalf("a new window has %q open", got)
	}
	for _, name := range panelOrder {
		edit(s, tt, func() { s.showPanel(name) })
		open := 0
		for _, other := range panelOrder {
			if *s.panelFlag(other) {
				open++
			}
		}
		if got := s.openPanel(); got != name || open != 1 {
			t.Errorf("after showing %q, %q is open and %d are", name, got, open)
		}
	}
	edit(s, tt, func() { s.togglePanel(panelQueue) })
	if !s.queueOpen || s.nowPlayingOpen || s.devicesOpen {
		t.Errorf("toggling the queue from another panel: queue=%v devices=%v now playing=%v", s.queueOpen, s.devicesOpen, s.nowPlayingOpen)
	}
	// At 1280 the panel docks beside the page, which stays in view, so it
	// does not count as covered (aria.fm-krzw; panel_dock_test.go has the
	// narrow window, where it does).
	if !s.docked() || s.overlaid() {
		t.Errorf("a panel open at 1280: docked=%v, page covered=%v", s.docked(), s.overlaid())
	}
	edit(s, tt, func() { s.togglePanel(panelQueue) })
	if got := s.openPanel(); got != "" || s.overlaid() {
		t.Errorf("toggling the open queue leaves %q open", got)
	}
	if s.panelFlag("nothing") != nil {
		t.Error("a name that is no panel's has a switch")
	}
	edit(s, tt, func() { s.showPanel(panelDevices) })
	edit(s, tt, func() { s.showPanel("") })
	if got := s.openPanel(); got != "" {
		t.Errorf("closing them all leaves %q open", got)
	}
}
