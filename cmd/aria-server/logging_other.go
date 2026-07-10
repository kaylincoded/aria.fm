//go:build !windows

package main

// setupLogging is a no-op off windows: the sidecar's stderr flows to the
// terminal in dev and to the systemd user journal for desktop launches,
// and journald owns rotation/caps. See logging_windows.go for why
// windows needs more.
func setupLogging() {}
