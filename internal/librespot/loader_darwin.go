//go:build darwin

package librespot

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// quarantineAttr is the Gatekeeper quarantine xattr. dlopen of a dylib
// carrying it trips library validation — the exact failure the
// embed+extract delivery exists to avoid (aria.fm-tkl D1).
const quarantineAttr = "com.apple.quarantine"

// embeddedLib is the librespot-ffi cdylib baked into the binary at build
// time, mirroring the linux delivery (aria.fm-tkl D1). The Taskfile
// build/test tasks stage the dylib into embedded/librespot_ffi.dylib
// before `go build`; that path is .gitignored, so a darwin build requires
// the stage to run first (go:embed is a compile-time dependency — no way
// to make it optional without a build tag, which we deliberately dropped).
//
// Embed+extract is the *lower-risk* delivery on darwin, not just the
// symmetrical one: bytes written by our own process carry no
// com.apple.quarantine xattr, so dlopen of the extracted dylib sidesteps
// Gatekeeper library validation entirely. An extraResource dylib inside
// the .app would inherit the app's quarantine and become a
// signing/translocation liability.
//
//go:embed embedded/librespot_ffi.dylib
var embeddedLib []byte

// Locate resolves the cdylib: the explicit ARIA_LIBRESPOT_FFI override
// when set, otherwise the bytes embedded at build time. There is no
// implicit dev-tree search — a sibling checkout must never shadow the
// shipped lib (aria.fm-aib). For local FFI iteration, set the override
// or restage the embed via LIBRESPOT_FFI_LIB (see
// scripts/fetch-librespot-ffi.sh).
func Locate() (string, error) {
	if p, ok, err := locateOverride(); ok {
		return p, err
	}
	return extractEmbedded()
}

// extractEmbedded writes the embedded cdylib to the user cache dir under
// a content-hash filename and returns that path. dlopen needs a real
// filesystem path, so the bytes have to land on disk.
//
// The hash in the name does two jobs: a new app version drops a new file
// instead of clobbering one a running process may still have mmap'd (the
// reason embedding makes self-update tractable), and an unchanged version
// reuses the copy extracted on a prior launch.
func extractEmbedded() (string, error) {
	if len(embeddedLib) == 0 {
		return "", errors.New("librespot: embedded cdylib is empty — stage internal/librespot/embedded/librespot_ffi.dylib before building (the Taskfile build tasks do this)")
	}

	sum := sha256.Sum256(embeddedLib)
	name := "librespot_ffi-" + hex.EncodeToString(sum[:8]) + ".dylib"

	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("librespot: user cache dir: %w", err)
	}
	libDir := filepath.Join(cacheDir, "aria", "lib")
	if err := os.MkdirAll(libDir, 0o700); err != nil {
		return "", fmt.Errorf("librespot: mkdir %s: %w", libDir, err)
	}

	dst := filepath.Join(libDir, name)
	if _, err := os.Stat(dst); err == nil {
		// Already extracted; content matches by hash. But the cached copy
		// may have picked up com.apple.quarantine out-of-band (backup
		// restore, manual xattr) — never hand a quarantined path to
		// dlopen. Strip the xattr; if that fails, drop the copy and
		// re-extract below (a fresh write by our own process is clean).
		if err := unix.Removexattr(dst, quarantineAttr); err == nil || errors.Is(err, unix.ENOATTR) {
			return dst, nil
		}
		_ = os.Remove(dst)
	}

	// Stage to a temp file in the same dir, then rename. A partial write
	// from a crashed or concurrent launch must never be dlopen-able, and
	// rename within a dir is atomic on APFS.
	tmp, err := os.CreateTemp(libDir, name+".*.tmp")
	if err != nil {
		return "", fmt.Errorf("librespot: create temp: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }

	if _, err := tmp.Write(embeddedLib); err != nil {
		_ = tmp.Close()
		cleanup()
		return "", fmt.Errorf("librespot: write cdylib: %w", err)
	}
	if err := tmp.Chmod(0o700); err != nil {
		_ = tmp.Close()
		cleanup()
		return "", fmt.Errorf("librespot: chmod cdylib: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return "", fmt.Errorf("librespot: close cdylib: %w", err)
	}
	if err := os.Rename(tmpName, dst); err != nil {
		cleanup()
		return "", fmt.Errorf("librespot: rename cdylib: %w", err)
	}
	return dst, nil
}
