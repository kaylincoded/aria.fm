//go:build darwin

package main

import "runtime"

// Pin the main goroutine to the process's main OS thread for the whole run.
// macOS delivers MPRemoteCommandCenter events and honours TransformProcessType
// only on the main thread, and RunNowPlaying pumps its CFRunLoop there
// (bead aria.fm-npm). LockOSThread in init keeps main() from migrating off it.
func init() { runtime.LockOSThread() }
