//go:build darwin

package librespot

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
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
// shipped cdylib. Regression for aria.fm-aib, ported to darwin
// (aria.fm-tkl).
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
	lib := filepath.Join(t.TempDir(), "libcustom.dylib")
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

	t.Setenv(EnvLibOverride, filepath.Join(t.TempDir(), "missing.dylib"))
	if _, err := Locate(); err == nil {
		t.Fatal("Locate with a missing override path must fail loud, not fall back")
	}
}

// TestExtractEmbedded exercises the release path directly. The embedded
// cdylib should extract to the cache dir, be dlopen-able, and resolve to
// the same path idempotently.
//
// Requires the staged artifact at internal/librespot/embedded/
// librespot_ffi.dylib — until the registry publishes darwin artifacts
// (aria.fm-tkl), stage a local build via
// LIBRESPOT_FFI_LIB=<dylib> scripts/fetch-librespot-ffi.sh darwin
// (scripts/vm-mac-test.sh does this before running the tests).
func TestExtractEmbedded(t *testing.T) {
	if len(embeddedLib) == 0 {
		t.Skip("embedded cdylib not staged; run LIBRESPOT_FFI_LIB=<dylib> scripts/fetch-librespot-ffi.sh darwin first")
	}

	// Same reason as the linux twin (aria.fm-6ty4): os.UserCacheDir() is
	// $HOME/Library/Caches here, so an unisolated run reuses whatever a
	// previous run extracted and measures the early return instead of the
	// extract. A fresh HOME makes the first call cold and the second warm.
	t.Setenv("HOME", t.TempDir())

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

// TestExtractEmbeddedNoQuarantineXattr pins the property that makes
// embed+extract the safe delivery on darwin (aria.fm-tkl D1): the path
// extractEmbedded hands to dlopen never carries com.apple.quarantine, so
// Gatekeeper library validation is never in play. A plain go test process
// cannot itself produce the xattr, so the meaty half simulates it with an
// explicit Setxattr (the D9 `xattr -w` simulation): a cached copy that
// picked up quarantine out-of-band must come back clean, not be trusted.
func TestExtractEmbeddedNoQuarantineXattr(t *testing.T) {
	if len(embeddedLib) == 0 {
		t.Skip("embedded cdylib not staged; run LIBRESPOT_FFI_LIB=<dylib> scripts/fetch-librespot-ffi.sh darwin first")
	}

	// Isolated for the same reason, and for one more: this test plants a
	// quarantine xattr on the cached copy. Against the real cache that
	// leaves a flagged .so behind for the next run of the app.
	t.Setenv("HOME", t.TempDir())

	assertClean := func(path string) {
		t.Helper()
		sz, err := unix.Getxattr(path, quarantineAttr, nil)
		if err == nil {
			t.Fatalf("extracted cdylib %s carries %s (%d bytes) — Gatekeeper will block dlopen of it", path, quarantineAttr, sz)
		}
		if !errors.Is(err, unix.ENOATTR) {
			t.Fatalf("getxattr %s: %v", path, err)
		}
	}

	path, err := extractEmbedded()
	if err != nil {
		t.Fatalf("extractEmbedded: %v", err)
	}
	assertClean(path)

	// Quarantine the cached copy the way a download would be flagged
	// (qtn flags;timestamp;agent;) and prove the probe sees it — the
	// positive control that keeps this test falsifiable.
	if err := unix.Setxattr(path, quarantineAttr, []byte("0083;00000000;test;"), 0); err != nil {
		t.Fatalf("setxattr %s: %v", path, err)
	}
	if _, err := unix.Getxattr(path, quarantineAttr, nil); err != nil {
		t.Fatalf("planted quarantine xattr did not stick on %s: %v", path, err)
	}

	path2, err := extractEmbedded()
	if err != nil {
		t.Fatalf("extractEmbedded over quarantined cache: %v", err)
	}
	if path2 != path {
		t.Fatalf("extract over quarantined cache moved: %s != %s", path2, path)
	}
	assertClean(path2)
}
