//go:build darwin

package librespot

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

// machoHeader builds the first 8 bytes of a thin 64-bit Mach-O with the given
// cputype, which is all machoArch reads.
func machoHeader(cpuType uint32) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint32(b[0:4], 0xfeedfacf)
	binary.LittleEndian.PutUint32(b[4:8], cpuType)
	return b
}

// TestMachoArch pins the header parser itself, in both directions. Without
// this the arch assertion below could be green because machoArch answers ""
// for everything — the vacuous-gate failure mode that cost the ISA check its
// teeth on ARM once already (see the fetch script's check_isa notes).
func TestMachoArch(t *testing.T) {
	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"arm64", machoHeader(0x0100000c), "arm64"},
		{"x86_64", machoHeader(0x01000007), "amd64"},
		{"32-bit macho", append([]byte{0xce, 0xfa, 0xed, 0xfe}, machoHeader(0x00000007)[4:]...), ""},
		{"fat wrapper", []byte{0xca, 0xfe, 0xba, 0xbe, 0x00, 0x00, 0x00, 0x02}, ""},
		{"elf", []byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0}, ""},
		{"truncated", []byte{0xcf, 0xfa, 0xed}, ""},
		{"empty", nil, ""},
	}
	for _, tc := range cases {
		if got := machoArch(tc.in); got != tc.want {
			t.Errorf("machoArch(%s) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestAssertEmbeddedArchRejectsForeignArch: the diagnosis path. A cdylib for
// the other darwin arch must be refused by name, with the restage command,
// rather than handed to dlopen to fail as "incompatible architecture"
// (aria.fm-erpd).
func TestAssertEmbeddedArchRejectsForeignArch(t *testing.T) {
	foreign := map[string]uint32{"arm64": 0x01000007, "amd64": 0x0100000c}[runtime.GOARCH]
	if foreign == 0 {
		t.Skipf("no foreign darwin arch defined for GOARCH=%s", runtime.GOARCH)
	}

	err := assertEmbeddedArch(machoHeader(foreign))
	if err == nil {
		t.Fatal("assertEmbeddedArch accepted a cdylib built for the other darwin arch")
	}
	// The message has to carry the fix; a bare mismatch is what dlopen
	// already says, and it is what sent this bug to a bead.
	if !strings.Contains(err.Error(), "fetch-librespot-ffi.sh darwin") {
		t.Errorf("error does not name the restage command: %v", err)
	}

	// Positive control: the matching arch, and an unidentifiable blob (whose
	// arch is check_isa's business at stage time), must both pass.
	if err := assertEmbeddedArch(machoHeader(map[string]uint32{"arm64": 0x0100000c, "amd64": 0x01000007}[runtime.GOARCH])); err != nil {
		t.Errorf("assertEmbeddedArch rejected this binary's own arch: %v", err)
	}
	if err := assertEmbeddedArch([]byte("not a mach-o")); err != nil {
		t.Errorf("assertEmbeddedArch rejected an unidentifiable blob: %v", err)
	}
}

// TestEmbeddedCdylibMatchesGOARCH is the one that goes red on a checkout a mac
// universal build walked away from: it stages arm64 then x86_64 into the one
// shared embed path, so an Apple-silicon tree is left holding x86_64 while the
// stamp agrees with it and `go test` never restages (aria.fm-erpd).
//
// Separate from TestExtractEmbedded, which also fails there but only at
// dlopen, naming neither the staging step nor the command that fixes it.
func TestEmbeddedCdylibMatchesGOARCH(t *testing.T) {
	if len(embeddedLib) == 0 {
		t.Skip("embedded cdylib not staged; run scripts/fetch-librespot-ffi.sh darwin first")
	}
	got := machoArch(embeddedLib)
	if got == "" {
		t.Fatalf("embedded cdylib is not a thin 64-bit Mach-O — restage it with `scripts/fetch-librespot-ffi.sh darwin %s`", darwinArchFlag(runtime.GOARCH))
	}
	if got != runtime.GOARCH {
		t.Fatalf("embedded cdylib is %s but this binary is %s — restage with `scripts/fetch-librespot-ffi.sh darwin %s` (a mac universal build leaves the other arch staged)", got, runtime.GOARCH, darwinArchFlag(runtime.GOARCH))
	}
}

// TestExtractEmbeddedReplacesChangedCopy: a cached copy whose bytes no longer
// match the embedded cdylib must be replaced, never handed to dlopen. The
// content hash in the filename says what the file was written as, not what
// it holds now (aria.fm-32re). The linux twin covers the other loader.
func TestExtractEmbeddedReplacesChangedCopy(t *testing.T) {
	if len(embeddedLib) == 0 {
		t.Skip("embedded cdylib not staged; run via `task test`")
	}
	t.Setenv("HOME", t.TempDir())

	path, err := extractEmbedded()
	if err != nil {
		t.Fatalf("extractEmbedded: %v", err)
	}

	tamper := map[string]func(t *testing.T){
		"one byte changed in place": func(t *testing.T) {
			f, err := os.OpenFile(path, os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.WriteAt([]byte{embeddedLib[4096] ^ 0xff}, 4096); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
		},
		"truncated": func(t *testing.T) {
			if err := os.Truncate(path, int64(len(embeddedLib)/2)); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, change := range tamper {
		t.Run(name, func(t *testing.T) {
			change(t)
			got, err := extractEmbedded()
			if err != nil {
				t.Fatalf("extractEmbedded after the copy changed: %v", err)
			}
			if got != path {
				t.Fatalf("path changed: %s != %s", got, path)
			}
			onDisk, err := os.ReadFile(got)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(onDisk, embeddedLib) {
				t.Fatalf("the changed copy at %s was reused, not replaced", got)
			}
		})
	}
}
