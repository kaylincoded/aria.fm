//go:build linux || darwin

package librespot

import (
	"bytes"
	"os"
)

// cachedCopyMatches reports whether path holds exactly want. An extracted
// cdylib's content-hash filename says what the file was written as, not what
// it holds now, so a cached copy is reused only after reading it back
// (aria.fm-32re). The read costs a few milliseconds at startup.
func cachedCopyMatches(path string, want []byte) bool {
	got, err := os.ReadFile(path)
	return err == nil && bytes.Equal(got, want)
}
