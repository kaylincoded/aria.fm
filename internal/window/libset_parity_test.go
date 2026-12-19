package window

import "testing"

// lib/librarySet.test.ts (aria.fm-cb0f.8).
//
// N/A: "logs a throwing listener and still notifies the rest". There are no
// listeners here: every reader asks isSaved as it draws, and rev is what a
// redraw keys on, so no reader can stand between a change and the rest.
// The observable intent, that one setSaved reaches every reader, is below.

// librarySet listeners (intent): a change reaches every reader
func TestLibrarySetChangeReachesEveryReader(t *testing.T) {
	s := &Shell{lib: newLibrarySet()}
	rev := s.lib.rev
	s.setSaved(libTrack, "t1", true)
	retouch(s)
	if s.lib.rev == rev {
		t.Error("setSaved didn't announce the change")
	}
	for range 2 {
		if saved, known := s.isSaved(libTrack, "t1"); !saved || !known {
			t.Errorf("a reader sees saved %v, known %v", saved, known)
		}
	}
}
