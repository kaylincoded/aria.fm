//go:build !windows

package updater

import (
	"context"
	"errors"
	"os"
)

// swapBinary renames the downloaded binary over the running executable.
// Safe here: the kernel keeps the old inode open for the live process.
func swapBinary(tmpName, exe string) error {
	return os.Rename(tmpName, exe)
}

// applyViaInstaller is the windows flow; unreachable here (the GOOS
// guard in DownloadAndApply), present only to keep the build honest.
func applyViaInstaller(context.Context, string) (string, error) {
	return "", errors.New("updater: installer flow is windows-only")
}
