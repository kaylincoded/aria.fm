package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTailStartsOnALineAndKeepsTheEnd(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "aria.log")
	var b strings.Builder
	for i := 0; i < 5000; i++ {
		b.WriteString("line number ")
		b.WriteString(strings.Repeat("x", i%40))
		b.WriteString("\n")
	}
	b.WriteString("the last line\n")
	if err := os.WriteFile(p, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Tail(p, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > 4096 {
		t.Errorf("tail is %d bytes, want at most 4096", len(got))
	}
	if !strings.HasPrefix(got, "line number") || !strings.HasSuffix(got, "the last line\n") {
		t.Errorf("tail does not start on a line or lost the end: %q ... %q", got[:20], got[len(got)-20:])
	}
}

func TestTailOfAShortFileIsTheWholeFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "aria.log")
	_ = os.WriteFile(p, []byte("one\ntwo\n"), 0o600)
	if got, err := Tail(p, 4096); err != nil || got != "one\ntwo\n" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestTailOfAMissingFileSaysSo(t *testing.T) {
	if _, err := Tail(filepath.Join(t.TempDir(), "nope.log"), 10); err == nil {
		t.Fatal("want an error for a missing log")
	}
}
