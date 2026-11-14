//go:build windows

package updater

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// applyViaInstaller downloads the release's NSIS installer to the temp
// dir and launches it. ShellExecute (not CreateProcess) so the
// installer's manifest-requested UAC elevation happens — the perMachine
// install under Program Files needs it; exec.Command would fail with
// ERROR_ELEVATION_REQUIRED. The installer prompts to close the running
// app and reinstalls in place, so there is nothing to swap here.
func applyViaInstaller(ctx context.Context, url string) (string, error) {
	path, err := downloadVerified(ctx, url, os.TempDir(), "aria-fm-setup-*.exe")
	if err != nil {
		return "", err
	}

	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("updater: installer path: %w", err)
	}
	cwd, _ := windows.UTF16PtrFromString(filepath.Dir(path))
	if err := windows.ShellExecute(0, verb, file, nil, cwd, windows.SW_SHOWNORMAL); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("updater: launch installer: %w", err)
	}
	return path, nil
}

// swapBinary is unreachable on windows — updates go through the
// installer above — but DownloadAndApply's unix path references it, so
// the symbol must exist to compile.
func swapBinary(_, _ string) error {
	return fmt.Errorf("updater: binary swap is not used on windows")
}
