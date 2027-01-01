package app

import (
	"os"
	"path/filepath"
	"slices"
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
	if len(n) != 1 || n[0].Version != "v0.6.4" || len(n[0].Bullets) == 0 {
		t.Errorf("notes = %+v; want v0.6.4's alone, with bullets", n)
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

// An update that passes over releases shows theirs too (aria.fm-obkg):
// going from 0.11.0 to 0.12.1 used to say nothing of 0.12.0's podcasts.
func TestPendingWhatsNewCoversReleasesPassedOver(t *testing.T) {
	withVersion(t, "v0.12.1")
	dir := t.TempDir()
	seedSettings(t, dir, `{"update":{"auto_check":true,"whats_new_auto_show":true,"last_seen_version":"v0.11.0"}}`)
	a := newWhatsNewApp(t, dir)

	n := a.PendingWhatsNew()
	if n == nil {
		t.Fatal("PendingWhatsNew = nil")
	}
	var got []string
	for _, r := range n {
		got = append(got, r.Version)
	}
	if want := []string{"v0.12.1", "v0.12.0"}; !slices.Equal(got, want) {
		t.Errorf("pending %q; want %q", got, want)
	}
	if err := a.DismissWhatsNew(); err != nil {
		t.Fatal(err)
	}
	if n := a.PendingWhatsNew(); n != nil {
		t.Errorf("after dismissing, %+v is pending", n)
	}
}

// Nothing is recorded as seen while the modal is off, so turning it on
// would open the next launch on every release since. It starts from now.
func TestTurningWhatsNewOnStartsFromThisVersion(t *testing.T) {
	withVersion(t, "v0.12.1")
	dir := t.TempDir()
	seedSettings(t, dir, `{"update":{"auto_check":true,"whats_new_auto_show":false,"last_seen_version":"v0.6.4"}}`)
	a := newWhatsNewApp(t, dir)
	if err := a.SetWhatsNewAutoShow(true); err != nil {
		t.Fatal(err)
	}
	if n := a.PendingWhatsNew(); n != nil {
		t.Errorf("turned on, %d releases are pending; want none until the next update", len(n))
	}
	if got := len(a.WhatsNewHistory()); got < 20 {
		t.Errorf("the history has %d releases", got)
	}
}
