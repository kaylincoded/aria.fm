//go:build !windows

package librespot

import (
	"fmt"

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
