package window

import "testing"

// A write that lands while no window is current, as win.Update runs one
// when its window is not connected (on the way out, a backend reply that
// arrives as the window closes), still runs housekeep. housekeep must not
// need the window then: ui.Current panicked there and took the app down
// (aria.fm-gt8g.30).
func TestHousekeepOutsideTheWindowDoesNotPanic(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	settle(tt)
	s.pendingPlayURI = "spotify:track:pending"
	s.pendingClipboard = "copied"
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("a write outside the window panicked: %v", r)
		}
	}()
	s.touch()
}
