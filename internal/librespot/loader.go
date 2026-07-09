// Package librespot is Aria's purego-based wrapper around the
// librespot-ffi cdylib. It loads the .so/.dylib/.dll at runtime — Aria
// never link-depends on the Rust crate, so `go build` stays clean and
// CGO_ENABLED=0 works.
//
// Responsibilities split across files:
//
//	loader.go                — shared helpers (platform lib name, dev-tree search)
//	loader_dlopen_unix.go    — dlopen via purego.Dlopen (linux/darwin)
//	loader_dlopen_windows.go — LoadLibraryEx handle for purego (windows)
//	loader_linux.go          — Locate(): prefer the dev-tree .so, else extract the
//	                           cdylib embedded into the binary at build time
//	loader_windows.go        — Locate(): .dll next to the executable,
//	                           else the dev tree (no embed yet)
//	loader_other.go          — Locate(): dev-tree search only (darwin etc.)
//	bindings.go              — purego.RegisterLibFunc declarations of the ABI
//	session.go               — the Go-facing API (Init, RegisterEventHandler)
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
)

// libBaseName is the base of the artifact Rust produces:
// lib<name>.{so,dylib} on linux/darwin, <name>.dll (no lib prefix) on
// windows.
const libBaseName = "librespot_ffi"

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
