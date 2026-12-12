package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewStoreCreatesDefaults(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	got := s.Get()
	if got.Cache.AudioLimitBytes != DefaultAudioLimitBytes {
		t.Errorf("default AudioLimitBytes = %d; want %d",
			got.Cache.AudioLimitBytes, DefaultAudioLimitBytes)
	}
	if _, err := os.Stat(filepath.Join(dir, "settings.json")); err != nil {
		t.Errorf("settings.json not created: %v", err)
	}
}

func TestUpdatePersists(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	const want uint64 = 4 * 1024 * 1024 * 1024
	if err := s.Update(func(s *Settings) { s.Cache.AudioLimitBytes = want }); err != nil {
		t.Fatalf("Update: %v", err)
	}
	// New Store from the same dir should observe the persisted value.
	s2, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore re-open: %v", err)
	}
	if got := s2.Get().Cache.AudioLimitBytes; got != want {
		t.Errorf("AudioLimitBytes after reload = %d; want %d", got, want)
	}
}

func TestExplicitZeroMeansUnlimited(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	// User sets the cap to 0 (= unlimited per FFI contract). Reloading
	// must preserve 0, not snap back to the default.
	if err := s.Update(func(s *Settings) { s.Cache.AudioLimitBytes = 0 }); err != nil {
		t.Fatalf("Update: %v", err)
	}
	s2, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore re-open: %v", err)
	}
	if got := s2.Get().Cache.AudioLimitBytes; got != 0 {
		t.Errorf("explicit-zero AudioLimitBytes after reload = %d; want 0", got)
	}
}

func TestMissingKeyFallsBackToDefault(t *testing.T) {
	dir := t.TempDir()
	// Write a settings file with no cache section at all (simulates an
	// older settings.json from before the field existed).
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(`{}`), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	s, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if got := s.Get().Cache.AudioLimitBytes; got != DefaultAudioLimitBytes {
		t.Errorf("missing-key AudioLimitBytes = %d; want %d",
			got, DefaultAudioLimitBytes)
	}
}

func TestWhatsNewAutoShowDefaultsOn(t *testing.T) {
	dir := t.TempDir()
	// settings.json from before the What's New fields existed: the
	// update section is present but lacks both new keys.
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(`{"update":{"auto_check":true}}`), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	s, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if !s.Get().Update.WhatsNewAutoShow {
		t.Error("missing-key WhatsNewAutoShow = false; want true")
	}
	if got := s.Get().Update.LastSeenVersion; got != "" {
		t.Errorf("missing-key LastSeenVersion = %q; want empty", got)
	}
}

func TestWhatsNewAutoShowExplicitOffPreserved(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if err := s.Update(func(s *Settings) {
		s.Update.WhatsNewAutoShow = false
		s.Update.LastSeenVersion = "v0.6.4"
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	s2, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore re-open: %v", err)
	}
	if s2.Get().Update.WhatsNewAutoShow {
		t.Error("explicit-off WhatsNewAutoShow after reload = true; want false")
	}
	if got := s2.Get().Update.LastSeenVersion; got != "v0.6.4" {
		t.Errorf("LastSeenVersion after reload = %q; want v0.6.4", got)
	}
}

func TestCreatedFresh(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if !s.CreatedFresh() {
		t.Error("CreatedFresh on first store = false; want true (no settings.json existed)")
	}
	s2, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore re-open: %v", err)
	}
	if s2.CreatedFresh() {
		t.Error("CreatedFresh on re-open = true; want false (settings.json existed)")
	}
}

func TestEQMissingSectionFallsBackToDefaults(t *testing.T) {
	dir := t.TempDir()
	// settings.json from before the EQ existed: audio section present
	// (volume set), no eq key.
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(`{"audio":{"volume_percent":42}}`), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	s, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	got := s.Get().Audio.EQ
	if got.Enabled {
		t.Error("missing-key EQ.Enabled = true; want false (bypass)")
	}
	if got.Preset != "flat" {
		t.Errorf("missing-key EQ.Preset = %q; want flat", got.Preset)
	}
	if len(got.Gains) != 10 {
		t.Errorf("missing-key EQ.Gains len = %d; want 10", len(got.Gains))
	}
	if v := s.Get().Audio.VolumePercent; v != 42 {
		t.Errorf("VolumePercent = %d; want 42 (sibling field untouched)", v)
	}
}

func TestEQPersistsAcrossReload(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	want := EQSettings{Enabled: true, Preset: "rock", Gains: []float64{4, 3, 1, -1, -2, -1, 2, 4, 5, 5}}
	if err := s.Update(func(s *Settings) { s.Audio.EQ = want }); err != nil {
		t.Fatalf("Update: %v", err)
	}
	s2, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore re-open: %v", err)
	}
	got := s2.Get().Audio.EQ
	if !got.Enabled || got.Preset != "rock" {
		t.Errorf("EQ after reload = %+v; want enabled rock", got)
	}
	if len(got.Gains) != 10 || got.Gains[0] != 4 || got.Gains[9] != 5 {
		t.Errorf("EQ gains after reload = %v; want rock vector", got.Gains)
	}
}

// ui.media_controls is on for a file from before the switch, and a stored
// off is kept (aria.fm-0hrx.22).
func TestMediaControlsDefaultOnAndOffIsKept(t *testing.T) {
	if !Defaults().UI.MediaControls {
		t.Error("a fresh install is out of the system's media controls")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(`{"ui":{"hotkey_hints":"always","theme":"aria"}}`), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	s, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if !s.Get().UI.MediaControls {
		t.Error("a file with no ui.media_controls reads as off; want on")
	}
	if err := s.Update(func(s *Settings) { s.UI.MediaControls = false }); err != nil {
		t.Fatalf("Update: %v", err)
	}
	again, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore re-open: %v", err)
	}
	if again.Get().UI.MediaControls {
		t.Error("a stored off read back as on")
	}
	if got := again.Get().UI.HotkeyHints; got != "always" {
		t.Errorf("the rest of ui was not kept: hotkey hints %q", got)
	}
}
