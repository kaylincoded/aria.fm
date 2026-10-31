package app

import (
	"testing"

	"aria.fm/internal/settings"
)

// aria.fm-pekr.2. The channel defaults to the build's, a choice persists,
// and only "stable" and "beta" are choices.
func TestUpdateChannelSetting(t *testing.T) {
	store, err := settings.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{settings: store}

	old := version
	t.Cleanup(func() { version = old })
	version = "v0.8.2"
	if got := a.GetUpdateChannel(); got != "stable" {
		t.Errorf("a release with no choice follows %q, want stable", got)
	}
	version = "v0.9.0-rc1"
	if got := a.GetUpdateChannel(); got != "beta" {
		t.Errorf("a candidate with no choice follows %q, want beta", got)
	}

	if err := a.SetUpdateChannel("stable"); err != nil {
		t.Fatal(err)
	}
	if got := a.GetUpdateChannel(); got != "stable" {
		t.Errorf("after choosing stable on a candidate: %q", got)
	}
	if got := store.Get().Update.Channel; got != "stable" {
		t.Errorf("settings hold %q", got)
	}

	for _, bad := range []string{"", "Beta", "nightly"} {
		if err := a.SetUpdateChannel(bad); err == nil {
			t.Errorf("SetUpdateChannel(%q) was accepted", bad)
		}
	}
	if got := store.Get().Update.Channel; got != "stable" {
		t.Errorf("a refused choice changed the setting to %q", got)
	}
}
