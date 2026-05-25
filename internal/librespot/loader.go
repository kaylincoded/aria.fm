// Package librespot is Aria's purego-based wrapper around the
// librespot-ffi cdylib. It loads the .so/.dylib at runtime — Aria never
// link-depends on the Rust crate, so `go build` stays clean and
// CGO_ENABLED=0 works.
//
// Responsibilities split across files:
//
//	loader.go        — shared helpers (platform name, dev-tree search, dlopen)
//	loader_linux.go  — Locate(): prefer the dev-tree .so, else extract the
//	                   cdylib embedded into the binary at build time
//	loader_other.go  — Locate(): dev-tree search only (no embed on darwin yet)
//	bindings.go      — purego.RegisterLibFunc declarations of the ABI
//	session.go       — the Go-facing API (Init, RegisterEventHandler)
//
// On linux the cdylib is go:embed'd into the binary so a release ships
// as a single self-contained file; at runtime a freshly cargo-built
// copy in librespot-ffi/target/release is preferred when present (so
// `wails3 dev` picks up Rust changes without rebuilding the Go binary's
// embed), falling back to the embedded bytes for installed releases.
// Because go:embed is a compile-time dependency, a linux build requires
// internal/librespot/embedded/librespot_ffi.so to be staged first — the
// Taskfile build/test tasks copy it from target/release automatically.
package librespot

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ebitengine/purego"
)

// libBaseName is the prefix of the artifact Rust produces. On Linux/macOS
// it's `lib<name>.{so,dylib}`. We never ship on Windows at this milestone
// (see memory purego-callback-support-... — purego callbacks are
// Linux/macOS only).
const libBaseName = "librespot_ffi"

// ErrUnsupportedPlatform is returned on Windows or any other OS we
// haven't certified path C against.
var ErrUnsupportedPlatform = errors.New("librespot: path C only supports linux + darwin in phase 1")

// libFileName returns the platform cdylib filename (lib<name>.so on
// linux, lib<name>.dylib on darwin), or an error on unsupported OS.
func libFileName() (string, error) {
	switch runtime.GOOS {
	case "linux":
		return "lib" + libBaseName + ".so", nil
	case "darwin":
		return "lib" + libBaseName + ".dylib", nil
	default:
		return "", fmt.Errorf("%w: GOOS=%s", ErrUnsupportedPlatform, runtime.GOOS)
	}
}

// locateDevTree searches the dev tree for a freshly cargo-built cdylib:
// walks up from the working directory to the repo root checking
// librespot-ffi/target/release/<libname>. Returns the resolved path or
// an error listing where it looked.
func locateDevTree() (string, error) {
	libName, err := libFileName()
	if err != nil {
		return "", err
	}

	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("librespot: getwd: %w", err)
	}

	tried := []string{}
	dir := cwd
	for {
		candidate := filepath.Join(dir, "librespot-ffi", "target", "release", libName)
		tried = append(tried, candidate)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return "", fmt.Errorf("librespot: cdylib not found in dev tree. Searched: %v", tried)
}

// dlopen wraps purego.Dlopen with friendlier errors. RTLD_NOW so we
// surface missing-symbol issues immediately, not on first call.
func dlopen(path string) (uintptr, error) {
	h, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return 0, fmt.Errorf("librespot: dlopen %s: %w", path, err)
	}
	return h, nil
}
