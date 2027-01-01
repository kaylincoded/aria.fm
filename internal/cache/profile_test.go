package cache

import (
	"os"
	"path/filepath"
	"testing"

	"aria.fm/internal/profile"
)

// Each profile has its own caches, the kept audio keys among them, and the
// default one keeps the old place (aria.fm-lvd1).
func TestEachProfileHasItsOwnCache(t *testing.T) {
	home := t.TempDir()
	for _, v := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(v, home)
	}
	base, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{"": "aria.fm", "test": "aria.fm-test"} {
		t.Setenv(profile.Env, name)
		got, err := Resolve()
		if want := filepath.Join(base, dir); err != nil || got != want {
			t.Errorf("profile %q: %s (%v), want %s", name, got, err, want)
		}
	}
}
