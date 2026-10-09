//go:build windows

package librespot

import (
	"fmt"
	"os"
	"path/filepath"
)

// Locate resolves the cdylib on windows: the explicit ARIA_LIBRESPOT_FFI
// override when set, otherwise librespot_ffi.dll next to the executable —
// scripts/package-electron.sh ships the DLL beside aria-server.exe.
// No dev-tree fallback: the drive root is writable by other local users, so
// a planted DLL could shadow the shipped one (aria.fm-hj7, aria.fm-aib).
// No go:embed yet: librespot-ffi CI publishes no windows artifact at the
// pinned version (aria.fm-hj7).
func Locate() (string, error) {
	if p, ok, err := locateOverride(); ok {
		return p, err
	}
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
	return "", fmt.Errorf("librespot: %s not found next to the executable (%s) — install it beside the app binary, or set %s to a locally built copy", libName, candidate, EnvLibOverride)
}
