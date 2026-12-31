package app

import (
	"testing"

	"aria.fm/internal/settings"
)

// aria.fm-dxxs. SetTheme validates the SHAPE of a theme reference, not the
// slug, because the catalog lives in the UI. Rejecting unknown slugs
// would make a newer build's settings file unloadable after a downgrade; an
// unresolvable theme just falls back to the native palette.
func TestSetThemeAcceptsShapeNotSlug(t *testing.T) {
	ok := []string{
		"aria",
		"aria-light",
		"omarchy",
		"builtin:catppuccin-mocha",
		"builtin:nord",
		"custom:my-theme",
		"custom:a",
		// A slug this build has never heard of is still a valid reference.
		"builtin:some-future-theme",
	}
	bad := []string{
		"",
		"Aria",
		"builtin:",
		"builtin",
		"custom:My-Theme",
		"custom:trailing-",
		"custom:-leading",
		"custom:double--hyphen",
		"builtin:has spaces",
		"builtin:has/slash",
		"other:thing",
		"aria;rm -rf /",
		"builtin:../../etc/passwd",
	}

	for _, ref := range ok {
		if !themeRef.MatchString(ref) {
			t.Errorf("themeRef rejected %q, which is a valid reference", ref)
		}
	}
	for _, ref := range bad {
		if themeRef.MatchString(ref) {
			t.Errorf("themeRef accepted %q, which is not a valid reference", ref)
		}
	}
}

func TestSetThemePersists(t *testing.T) {
	dir := t.TempDir()
	store, err := settings.NewStore(dir)
	if err != nil {
		t.Fatalf("open settings: %v", err)
	}
	a := &App{settings: store}

	if err := a.SetTheme("builtin:nord"); err != nil {
		t.Fatalf("SetTheme: %v", err)
	}
	if got := store.Get().UI.Theme; got != "builtin:nord" {
		t.Errorf("UI.Theme = %q, want builtin:nord", got)
	}

	if err := a.SetTheme("not a theme"); err == nil {
		t.Error("SetTheme accepted an invalid reference")
	}
	if got := store.Get().UI.Theme; got != "builtin:nord" {
		t.Errorf("a rejected value changed the stored theme to %q", got)
	}
}

func TestDefaultThemeIsTheNativePalette(t *testing.T) {
	// Default "aria" on every platform. The catalog and the omarchy provider
	// are opt-in; nobody gets a theme they did not choose.
	if got := settings.Defaults().UI.Theme; got != "aria" {
		t.Errorf("default UI.Theme = %q, want aria", got)
	}
}

// aria.fm-kw5t.1: color from the cover is on for everyone who has not
// turned it off, settings files written before it included, and the switch
// is kept.
func TestCoverColorIsOnUntilTurnedOff(t *testing.T) {
	if settings.Defaults().UI.CoverColorOff {
		t.Error("color from the cover is off by default")
	}
	dir := t.TempDir()
	store, err := settings.NewStore(dir)
	if err != nil {
		t.Fatalf("open settings: %v", err)
	}
	a := &App{settings: store}
	if err := a.SetCoverColor(false); err != nil {
		t.Fatalf("SetCoverColor: %v", err)
	}
	if !store.Get().UI.CoverColorOff {
		t.Error("turned off, the setting reads on")
	}
	if err := a.SetCoverColor(true); err != nil {
		t.Fatalf("SetCoverColor: %v", err)
	}
	if store.Get().UI.CoverColorOff {
		t.Error("turned on again, the setting reads off")
	}
}
