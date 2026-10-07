package secretstore

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestFallbackPersistsAcrossRestarts is the regression test for
// aria.fm-bdmd: on a host with no OS keyring (FreeBSD's default, and any
// minimal WM session), a secret written in one run must still be there in the
// next. Before the file store, such a host re-authenticated on every launch.
//
// It exercises the backend through Fallback rather than File directly,
// because the keyring-unavailable path is the thing that has to work.
func TestFallbackPersistsAcrossRestarts(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "secrets.json")

	first := NewFallback(NewFileAt(path))
	if err := first.Set(ctx, "spotify", "refresh_token", []byte("tok-abc")); err != nil {
		t.Fatalf("set: %v", err)
	}

	// A new backend, as a fresh process would build.
	second := NewFallback(NewFileAt(path))
	got, ok, err := second.Get(ctx, "spotify", "refresh_token")
	if err != nil {
		t.Fatalf("get after restart: %v", err)
	}
	if !ok {
		t.Fatal("secret missing after restart — this is the re-auth-every-launch bug")
	}
	if string(got) != "tok-abc" {
		t.Fatalf("got %q, want %q", got, "tok-abc")
	}

	// Sign-out must not leave a usable token on disk.
	if err := second.Delete(ctx, "spotify", "refresh_token"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, ok, _ := NewFallback(NewFileAt(path)).Get(ctx, "spotify", "refresh_token"); ok {
		t.Fatal("secret still present after delete")
	}
}

// TestFilePermissions pins the only protection this store has. If this test
// ever fails, refresh tokens became readable by other users on the machine.
func TestFilePermissions(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "secrets.json")

	f := NewFileAt(path)
	if err := f.Set(ctx, "spotify", "refresh_token", []byte("tok")); err != nil {
		t.Fatalf("set: %v", err)
	}

	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Fatalf("secrets file mode = %o, want 600", perm)
	}

	di, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if perm := di.Mode().Perm(); perm != 0o700 {
		t.Fatalf("secrets dir mode = %o, want 700", perm)
	}
}

// TestFileRoundTripsArbitraryBytes guards the base64 encoding: tokens are
// text today, but a backend that silently corrupts non-UTF-8 values would be
// a nasty surprise for a future provider.
func TestFileRoundTripsArbitraryBytes(t *testing.T) {
	ctx := context.Background()
	f := NewFileAt(filepath.Join(t.TempDir(), "secrets.json"))

	want := []byte{0x00, 0xff, 0xfe, '\n', '"', 0x7f}
	if err := f.Set(ctx, "p", "k", want); err != nil {
		t.Fatalf("set: %v", err)
	}
	got, ok, err := f.Get(ctx, "p", "k")
	if err != nil || !ok {
		t.Fatalf("get: ok=%v err=%v", ok, err)
	}
	if string(got) != string(want) {
		t.Fatalf("got % x, want % x", got, want)
	}
}

// TestFileMissingIsEmptyNotError: first run has no file, and that must read as
// "nothing saved" rather than an error that fails startup.
func TestFileMissingIsEmptyNotError(t *testing.T) {
	f := NewFileAt(filepath.Join(t.TempDir(), "absent.json"))
	v, ok, err := f.Get(context.Background(), "p", "k")
	if err != nil {
		t.Fatalf("get on missing file: %v", err)
	}
	if ok || v != nil {
		t.Fatalf("got (%q, %v), want (nil, false)", v, ok)
	}
}
