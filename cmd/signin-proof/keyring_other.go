//go:build !linux

package main

import "fmt"

// The keyring inventory uses the freedesktop Secret Service (Linux only).
// macOS would need `security find-generic-password` without -w, which prints
// attributes but not the value; until then these refuse. This file keeps the
// darwin cross-compile in .gitlab-ci.yml building.

func runNames([]string) error {
	return fmt.Errorf("names: the keyring inventory is implemented for the freedesktop Secret Service (linux) only")
}

func runClear([]string) error {
	return fmt.Errorf("clear: implemented for the freedesktop Secret Service (linux) only")
}
