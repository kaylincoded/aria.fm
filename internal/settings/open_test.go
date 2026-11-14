package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// unloadableFiles are settings.json bodies NewStore refuses: what a crash
// mid-write, a hand edit or a wrong type leaves (aria.fm-i24e.19.13).
var unloadableFiles = map[string]string{
	"zero bytes":         ``,
	"truncated":          `{"cache":{"audio_limit_bytes":8589934592},"audio":{"vol`,
	"wrong type":         `{"cache":{"audio_limit_bytes":"8GiB"}}`,
	"negative limit":     `{"cache":{"audio_limit_bytes":-1}}`,
	"array":              `[]`,
	"providers an array": `{"ui":{"theme":"builtin:nord"},"providers":[]}`,
}

// Open moves a settings.json it cannot load aside, byte for byte, and comes
// up on the defaults with a file the next launch loads.
func TestOpenMovesAnUnloadableFileAside(t *testing.T) {
	for name, body := range unloadableFiles {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "settings.json")
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := NewStore(dir); err == nil {
				t.Fatalf("NewStore loads %q: not an unloadable file", body)
			}
			s := Open(dir)
			if s == nil {
				t.Fatal("Open returned no store")
			}
			if got := s.Get(); !reflect.DeepEqual(got, Defaults()) {
				t.Errorf("store holds %+v, want the defaults", got)
			}
			if raw := s.Provider("example"); raw != nil {
				t.Errorf("provider settings survived an unloadable file: %s", raw)
			}
			rec := s.Recovery()
			if rec == nil || !rec.Unreadable || rec.Err == nil || rec.Unsaved {
				t.Fatalf("Recovery = %+v, want an unreadable file reported as recovered", rec)
			}
			if rec.Path != path {
				t.Errorf("Recovery.Path = %q, want %q", rec.Path, path)
			}
			if filepath.Dir(rec.MovedTo) != dir || !strings.HasPrefix(filepath.Base(rec.MovedTo), "settings.unreadable-") ||
				!strings.HasSuffix(rec.MovedTo, ".json") {
				t.Errorf("moved to %q, want settings.unreadable-<time>.json beside the original", rec.MovedTo)
			}
			if got, err := os.ReadFile(rec.MovedTo); err != nil || string(got) != body {
				t.Errorf("the file set aside holds %q (%v), want the original %q", got, err, body)
			}
			if !s.CreatedFresh() {
				t.Error("a store that started over is not treated as fresh: What's New would greet it")
			}
			// The store works, and the next launch loads what it wrote.
			if err := s.Update(func(s *Settings) { s.UI.Theme = "builtin:nord" }); err != nil {
				t.Fatalf("Update after recovery: %v", err)
			}
			again := Open(dir)
			if rec := again.Recovery(); rec != nil {
				t.Errorf("second launch recovers again: %+v", rec)
			}
			if got := again.Get().UI.Theme; got != "builtin:nord" {
				t.Errorf("second launch reads theme %q", got)
			}
			if got, _ := os.ReadFile(rec.MovedTo); string(got) != body {
				t.Errorf("a later save touched the file set aside: %q", got)
			}
		})
	}
}

// Two unloadable files in the same second each keep their own copy.
func TestOpenNeverReplacesAnEarlierCopy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	var moved []string
	for _, body := range []string{"first", "second", "third"} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		rec := Open(dir).Recovery()
		if rec == nil || rec.MovedTo == "" {
			t.Fatalf("%s: Recovery = %+v", body, rec)
		}
		moved = append(moved, rec.MovedTo)
	}
	for i, body := range []string{"first", "second", "third"} {
		if got, err := os.ReadFile(moved[i]); err != nil || string(got) != body {
			t.Errorf("copy %d (%s) holds %q (%v), want %q", i, moved[i], got, err, body)
		}
	}
}

// A file that loads, and a first run, are not recoveries.
func TestOpenLoadsAsNewStoreDoes(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	if s.Recovery() != nil || !s.CreatedFresh() {
		t.Errorf("first run: Recovery %+v, CreatedFresh %v", s.Recovery(), s.CreatedFresh())
	}
	if err := s.Update(func(s *Settings) { s.Audio.VolumePercent = 40 }); err != nil {
		t.Fatal(err)
	}
	s2 := Open(dir)
	if s2.Recovery() != nil || s2.CreatedFresh() || s2.Get().Audio.VolumePercent != 40 {
		t.Errorf("second run: Recovery %+v, CreatedFresh %v, volume %d", s2.Recovery(), s2.CreatedFresh(), s2.Get().Audio.VolumePercent)
	}
	if s2.Path() != filepath.Join(dir, "settings.json") {
		t.Errorf("Path = %q", s2.Path())
	}
}

// A config dir that cannot be written: the store still exists, holds the
// defaults, and says every save failed.
func TestOpenUnwritableConfigDir(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores directory modes")
	}
	t.Run("read-only dir, no file", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Chmod(dir, 0o755) }()
		s := Open(dir)
		if s == nil {
			t.Fatal("Open returned no store")
		}
		rec := s.Recovery()
		if rec == nil || !rec.Unsaved || rec.Unreadable || rec.Err == nil || rec.MovedTo != "" {
			t.Fatalf("Recovery = %+v, want unsaved only", rec)
		}
		if got := s.Get(); !reflect.DeepEqual(got, Defaults()) {
			t.Errorf("store holds %+v, want the defaults", got)
		}
		if err := s.Update(func(s *Settings) { s.UI.Theme = "omarchy" }); err == nil {
			t.Error("Update reported success with nowhere to write")
		}
	})
	t.Run("config dir is a file", func(t *testing.T) {
		parent := t.TempDir()
		dir := filepath.Join(parent, "aria.fm")
		if err := os.WriteFile(dir, []byte("not a directory"), 0o644); err != nil {
			t.Fatal(err)
		}
		s := Open(dir)
		if s == nil {
			t.Fatal("Open returned no store")
		}
		rec := s.Recovery()
		if rec == nil || !rec.Unsaved || rec.Unreadable || rec.Err == nil {
			t.Fatalf("Recovery = %+v, want unsaved only", rec)
		}
		if err := s.Update(func(s *Settings) { s.UI.Theme = "omarchy" }); err == nil {
			t.Error("Update reported success with nowhere to write")
		}
		if err := s.SetProvider("example", []byte(`{"a":1}`)); err == nil {
			t.Error("SetProvider reported success with nowhere to write")
		}
		if got, _ := os.ReadFile(dir); string(got) != "not a directory" {
			t.Errorf("the file in the config dir's place was touched: %q", got)
		}
	})
}

// An unloadable file that cannot be moved stays exactly as it is: the store
// runs on the defaults and never writes over it.
func TestOpenNeverWritesOverAFileItCouldNotMove(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores directory modes")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	const body = `{"cache":{"audio_limit_bytes":"8GiB"}}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	s := Open(dir)
	rec := s.Recovery()
	if rec == nil || !rec.Unreadable || !rec.Unsaved || rec.MovedTo != "" {
		t.Fatalf("Recovery = %+v, want unreadable, unsaved, not moved", rec)
	}
	if got := s.Get(); !reflect.DeepEqual(got, Defaults()) {
		t.Errorf("store holds %+v, want the defaults", got)
	}
	// The dir becomes writable again mid-run: the save must still refuse,
	// or it would replace the file nobody has seen yet.
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(s *Settings) { s.UI.Theme = "omarchy" }); err == nil {
		t.Error("Update wrote over a file that could not be set aside")
	}
	if got, _ := os.ReadFile(path); string(got) != body {
		t.Errorf("settings.json now holds %q, want it untouched", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("the dir holds %d entries, want only the original file", len(entries))
	}
}
