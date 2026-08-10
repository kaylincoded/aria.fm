package app

import (
	"os"
	"path/filepath"
	"testing"

	"aria.fm/internal/settings"
)

// seedSettings writes a raw settings.json into dir, simulating an
// install upgrading from a build that predates the What's New fields.
func seedSettings(t *testing.T, dir, json string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(json), 0o644); err != nil {
		t.Fatalf("seed settings.json: %v", err)
	}
}

// withVersion pins the build-version var for What's New tests (it
// defaults to 0.0.0-dev, which must no-op).
func withVersion(t *testing.T, v string) {
	t.Helper()
	old := version
	version = v
	t.Cleanup(func() { version = old })
}

func newWhatsNewApp(t *testing.T, dir string) *App {
	t.Helper()
	store, err := settings.NewStore(dir)
	if err != nil {
		t.Fatalf("settings.NewStore: %v", err)
	}
	return New(nil, nil, nil, nil, nil, "", store)
}

func TestPendingWhatsNewFreshInstallSeedsSilently(t *testing.T) {
	withVersion(t, "v0.6.4")
	dir := t.TempDir()
	a := newWhatsNewApp(t, dir)

	if n := a.PendingWhatsNew(); n != nil {
		t.Fatalf("PendingWhatsNew on fresh install = %+v; want nil", n)
	}
	if got := a.settings.Get().Update.LastSeenVersion; got != "v0.6.4" {
		t.Errorf("LastSeenVersion after fresh-install seed = %q; want v0.6.4", got)
	}
}

func TestPendingWhatsNewAfterUpdate(t *testing.T) {
	withVersion(t, "v0.6.4")
	dir := t.TempDir()
	// Pre-existing settings.json (an upgrade, not a fresh install) from
	// before the What's New fields existed.
	seedSettings(t, dir, `{"update":{"auto_check":true}}`)
	a := newWhatsNewApp(t, dir)

	n := a.PendingWhatsNew()
	if n == nil {
		t.Fatal("PendingWhatsNew after update = nil; want v0.6.4 notes")
	}
	if n.Version != "v0.6.4" || len(n.Bullets) == 0 {
		t.Errorf("notes = %+v; want v0.6.4 with bullets", n)
	}

	// Dismiss writes through: the next launch does not re-show.
	if err := a.DismissWhatsNew(); err != nil {
		t.Fatalf("DismissWhatsNew: %v", err)
	}
	if n := a.PendingWhatsNew(); n != nil {
		t.Errorf("PendingWhatsNew after dismiss = %+v; want nil", n)
	}
}

func TestPendingWhatsNewRespectsAutoShowOff(t *testing.T) {
	withVersion(t, "v0.6.4")
	dir := t.TempDir()
	seedSettings(t, dir, `{"update":{"auto_check":true,"whats_new_auto_show":false}}`)
	a := newWhatsNewApp(t, dir)

	if n := a.PendingWhatsNew(); n != nil {
		t.Errorf("PendingWhatsNew with auto-show off = %+v; want nil", n)
	}
	// On-demand access still works regardless of the toggle.
	if n := a.GetWhatsNew(); n == nil {
		t.Error("GetWhatsNew with auto-show off = nil; want notes (on-demand path)")
	}
}

func TestPendingWhatsNewDevVersionNoOps(t *testing.T) {
	withVersion(t, "0.0.0-dev")
	dir := t.TempDir()
	seedSettings(t, dir, `{"update":{"auto_check":true}}`)
	a := newWhatsNewApp(t, dir)

	if n := a.PendingWhatsNew(); n != nil {
		t.Errorf("PendingWhatsNew on dev build = %+v; want nil", n)
	}
	if n := a.GetWhatsNew(); n != nil {
		t.Errorf("GetWhatsNew on dev build = %+v; want nil", n)
	}
}

func TestSetWhatsNewAutoShowPersists(t *testing.T) {
	dir := t.TempDir()
	a := newWhatsNewApp(t, dir)
	if err := a.SetWhatsNewAutoShow(false); err != nil {
		t.Fatalf("SetWhatsNewAutoShow: %v", err)
	}
	if a.settings.Get().Update.WhatsNewAutoShow {
		t.Error("WhatsNewAutoShow = true after SetWhatsNewAutoShow(false)")
	}
}
