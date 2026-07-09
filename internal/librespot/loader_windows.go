//go:build windows

package librespot

import (
	"fmt"
	"os"
	"path/filepath"
)

// Locate resolves the cdylib on windows: librespot_ffi.dll next to the
// executable first — scripts/package-electron.sh ships the DLL beside
// aria-server.exe — then a freshly cargo-built copy in the dev tree.
// The exe-adjacent check must come first: locateDevTree walks up to the
// drive root, which is writable by other local users on a default
// windows install, so a DLL planted there must never shadow the shipped
// one (bead aria.fm-hj7).
// No go:embed here yet: librespot-ffi CI does not publish a windows
// artifact at the pinned version (bead aria.fm-hj7), so embedding would
// break every GOOS=windows build until staging exists.
func Locate() (string, error) {
	libName, err := libFileName()
	if err != nil {
		return "", err
	}
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("librespot: locate executable: %w", err)
	}
	candidate := filepath.Join(filepath.Dir(exe), libName)
	if _, err := os.Stat(candidate); err == nil {
		return candidate, nil
	}
	if p, err := locateDevTree(); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("librespot: %s not found next to the executable (%s) or in the dev tree — install it beside the app binary or build librespot-ffi in-tree", libName, candidate)
}
