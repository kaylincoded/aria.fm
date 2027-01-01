package app

import (
	"os"
	"path/filepath"
	"testing"
)

// Clear Cache empties everything the engine can fetch again: the audio, and
// engine.db, where it keeps song metadata (aria.fm-9abh).
func TestClearCacheEmptiesTheAudioAndTheEngineDatabase(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", t.TempDir()) // cache.Resolve recreates dirs there
	for _, f := range []string{"audio/ab/cd", "engine.db", "engine.db-wal", "engine.db-shm"} {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := &App{cacheRoot: root}

	if err := a.ClearCache(); err != nil {
		t.Fatalf("ClearCache: %v", err)
	}

	for _, f := range []string{"audio/ab/cd", "engine.db", "engine.db-wal", "engine.db-shm"} {
		if _, err := os.Stat(filepath.Join(root, f)); !os.IsNotExist(err) {
			t.Errorf("%s survived Clear Cache (%v)", f, err)
		}
	}
}
