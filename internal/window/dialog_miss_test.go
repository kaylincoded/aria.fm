package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A press in a dialog that lands on nothing does nothing: it closed the
// dialog, as one beside it does (aria.fm-o8hf).
func TestAPressOnABlankSpotLeavesTheDialogOpen(t *testing.T) {
	for _, d := range []struct {
		name, label string
		open        func(*Shell)
		isOpen      func(*Shell) bool
		// stays is that a press beside it leaves it open too.
		stays bool
	}{
		{"preferences", "Preferences", func(s *Shell) { s.preferencesOpen, s.prefs().tab = true, "playback" }, func(s *Shell) bool { return s.preferencesOpen }, false},
		{"report", "Report a problem", func(s *Shell) { s.openReport("") }, (*Shell).reportOpen, false},
		{"soloist", "Set up Soloist", (*Shell).openSoloist, func(s *Shell) bool { return soloistSetup(s).open }, false},
		{"client id", "Set up a Client ID", (*Shell).openClientID, func(s *Shell) bool { return clientIDSetup(s).open }, true},
		{"palette", "Command palette", func(s *Shell) { s.paletteOpen = true }, func(s *Shell) bool { return s.paletteOpen }, false},
	} {
		t.Run(d.name, func(t *testing.T) {
			s, tt, _ := newTestShell(t, 1280, 800, false)
			show := func() { handled(s, tt, func() { d.open(s) }); settle(tt) }
			show()
			r, ok := tt.Find(d.label)
			if !ok || !d.isOpen(s) {
				t.Fatalf("no dialog: %q", tt.Texts())
			}
			// The top and left edges, where no control is, and the middle's
			// gaps: the presses that land on a control do what it does, so
			// only those on nothing are made.
			for _, p := range []ui.Point{{X: r.X + 4, Y: r.Y + 4}, {X: r.X + r.W/2, Y: r.Y + 4}, {X: r.X + 4, Y: r.Y + r.H/2}, {X: r.X + r.W - 6, Y: r.Y + r.H - 6}} {
				tt.ClickAt(p)
				settle(tt)
				if !d.isOpen(s) {
					t.Errorf("a press at %v in the dialog, %v, closed it", p, r)
					show()
				}
			}
			tt.ClickAt(ui.Point{X: r.X - 20, Y: r.Y + r.H/2})
			settle(tt)
			if d.isOpen(s) != d.stays {
				t.Errorf("after a press beside it, open is %v, want %v", d.isOpen(s), d.stays)
			}
		})
	}
}

// Just beside a switch is where it was found: all over a row with one, on
// the switch and off it.
func TestAPressJustBesideASwitchLeavesPreferencesOpen(t *testing.T) {
	s, tt, calls := openPrefs(t, 1280, 800)
	handled(s, tt, func() { s.prefs().tab = "playback" })
	settle(tt)
	row, ok := tt.Find("Mono audio")
	panel, _ := tt.Find("Preferences")
	if !ok {
		t.Fatal("no row")
	}
	called(calls)
	on := 0
	for y := row.Y - 8; y < row.Y+40; y += 4 {
		for x := panel.X + panel.W - 90; x < panel.X+panel.W-4; x += 4 {
			tt.ClickAt(ui.Point{X: x, Y: y})
			settle(tt)
			if !s.preferencesOpen {
				t.Fatalf("a press at %.0f,%.0f closed it", x, y)
			}
			on += len(called(calls))
		}
	}
	if on == 0 {
		t.Error("no press reached the switch, so none was just beside it")
	}
}
