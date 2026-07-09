//go:build windows

package settings

import (
	"os"
	"time"
)

// renameFile retries briefly: antivirus or the search indexer can hold
// settings.json for a moment, failing MoveFileEx with a sharing violation.
func renameFile(oldpath, newpath string) error {
	var err error
	for range 5 {
		if err = os.Rename(oldpath, newpath); err == nil {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return err
}
