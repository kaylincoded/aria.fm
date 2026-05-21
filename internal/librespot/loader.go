// Package librespot is Aria's purego-based wrapper around the
// librespot-ffi cdylib. It loads the .so/.dylib at runtime — Aria never
// link-depends on the Rust crate, so `go build` stays clean and
// CGO_ENABLED=0 works.
//
// Three responsibilities split across files:
//
//   loader.go    — locate + dlopen the cdylib
//   bindings.go  — purego.RegisterLibFunc declarations of the ABI
//   session.go   — the Go-facing API (Init, RegisterEventHandler, ...)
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

// Locate searches for the cdylib in the dev tree relative to the current
// working directory. Walks up to the repo root, then checks
// librespot-ffi/target/release/<libname>. Returns the resolved absolute
// path or an error explaining which locations were searched.
//
// Production packaging (embed + extract-to-temp) is a separate concern —
// not yet implemented because Aria isn't shipping installable artifacts
// at M0.
func Locate() (string, error) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return "", fmt.Errorf("%w: GOOS=%s", ErrUnsupportedPlatform, runtime.GOOS)
	}

	libName := "lib" + libBaseName
	switch runtime.GOOS {
	case "linux":
		libName += ".so"
	case "darwin":
		libName += ".dylib"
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

	return "", fmt.Errorf("librespot: cdylib not found. Searched: %v. Run `cargo build --release` in librespot-ffi/", tried)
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
