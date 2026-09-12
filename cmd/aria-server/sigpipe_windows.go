package main

// ignoreSIGPIPE is a no-op on windows: there are no POSIX signals to disarm,
// and a broken pipe there is already an error return. See sigpipe_unix.go.
func ignoreSIGPIPE() {}
