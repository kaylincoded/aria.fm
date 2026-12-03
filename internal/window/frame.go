package window

// beginFrame is what the data layer does at the top of every view built,
// before anything draws.
func (s *Shell) beginFrame() {
	// The count of views built: what tells an asker that is still asking
	// from one that has just mounted (load.go, libset.go, artretry.go).
	s.frame++
	// The artwork cache lets go of what has left the window (art.go).
	s.art.begin(s.frame)
	// A session that has ended takes its state with it (session.go).
	s.watchSession()
	// The Library is in view while it is the page in front, whether or not
	// anything builds it this frame (libraryShown).
	if s.nav.current().kind != "library" {
		s.songs.visible = false
	}
}
