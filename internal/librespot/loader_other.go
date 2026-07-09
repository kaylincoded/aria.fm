//go:build !linux && !windows

package librespot

// Locate resolves the cdylib from the dev tree. Embedding is linux-only
// for now (the release target); other platforms (darwin in phase 1) load
// the freshly cargo-built artifact from librespot-ffi/target/release.
func Locate() (string, error) {
	return locateDevTree()
}
