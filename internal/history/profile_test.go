package history

import (
	"path/filepath"
	"testing"

	"aria.fm/internal/profile"
)

// Each profile has its own play log, and the default one keeps the old
// place (aria.fm-lvd1).
func TestEachProfileHasItsOwnHistory(t *testing.T) {
	home := t.TempDir()
	for _, v := range []string{"HOME", "XDG_DATA_HOME", "AppData"} {
		t.Setenv(v, home)
	}
	base, err := dataDir()
	if err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{"": "aria.fm", "test": "aria.fm-test"} {
		t.Setenv(profile.Env, name)
		got, err := DefaultPath()
		if want := filepath.Join(base, dir, "history.db"); err != nil || got != want {
			t.Errorf("profile %q: %s (%v), want %s", name, got, err, want)
		}
	}
}
