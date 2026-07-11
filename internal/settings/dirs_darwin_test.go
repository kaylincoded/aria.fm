//go:build darwin

package settings

import (
	"os"
	"path/filepath"
	"testing"

	"aria.fm/internal/cache"
)

// TestDarwinDirConventions pins the platform dir contract (aria.fm-tkl
// R8): settings resolve under ~/Library/Application Support, caches
// under ~/Library/Caches. HOME is pointed at a temp dir so the test
// stays hermetic while still exercising the real os.UserConfigDir /
// os.UserCacheDir resolution these packages rely on.
func TestDarwinDirConventions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	s, err := NewStore("")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	wantSettings := filepath.Join(home, "Library", "Application Support", "aria.fm", "settings.json")
	if s.Path() != wantSettings {
		t.Errorf("settings path = %s; want %s", s.Path(), wantSettings)
	}

	root, err := cache.Resolve()
	if err != nil {
		t.Fatalf("cache.Resolve: %v", err)
	}
	wantCache := filepath.Join(home, "Library", "Caches", "aria.fm")
	if root != wantCache {
		t.Errorf("cache root = %s; want %s", root, wantCache)
	}
	if _, err := os.Stat(cache.AudioDir(root)); err != nil {
		t.Errorf("audio cache subdir not created: %v", err)
	}
}
