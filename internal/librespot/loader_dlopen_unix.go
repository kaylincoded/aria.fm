//go:build !windows

package librespot

import (
	"bytes"
	"fmt"
	"os"

	"github.com/ebitengine/purego"
)

// dlopen wraps purego.Dlopen with friendlier errors. RTLD_NOW so we
// surface missing-symbol issues immediately, not on first call.
func dlopen(path string) (uintptr, error) {
	h, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return 0, fmt.Errorf("librespot: dlopen %s: %w", path, err)
	}
	return h, nil
}

// cachedCopyMatches reports whether path holds exactly want. An extracted
// cdylib's content-hash filename says what the file was written as, not what
// it holds now, so a cached copy is reused only after reading it back
// (aria.fm-32re). The read costs a few milliseconds at startup.
func cachedCopyMatches(path string, want []byte) bool {
	got, err := os.ReadFile(path)
	return err == nil && bytes.Equal(got, want)
}
