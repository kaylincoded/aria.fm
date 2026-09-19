//go:build !linux

package main

import "fmt"

// The keyring inventory talks to the freedesktop Secret Service over D-Bus,
// which is the Linux backend. macOS keeps both grants in the login keychain
// and needs a different reading (`security find-generic-password` by service
// and account, without -w, prints the item's attributes and not its value) —
// C-2's run has not been scheduled there, so rather than ship a stub that
// looks like it works, these two refuse.
//
// This file exists because .gitlab-ci.yml cross-compiles for darwin, and a
// linux-only command that breaks that gate would be found by CI rather than
// by the person trying to do the run.

func runNames([]string) error {
	return fmt.Errorf("names: the keyring inventory is implemented for the freedesktop Secret Service (linux) only")
}

func runClear([]string) error {
	return fmt.Errorf("clear: implemented for the freedesktop Secret Service (linux) only")
}
