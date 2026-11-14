package boot

import (
	"os"
	"path/filepath"
	"testing"
)

// The settings store boot hands to app.New exists whatever settings.json
// holds: a nil one took the app down at every launch, from the first
// goroutine that read it (aria.fm-i24e.19.13).
func TestOpenSettingsAlwaysGivesAStore(t *testing.T) {
	for name, body := range map[string]string{
		"zero bytes":     ``,
		"truncated":      `{"cache":{"audio_limit_bytes":8589934592},"audio":{"vol`,
		"wrong type":     `{"cache":{"audio_limit_bytes":"8GiB"}}`,
		"negative limit": `{"cache":{"audio_limit_bytes":-1}}`,
		"array":          `[]`,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		store := openSettings(dir)
		if store == nil {
			t.Errorf("%s: boot carries on with a nil settings store", name)
			continue
		}
		rec := store.Recovery()
		if rec == nil || rec.MovedTo == "" {
			t.Errorf("%s: Recovery = %+v, want the file set aside", name, rec)
			continue
		}
		if got, _ := os.ReadFile(rec.MovedTo); string(got) != body {
			t.Errorf("%s: the file set aside holds %q, want %q", name, got, body)
		}
	}
}

// A first run that cannot write its config dir is the other way to a nil
// store.
func TestOpenSettingsUnwritableDir(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores directory modes")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(dir, 0o755) }()
	store := openSettings(dir)
	if store == nil {
		t.Fatal("boot carries on with a nil settings store")
	}
	if rec := store.Recovery(); rec == nil || !rec.Unsaved {
		t.Errorf("Recovery = %+v, want unsaved", rec)
	}
}
