//go:build darwin

package librespot

import (
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/unix"
)

// quarantineAttr is the Gatekeeper quarantine xattr. dlopen of a dylib
// carrying it trips library validation — the exact failure the
// embed+extract delivery exists to avoid (aria.fm-tkl D1).
const quarantineAttr = "com.apple.quarantine"

// embeddedLib is the librespot-ffi cdylib baked into the binary at build
// time (aria.fm-tkl D1). The Taskfile stages embedded/librespot_ffi.dylib
// (.gitignored) before `go build`.
//
// Bytes written by our own process carry no com.apple.quarantine xattr, so
// dlopen of the extracted dylib sidesteps Gatekeeper library validation; a
// dylib inside the .app would inherit the app's quarantine.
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

// machoArch reports the architecture of a thin 64-bit Mach-O, spelled as a
// GOARCH, or "" for any other shape (a fat wrapper, a truncated file, not a
// Mach-O at all). It reads the header rather than asking the system, for the
// same reason scripts/fetch-librespot-ffi.sh does: the answer is a property of
// the file, and every tool that would otherwise be asked reports the host's
// view instead.
func machoArch(b []byte) string {
	const (
		machoMagic64 = 0xfeedfacf // MH_MAGIC_64, little-endian on disk
		cpuTypeX8664 = 0x01000007 // CPU_TYPE_I386 | CPU_ARCH_ABI64
		cpuTypeArm64 = 0x0100000c // CPU_TYPE_ARM  | CPU_ARCH_ABI64
	)
	if len(b) < 8 || binary.LittleEndian.Uint32(b) != machoMagic64 {
		return ""
	}
	switch binary.LittleEndian.Uint32(b[4:8]) {
	case cpuTypeX8664:
		return "amd64"
	case cpuTypeArm64:
		return "arm64"
	}
	return ""
}

// darwinArchFlag spells a GOARCH the way fetch-librespot-ffi.sh and the
// registry do, so the error below can name the command that fixes it.
func darwinArchFlag(goarch string) string {
	if goarch == "amd64" {
		return "x86_64"
	}
	return goarch
}

// assertEmbeddedArch refuses a cdylib built for the other darwin arch. The
// staging stamp is keyed on the artifact name, so a universal build leaves an
// arm64 checkout holding an x86_64 dylib that the next plain build bakes in
// (aria.fm-erpd); otherwise the symptom is an opaque dlopen error.
//
// Compared against GOARCH, not the host: the amd64 half of a universal build
// runs under Rosetta and needs the x86_64 dylib.
func assertEmbeddedArch(b []byte) error {
	got := machoArch(b)
	if got == "" || got == runtime.GOARCH {
		// "" means we cannot identify it from the header; that is the ISA
		// gate's business at stage time, not a reason to refuse here.
		return nil
	}
	return fmt.Errorf("librespot: embedded cdylib is %s but this binary is %s — "+
		"internal/librespot/embedded/librespot_ffi.dylib was staged for the wrong arch "+
		"(a mac universal build stages both); restage with "+
		"`scripts/fetch-librespot-ffi.sh darwin %s` and rebuild",
		got, runtime.GOARCH, darwinArchFlag(runtime.GOARCH))
}

// extractEmbedded writes the embedded cdylib to the user cache dir under a
// content-hash filename and returns that path (dlopen needs a real file). The
// hash means a new version never clobbers a file a running process may have
// mmap'd, and an unchanged version reuses the prior launch's copy once its
// bytes are checked.
func extractEmbedded() (string, error) {
	if len(embeddedLib) == 0 {
		return "", errors.New("librespot: embedded cdylib is empty — stage internal/librespot/embedded/librespot_ffi.dylib before building (the Taskfile build tasks do this)")
	}
	if err := assertEmbeddedArch(embeddedLib); err != nil {
		return "", err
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
	if cachedCopyMatches(dst, embeddedLib) {
		// Already extracted, and still the same bytes. But the cached copy
		// may have picked up com.apple.quarantine out-of-band (backup
		// restore, manual xattr) — never hand a quarantined path to
		// dlopen. Strip the xattr; if that fails, drop the copy and
		// re-extract below (a fresh write by our own process is clean).
		if err := unix.Removexattr(dst, quarantineAttr); err == nil || errors.Is(err, unix.ENOATTR) {
			return dst, nil
		}
		_ = os.Remove(dst)
	}
	// Missing, changed since it was written, or quarantined and couldn't be
	// cleaned: extract again. The rename below replaces a changed copy.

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
