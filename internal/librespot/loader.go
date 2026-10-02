// Package librespot is Aria's purego-based wrapper around the
// librespot-ffi cdylib. It loads the .so/.dylib/.dll at runtime — Aria
// never link-depends on the Rust crate, so `go build` stays clean and
// CGO_ENABLED=0 works.
//
// Responsibilities split across files:
//
//	loader.go                — shared helpers (platform lib name, the
//	                           ARIA_LIBRESPOT_FFI override)
//	loader_dlopen_unix.go    — dlopen via purego.Dlopen (linux/darwin)
//	loader_dlopen_windows.go — LoadLibraryEx handle for purego (windows)
//	loader_linux.go          — Locate(): override, else extract the cdylib
//	                           embedded into the binary at build time
//	loader_darwin.go         — Locate(): same embed+extract shape as linux
//	                           (aria.fm-tkl)
//	loader_windows.go        — Locate(): override, else .dll next to the
//	                           executable (no embed yet)
//	loader_other.go          — Locate(): override only (everything else)
//	bindings.go              — purego.RegisterLibFunc declarations of the ABI
//	session.go               — the Go-facing API (Init, RegisterEventHandler)
//
// On linux and darwin the cdylib is go:embed'd into the binary so a
// release ships as a single self-contained file. The only way to load
// anything else is the explicit ARIA_LIBRESPOT_FFI override — an
// implicit dev-tree search used to exist and silently shadowed the
// shipped lib from any source checkout (aria.fm-aib). Because go:embed
// is a compile-time dependency, those builds require the platform
// artifact in internal/librespot/embedded/ (librespot_ffi.so /
// librespot_ffi.dylib) to be staged first — the Taskfile build/test
// tasks fetch the pinned artifact automatically
// (scripts/fetch-librespot-ffi.sh).
package librespot

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
)

// libBaseName is the base of the artifact Rust produces:
// lib<name>.{so,dylib} on linux/darwin, <name>.dll (no lib prefix) on
// windows.
const libBaseName = "librespot_ffi"

// EnvLibOverride names the explicit runtime override for the cdylib path.
// When set, Locate loads that exact file and nothing else — a set-but-
// unreadable path is a hard error, never a silent fallback.
//
// This replaced an implicit cwd-upward search for a sibling
// librespot-ffi/target/release build: a stale dev cdylib there silently
// shadowed the shipped lib for anyone launching from a source tree, and
// SIGILL'd on CPUs the dev artifact wasn't compiled for (aria.fm-aib).
// Rust-side iteration either sets this variable or restages the embed
// via `task librespot:stage` (LIBRESPOT_FFI_LIB).
const EnvLibOverride = "ARIA_LIBRESPOT_FFI"

// locateOverride resolves EnvLibOverride. ok reports whether the
// variable was set; when it is, the returned path/error are final and
// the caller must not fall back.
func locateOverride() (path string, ok bool, err error) {
	p := os.Getenv(EnvLibOverride)
	if p == "" {
		return "", false, nil
	}
	if _, err := os.Stat(p); err != nil {
		return "", true, fmt.Errorf("librespot: %s: %w", EnvLibOverride, err)
	}
	log.Printf("librespot: using cdylib override %s=%s", EnvLibOverride, p)
	return p, true, nil
}

// ErrUnsupportedPlatform is returned on any OS without a cdylib mapping.
var ErrUnsupportedPlatform = errors.New("librespot: no cdylib support for this platform")

// libFileName returns the platform cdylib filename (lib<name>.so on
// linux, lib<name>.dylib on darwin, <name>.dll on windows — no lib
// prefix), or an error on unsupported OS.
func libFileName() (string, error) {
	switch runtime.GOOS {
	case "linux":
		return "lib" + libBaseName + ".so", nil
	case "darwin":
		return "lib" + libBaseName + ".dylib", nil
	case "windows":
		return libBaseName + ".dll", nil
	default:
		return "", fmt.Errorf("%w: GOOS=%s", ErrUnsupportedPlatform, runtime.GOOS)
	}
}

// cachedCopyMatches reports whether path holds exactly want. An extracted
// cdylib's content-hash filename says what the file was written as, not what
// it holds now, so a cached copy is reused only after reading it back
// (aria.fm-32re). The read costs a few milliseconds at startup.
func cachedCopyMatches(path string, want []byte) bool {
	got, err := os.ReadFile(path)
	return err == nil && bytes.Equal(got, want)
}
