package settings

import (
	"os"
	"path/filepath"
	"testing"

	"aria.fm/internal/profile"
)

// Each profile has its own settings.json, and the default one stays where
// it always was (aria.fm-lvd1).
func TestEachProfileHasItsOwnSettings(t *testing.T) {
	home := t.TempDir()
	for _, v := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(v, home)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{"": "aria.fm", "test": "aria.fm-test"} {
		t.Setenv(profile.Env, name)
		want := filepath.Join(base, dir, "settings.json")
		if got := Open("").Path(); got != want {
			t.Errorf("Open, profile %q: %s, want %s", name, got, want)
		}
		s, err := NewStore("")
		if err != nil {
			t.Fatal(err)
		}
		if s.Path() != want {
			t.Errorf("NewStore, profile %q: %s, want %s", name, s.Path(), want)
		}
	}
}
