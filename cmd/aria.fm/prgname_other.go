//go:build !linux

package main

// setProgramName is Linux's (prgname_linux.go): the window's identity comes
// from the bundle on macOS and the executable on Windows.
func setProgramName(string) {}
