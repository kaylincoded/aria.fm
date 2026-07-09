//go:build windows

package updater

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// swapBinary applies the windows self-update dance: a running exe cannot
// be replaced in place, but it can be renamed aside, so move the live
// binary to .old and give the download its path, rolling back if the
// second rename fails. After a swap earlier in the same session the
// running image IS <exe>.old, which can be neither removed nor renamed
// over (os.Rename is MoveFileEx), so a still-present .old forces a
// unique parking name; leftovers are swept on the next swap
// (bead aria.fm-hj7).
func swapBinary(tmpName, exe string) error {
	// stale leftovers from prior updates; one backing a running image
	// stays locked and survives the sweep
	if matches, err := filepath.Glob(exe + ".old*"); err == nil {
		for _, m := range matches {
			_ = os.Remove(m)
		}
	}
	old := exe + ".old"
	if _, err := os.Stat(old); err == nil {
		old = fmt.Sprintf("%s.old-%d", exe, time.Now().UnixNano())
	}
	if err := os.Rename(exe, old); err != nil {
		return fmt.Errorf("move current binary aside: %w", err)
	}
	if err := os.Rename(tmpName, exe); err != nil {
		if rbErr := os.Rename(old, exe); rbErr != nil {
			return fmt.Errorf("swap failed (%v); rollback failed: %w", err, rbErr)
		}
		return err
	}
	return nil
}
