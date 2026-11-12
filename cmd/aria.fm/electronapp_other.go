//go:build !windows

package main

// systemElectronPeer is Windows' (electronapp_windows.go). Elsewhere an
// Electron aria.fm that is still running is found by its SingletonLock
// (electronRunning) and only the profile sweep waits for it.
func systemElectronPeer() electronPeer { return nil }
