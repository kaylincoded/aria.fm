//go:build !linux

package platform

import "testing"

// leakDescriptor is Linux's (relaunch_linux_test.go).
func leakDescriptor(*testing.T) {}
