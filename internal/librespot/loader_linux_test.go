//go:build linux

package librespot

import (
	"os"
	"path/filepath"
	"testing"
)

// plantDevTree creates <root>/librespot-ffi/target/release/<libname> and
// returns its path — the sibling-checkout shape whose silent pickup
// SIGILL'd a release build on a CPU the dev artifact wasn't built for
// (aria.fm-aib).
func plantDevTree(t *testing.T, root string) string {
	t.Helper()
	libName, err := libFileName()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "librespot-ffi", "target", "release")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	planted := filepath.Join(dir, libName)
	if err := os.WriteFile(planted, []byte("not a real cdylib"), 0o644); err != nil {
		t.Fatal(err)
	}
	return planted
}

// TestLocateIgnoresDevTreeSibling: a librespot-ffi checkout sitting next
// to (or anywhere above) the working directory must never shadow the
// shipped cdylib. Regression for aria.fm-aib.
func TestLocateIgnoresDevTreeSibling(t *testing.T) {
	root := t.TempDir()
	planted := plantDevTree(t, root)

	appDir := filepath.Join(root, "aria.fm")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(appDir)
	t.Setenv(EnvLibOverride, "")

	path, err := Locate()
	if path == planted {
		t.Fatalf("Locate returned the planted dev-tree cdylib %s — implicit dev-tree pickup must be gone", planted)
	}
	if err != nil && len(embeddedLib) > 0 {
		t.Fatalf("Locate failed with a staged embed: %v", err)
	}
}

// TestLocateEnvOverride: ARIA_LIBRESPOT_FFI is the explicit dev escape
// hatch — honored when the file exists, a hard error (not a silent
// fallback) when it doesn't.
func TestLocateEnvOverride(t *testing.T) {
	lib := filepath.Join(t.TempDir(), "libcustom.so")
	if err := os.WriteFile(lib, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv(EnvLibOverride, lib)
	path, err := Locate()
	if err != nil {
		t.Fatalf("Locate with valid override: %v", err)
	}
	if path != lib {
		t.Fatalf("Locate = %s, want override %s", path, lib)
	}

	t.Setenv(EnvLibOverride, filepath.Join(t.TempDir(), "missing.so"))
	if _, err := Locate(); err == nil {
		t.Fatal("Locate with a missing override path must fail loud, not fall back")
	}
}

// TestExtractEmbedded exercises the release path directly. The embedded
// cdylib should extract to the cache dir, be dlopen-able, and resolve to
// the same path idempotently.
//
// Requires the staged artifact at internal/librespot/embedded/
// librespot_ffi.so — the Taskfile test task copies it from
// target/release first.
func TestExtractEmbedded(t *testing.T) {
	if len(embeddedLib) == 0 {
		t.Skip("embedded cdylib not staged; run via `task test` or stage embedded/librespot_ffi.so")
	}

	// Measure the extract, not the machine's leftovers. extractEmbedded
	// resolves its destination through os.UserCacheDir(), which reads
	// $XDG_CACHE_HOME; without this the test finds the .so a previous run
	// left in the developer's real ~/.cache, takes the "already extracted"
	// early return, and never runs the write/chmod/rename it exists to
	// cover. A fresh dir makes the first call cold and the second warm, so
	// one run exercises both halves on every machine. That difference was
	// worth 3.1 points of this package's coverage and it is what made the
	// 9.8 floor unmeetable on any machine that had run the suite before
	// (aria.fm-6ty4).
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	path, err := extractEmbedded()
	if err != nil {
		t.Fatalf("extractEmbedded: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("extracted cdylib missing at %s: %v", path, err)
	}

	h, err := dlopen(path)
	if err != nil {
		t.Fatalf("dlopen %s: %v", path, err)
	}
	if h == 0 {
		t.Fatal("dlopen returned null handle")
	}

	path2, err := extractEmbedded()
	if err != nil {
		t.Fatalf("second extractEmbedded: %v", err)
	}
	if path2 != path {
		t.Fatalf("extract not idempotent: %s != %s", path2, path)
	}
}
