//go:build linux

package librespot

import (
	"os"
	"testing"
)

// TestExtractEmbedded exercises the release path directly (Locate would
// prefer the dev-tree .so in this checkout, so the embed path needs a
// targeted test). The embedded cdylib should extract to the cache dir,
// be dlopen-able, and resolve to the same path idempotently.
//
// Requires the staged artifact at internal/librespot/embedded/
// librespot_ffi.so — the Taskfile test task copies it from
// target/release first.
func TestExtractEmbedded(t *testing.T) {
	if len(embeddedLib) == 0 {
		t.Skip("embedded cdylib not staged; run via `task test` or stage embedded/librespot_ffi.so")
	}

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
