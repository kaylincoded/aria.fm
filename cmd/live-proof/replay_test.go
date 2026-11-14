package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The replay: each rig decided from a run recorded in the app's own line
// format (scripts/testdata/live-proof). A passing run must pass and a
// failing one fail, through the same subcommand a person runs.

// fixture copies a recorded run into a scratch directory, so the verdict
// the subcommand writes lands there and not in the tree.
func fixture(t *testing.T, name string) string {
	t.Helper()
	src := filepath.Join("..", "..", "scripts", "testdata", "live-proof", name)
	dst := t.TempDir()
	ents, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, e.Name()), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func verdictOf(t *testing.T, dir string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "verdict.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestReplayOutage(t *testing.T) {
	dir := fixture(t, "outage-pass")
	if err := runOutage([]string{dir}); err != nil {
		t.Fatalf("a passing run: %v", err)
	}
	if v := verdictOf(t, dir); v["pass"] != true {
		t.Errorf("verdict %v", v)
	}
	dir = fixture(t, "outage-fail")
	if err := runOutage([]string{dir}); err != errFailed {
		t.Fatalf("a late discovery and an echoed readout: %v", err)
	}
	if v := verdictOf(t, dir); v["pass"] != false || len(v["why"].([]any)) != 2 {
		t.Errorf("verdict %v", v["why"])
	}
	if err := runOutage([]string{dir, "-budget", "45s"}); err != errFailed {
		t.Error("the echoed readout alone must still fail")
	}
	if err := runOutage([]string{t.TempDir()}); err == nil || err == errFailed {
		t.Errorf("a directory with no run in it: %v", err)
	}
}
