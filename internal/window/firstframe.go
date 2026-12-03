package window

// liveShell is the shell main makes the window on: newShell, already
// knowing who is there and the version. Both are reads of memory in the
// backend, where everything else about the account waits for loadLive, and
// loadLive answers only after GetCacheStats has walked the cache
// directories: left to it, a signed-in listener's first frames were the
// sign-in stage with a live button (aria.fm-i24e.19.34). App.tsx seeds the
// same from aria.wasSignedIn.
func liveShell(b Backend, update func(func())) *Shell {
	s := newShell(b, update)
	s.acct.signedIn, s.acct.version = b.IsSignedIn(), b.GetVersion()
	return s
}
