//go:build !linux && !windows && !darwin

package librespot

import "fmt"

// Locate resolves the cdylib via the explicit ARIA_LIBRESPOT_FFI
// override only. Embedding covers the release targets (linux and darwin
// — aria.fm-tkl); any other platform is dev-only and must point the
// override at a locally built artifact — the old implicit dev-tree
// search is gone (aria.fm-aib).
func Locate() (string, error) {
	if p, ok, err := locateOverride(); ok {
		return p, err
	}
	libName, _ := libFileName()
	return "", fmt.Errorf("librespot: no embedded cdylib on this platform — set %s to a locally built %s", EnvLibOverride, libName)
}
