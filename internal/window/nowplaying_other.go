//go:build !darwin

package window

// systemNowPlaying is nil off macOS: Linux publishes MPRIS itself
// (internal/mpris), which MyGo's module would publish a second time, and
// Windows' media controls were never wired (README, "Deferred").
func systemNowPlaying() mediaModule { return nil }
