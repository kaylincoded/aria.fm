//go:build !darwin

package updater

import (
	"context"
	"fmt"
)

// applyBundle exists only on darwin (see apply_darwin.go). This stub keeps
// DownloadAndApply compiling everywhere without a build tag around its body;
// the runtime.GOOS check there means it is never reached.
func applyBundle(context.Context, string) (string, error) {
	return "", fmt.Errorf("updater: bundle updates are macOS-only")
}
