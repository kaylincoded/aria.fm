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
// The old dev-tree fallback is gone: it walked up to the drive root,
// which is writable by other local users on a default windows install,
// so a DLL planted there could shadow the shipped one (aria.fm-hj7),
// and a stale dev build shadowing the shipped lib SIGILLs on CPU
// mismatch (aria.fm-aib).
// No go:embed here yet: librespot-ffi CI does not publish a windows
// artifact at the pinned version (bead aria.fm-hj7), so embedding would
// break every GOOS=windows build until staging exists.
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
