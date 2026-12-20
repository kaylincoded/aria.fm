package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

func TestReplaySoak(t *testing.T) {
	dir := fixture(t, "soak-pass")
	if err := runSoak([]string{dir}); err != nil {
		t.Fatalf("a clean soak: %v", err)
	}
	v := verdictOf(t, dir)
	if v["verdict"] != "pass" || v["controls_ok"] != true || v["cross_check"].(map[string]any)["ok"] != true {
		t.Errorf("verdict %v controls %v", v["verdict"], v["controls_ok"])
	}
	// Asking for more than the run covered fails C1, not the run's
	// arithmetic.
	if err := runSoak([]string{dir, "-minutes", "2"}); err != errFailed {
		t.Errorf("a 1-minute body against 2 required minutes: %v", err)
	}

	dir = fixture(t, "soak-fail")
	if err := runSoak([]string{dir}); err != errFailed {
		t.Fatalf("the swallow: %v", err)
	}
	checks := verdictOf(t, dir)["result"].(map[string]any)["checks"].([]any)
	status := map[string]string{}
	for _, c := range checks {
		m := c.(map[string]any)
		status[m["id"].(string)] = m["status"].(string)
	}
	if status["C2-silent-while-playing"] != "fail" || status["C6-recovery"] != "fail" {
		t.Errorf("checks %v", status)
	}

	// The wav gone: the live recorder stands in, and with nothing to
	// cross-check against the soak can't pass.
	dir = fixture(t, "soak-pass")
	if err := os.Remove(filepath.Join(dir, "rms.txt")); err != nil {
		t.Fatal(err)
	}
	if err := runSoak([]string{dir}); err != nil {
		t.Fatalf("inconclusive is not a failure: %v", err)
	}
	if v := verdictOf(t, dir); v["verdict"] != "inconclusive" {
		t.Errorf("with one recorder: %v", v["verdict"])
	}
}

func TestReplayTransport(t *testing.T) {
	dir := fixture(t, "transport-pass")
	if err := runTransport([]string{dir}); err != nil {
		t.Fatalf("a working run: %v", err)
	}
	if v := verdictOf(t, dir); v["pass"] != true || len(v["rows"].([]any)) != 14 {
		t.Errorf("verdict pass=%v rows=%d", v["pass"], len(v["rows"].([]any)))
	}
	dir = fixture(t, "transport-fail")
	if err := runTransport([]string{dir}); err != errFailed {
		t.Fatalf("a capture deaf to the app: %v", err)
	}
	why, _ := verdictOf(t, dir)["why"].([]any)
	if len(why) == 0 || !strings.Contains(why[0].(string), "not measuring this app") {
		t.Errorf("why %v", why)
	}
}

func TestReplayCacheCap(t *testing.T) {
	dir := fixture(t, "cachecap-pass")
	if err := runCacheCap([]string{dir}); err != nil {
		t.Fatalf("a cap that took: %v", err)
	}
	dir = fixture(t, "cachecap-fail")
	if err := runCacheCap([]string{dir}); err != errFailed {
		t.Fatalf("a cap the disk and the session never got: %v", err)
	}
	// The draft snapshot missing: the control did not run, so nothing
	// after it can pass.
	dir = fixture(t, "cachecap-pass")
	if err := os.Remove(filepath.Join(dir, "settings-draft.json")); err != nil {
		t.Fatal(err)
	}
	if err := runCacheCap([]string{dir}); err != errFailed {
		t.Errorf("no control: %v", err)
	}
}

func TestReplayLyrics(t *testing.T) {
	dir := fixture(t, "lyrics-pass")
	if err := runLyrics([]string{dir}); err != nil {
		t.Fatalf("lyrics that rendered: %v", err)
	}
	dir = fixture(t, "lyrics-fail")
	if err := runLyrics([]string{dir}); err != errFailed {
		t.Fatalf("the wrong words: %v", err)
	}
	v := verdictOf(t, dir)["verdict"].(map[string]any)
	if v["ota"] != "pass" || v["b1h"] != "fail" {
		t.Errorf("the halves: ota=%v b1h=%v", v["ota"], v["b1h"])
	}
}

func TestReplayPlayShape(t *testing.T) {
	dir := fixture(t, "playshape-pass")
	if err := runPlayShape([]string{dir}); err != nil {
		t.Fatalf("every shape played its track: %v", err)
	}
	if v := verdictOf(t, dir); v["pass"] != true {
		t.Errorf("verdict %v", v["why"])
	}
	dir = fixture(t, "playshape-fail")
	if err := runPlayShape([]string{dir}); err != errFailed {
		t.Fatalf("a refused bare list (aria.fm-4n0l): %v", err)
	}
	v := verdictOf(t, dir)
	why, _ := v["why"].([]any)
	if v["pass"] != false || len(why) != 2 || !strings.Contains(why[0].(string), "HTTP 403") {
		t.Errorf("verdict %v", why)
	}
	if err := runPlayShape([]string{t.TempDir()}); err == nil || err == errFailed {
		t.Errorf("a directory with no run in it: %v", err)
	}
}
