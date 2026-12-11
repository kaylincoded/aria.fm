package settings

import (
	"os"
	"path/filepath"
	"testing"
)

// aria.fm-wl67.13: the play log records unless the listener says otherwise,
// and a settings file from before there was a play log says nothing.

func TestAFileFromBeforeThePlayLogRecords(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"),
		[]byte(`{"audio":{"volume_percent":40}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Get().History.Off {
		t.Error("history reads as off from a file that never mentions it")
	}
	if Defaults().History.Off {
		t.Error("history is off by default")
	}
}

func TestTurningTheHistoryOffSurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(v *Settings) { v.History.Off = true }); err != nil {
		t.Fatal(err)
	}
	again, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Get().History.Off {
		t.Error("history came back on after a restart")
	}
}
