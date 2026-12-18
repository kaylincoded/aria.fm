package report

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestADraftSurvivesARestart(t *testing.T) {
	p := filepath.Join(t.TempDir(), "report-draft.json")
	d := Draft{Category: "playback", What: "Songs skip.", Doing: "Playing an album", Email: "a@b.co", Log: true, Playing: true}
	if err := SaveDraft(p, d); err != nil {
		t.Fatal(err)
	}
	got, ok := LoadDraft(p)
	if !ok || got != d {
		t.Fatalf("got %+v, %v; want %+v", got, ok, d)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
			t.Errorf("draft is %v; it can hold an email address, so only its owner reads it", fi.Mode().Perm())
		}
	}
}

func TestNoDraftAndABrokenDraftBothReadAsNone(t *testing.T) {
	dir := t.TempDir()
	if _, ok := LoadDraft(filepath.Join(dir, "none.json")); ok {
		t.Error("a missing draft loaded")
	}
	p := filepath.Join(dir, "broken.json")
	_ = os.WriteFile(p, []byte("{not json"), 0o600)
	if _, ok := LoadDraft(p); ok {
		t.Error("a broken draft loaded")
	}
}

func TestClearingADraftRemovesIt(t *testing.T) {
	p := filepath.Join(t.TempDir(), "report-draft.json")
	_ = SaveDraft(p, Draft{What: "x"})
	if err := ClearDraft(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("draft still there: %v", err)
	}
	if err := ClearDraft(p); err != nil {
		t.Errorf("clearing no draft: %v", err)
	}
}

func TestAnEmptyDraftIsNotWorthKeeping(t *testing.T) {
	if !(Draft{Log: true, Playing: true, Category: "other"}).Empty() {
		t.Error("a draft with nothing typed is not empty")
	}
	if (Draft{What: " a "}).Empty() || (Draft{Email: "a@b.co"}).Empty() {
		t.Error("a draft with typing is empty")
	}
}
