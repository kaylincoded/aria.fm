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
	if !s.overlaid() {
		t.Error("a panel is open and the page does not count as covered")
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
