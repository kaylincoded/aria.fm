package window

// liveShell is the shell main makes the window on: newShell, already
// knowing who is there, the version and the Library's tabs. All are reads of memory in the
// backend, where everything else about the account waits for loadLive, and
// loadLive answers only after GetCacheStats has walked the cache
// directories: left to it, a signed-in listener's first frames were the
// sign-in stage with a live button (aria.fm-i24e.19.34). App.tsx seeds the
// same from aria.wasSignedIn.
func liveShell(b Backend, update func(func())) *Shell {
	s := newShell(b, update)
	s.acct.signedIn, s.acct.version = b.IsSignedIn(), b.GetVersion()
	// The Library's switched-off tabs, or they would show until the
	// settings had been read beside the main thread (aria.fm-f0mj).
	*featureState(s, "library-tabs", func() *libTabPrefs { return &libTabPrefs{} }) =
		libTabPrefs{off: b.GetSettings().UI.HiddenLibraryTabs, set: true}
	return s
}
