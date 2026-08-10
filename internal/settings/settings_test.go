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
