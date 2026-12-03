package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The log rotates at open, one .1 generation, as the old 0.8.x sidecar-log
// and aria-server's logging_windows did (aria.fm-zj0k): on disk it caps at about
// twice the threshold.
func TestOpenLogRotatesAtOpen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, LogName)
	if err := os.WriteFile(path, []byte(strings.Repeat("x", 11)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".1", []byte("older"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := openLog(dir, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("fresh\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "fresh\n" {
		t.Errorf("log holds %q", got)
	}
	if got, _ := os.ReadFile(path + ".1"); string(got) != strings.Repeat("x", 11) {
		t.Errorf(".1 holds %q", got)
	}
}

func TestOpenLogAppendsUnderTheThreshold(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, LogName)
	if err := os.WriteFile(path, []byte("before\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := openLog(dir, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("after\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "before\nafter\n" {
		t.Errorf("log holds %q", got)
	}
	if _, err := os.Stat(path + ".1"); err == nil {
		t.Error("rotated under the threshold")
	}
}
