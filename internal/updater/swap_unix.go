//go:build !windows

package updater

import "os"

// swapBinary renames the downloaded binary over the running executable.
// Safe here: the kernel keeps the old inode open for the live process.
func swapBinary(tmpName, exe string) error {
	return os.Rename(tmpName, exe)
}
