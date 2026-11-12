//go:build !unix

package main

// quitOnHangup is the Unix systems' (hangup_unix.go): Windows has no SIGHUP,
// and an app built for its GUI subsystem has no console to lose.
func quitOnHangup(func()) {}
