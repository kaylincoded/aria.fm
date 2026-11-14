package app

import "testing"

// No call may dereference a missing settings store (aria.fm-i24e.19.13).
// Startup's `go a.autoCheckUpdates()` was the first to, at every launch
// where settings.json had not loaded; in the native app a panic on any
// goroutine ends the process.
func TestNoSettingsStoreNeverPanics(t *testing.T) {
	a := New(nil, nil, nil, nil, nil, "", nil)
	// Canceled, so a check that gets as far as asking cannot reach the
	// network.
	a.cancel()
	try := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("%s panics with no settings store: %v", name, r)
			}
		}()
		fn()
	}
	mustFail := func(name string, fn func() error) {
		t.Helper()
		try(name, func() {
			if err := fn(); err == nil {
				t.Errorf("%s reports success with nowhere to save", name)
			}
		})
	}
	try("autoCheckUpdates (Startup, every launch)", func() { a.autoCheckUpdates() })
	try("GetUpdateChannel (Preferences ▸ General, on open)", func() {
		if ch := a.GetUpdateChannel(); ch != "stable" && ch != "beta" {
			t.Errorf("GetUpdateChannel = %q", ch)
		}
	})
	try("autoplayWanted", func() {
		if !a.autoplayWanted() {
			t.Error("autoplayWanted is off without a store; the account's own setting should stand")
		}
	})
	mustFail("SetAutoCheckUpdates", func() error { return a.SetAutoCheckUpdates(true) })
	mustFail("SetUpdateChannel", func() error { return a.SetUpdateChannel("beta") })
	mustFail("SetHotkeyHints", func() error { return a.SetHotkeyHints("hold") })
	mustFail("SetTheme", func() error { return a.SetTheme("aria") })
	mustFail("SetAutoplay", func() error { return a.SetAutoplay("on") })
	mustFail("SetNormalisation", func() error { return a.SetNormalisation("off") })
	// The ones that were guarded already.
	try("GetSettings", func() { a.GetSettings() })
	try("SettingsRecovery", func() {
		if rec := a.SettingsRecovery(); rec != nil {
			t.Errorf("SettingsRecovery = %+v", rec)
		}
	})
	try("SetWhatsNewAutoShow", func() { _ = a.SetWhatsNewAutoShow(true) })
	try("UpdateCacheLimit", func() { _ = a.UpdateCacheLimit(1) })
	try("SetEQ", func() { _ = a.SetEQ(false, "flat", nil) })
	try("PendingWhatsNew", func() { a.PendingWhatsNew() })
	try("DismissWhatsNew", func() { _ = a.DismissWhatsNew() })
}
