package app

import "testing"

// MPRIS Raise and Quit reach the window the host connected. Both were
// empty functions from when the Electron shell owned the window; the
// process owns it now (aria.fm-i24e.19.51).
func TestMPRISRaiseAndQuitReachTheWindow(t *testing.T) {
	a := New(nil, nil, nil, nil, nil, "", nil)
	// A host with no window (the perf harness) offers neither.
	if cbs := a.mprisCallbacks(); cbs.Raise != nil || cbs.Quit != nil {
		t.Errorf("with no window connected, Raise is %v and Quit %v; want neither offered", cbs.Raise != nil, cbs.Quit != nil)
	}
	raised, quit := 0, 0
	ConnectWindow(a, func() { raised++ }, func() { quit++ })
	cbs := a.mprisCallbacks()
	if cbs.Raise == nil || cbs.Quit == nil {
		t.Fatal("a connected window isn't offered to MPRIS")
	}
	cbs.Raise()
	if raised != 1 || quit != 0 {
		t.Errorf("Raise: raised %d, quit %d", raised, quit)
	}
	cbs.Quit()
	if raised != 1 || quit != 1 {
		t.Errorf("Quit: raised %d, quit %d", raised, quit)
	}
}
