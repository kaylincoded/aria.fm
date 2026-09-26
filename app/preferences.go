package app

import (
	"errors"
	"fmt"
	"log"
	"regexp"

	"aria.fm/internal/librespot"
	"aria.fm/internal/settings"
	"aria.fm/internal/whatsnew"
)

// The Preferences surface: autoplay, normalisation, hotkey hints, and the
// What's New modal's show/dismiss bookkeeping. Each setter persists through
// settings.Store and then applies the change to the live session.
//
// Split out of app.go by aria.fm-q2w8. Moved verbatim.

// SetAutoplay persists whether Spotify keeps playing similar tracks once a
// context runs out — "" to follow the account, "off", or "on"
// (Preferences ▸ Playback, aria.fm-bq4w).
//
// Applied to the running session, with no restart and nothing interrupted
// (aria.fm-oy56). librespot used to fix this into its Session at build time,
// which is why this restarted; the patched build carries a live override
// instead. Against a cdylib that predates it, applyAutoplay reports the
// setter unsupported and the restart is still the mechanism.
func (a *App) SetAutoplay(mode string) error {
	switch mode {
	case "", "off", "on":
	default:
		return fmt.Errorf("app: invalid autoplay mode %q", mode)
	}
	if err := a.settings.Update(func(s *settings.Settings) {
		s.Playback.Autoplay = mode
	}); err != nil {
		return err
	}
	if a.applyAutoplay(mode) {
		return nil
	}
	return a.requestSessionRestart(false)
}

// SetNormalisation sets loudness normalisation — "" or "off" to leave the
// stream at unity, "auto", "album" or "track" (Preferences ▸ Playback,
// aria.fm-ny3l).
//
// Applied to the running player, with no restart and nothing interrupted
// (aria.fm-oy56). The factor is recomputed for the track already loaded, so
// the change is heard on that track rather than the next one.
//
// The value travels as an argument to the FFI start call as well, so a session
// that starts later carries it without this being called again. Requires
// librespot-ffi >= 0.1.7 for the argument and >= 0.1.8 for the live setter;
// against a cdylib with only the former, the restart is still the mechanism.
func (a *App) SetNormalisation(mode string) error {
	switch mode {
	case "", "off", "auto", "album", "track":
	default:
		return fmt.Errorf("app: invalid normalisation mode %q", mode)
	}
	if err := a.settings.Update(func(s *settings.Settings) {
		s.Playback.Normalisation = mode
	}); err != nil {
		return err
	}
	if a.applyNormalisation() {
		return nil
	}
	return a.requestSessionRestart(false)
}

// applyNormalisation hands the current preference to the running player and
// reports whether it landed. False means nothing was applied — no session, or
// a cdylib without the setter — and the caller falls back to the restart.
func (a *App) applyNormalisation() bool {
	if a.librespot == nil || !a.hasLiveSession() {
		return false
	}
	if err := a.librespot.SetNormalisation(a.normalisationPreference()); err != nil {
		// Unsupported is the expected answer on an older pinned cdylib and
		// says nothing is wrong; anything else is worth the line.
		if !errors.Is(err, librespot.ErrSetNormalisationUnsupported) {
			log.Printf("aria: normalisation not applied live: %v", err)
		}
		return false
	}
	return true
}

// applyAutoplay hands the preference to librespot and reports whether it took
// effect on the running session. Called before a session starts, where it
// seeds the value and returns false because there is nothing running yet, and
// again on change, where true means the caller need not restart anything.
func (a *App) applyAutoplay(mode string) bool {
	if a.librespot == nil {
		return false
	}
	m := librespot.AutoplayAccount
	switch mode {
	case "off":
		m = librespot.AutoplayOff
	case "on":
		m = librespot.AutoplayOn
	}
	if err := a.librespot.SetAutoplay(m); err != nil {
		// An older pinned cdylib has no such export; the account's own
		// setting stands and there is nothing the user can do about it here.
		log.Printf("aria: autoplay preference not applied: %v", err)
		return false
	}
	// The call landing is not the same as it being live: before 0.1.8 the
	// setter only seeded the next session. A live session is what makes it
	// take effect now.
	return a.hasLiveSession()
}

// SetHotkeyHints persists when the hotkey hint caps render — "always",
// "hold" (while Ctrl/⌘ is held), or "never" (Preferences ▸ General).
func (a *App) SetHotkeyHints(mode string) error {
	switch mode {
	case "always", "hold", "never":
	default:
		return fmt.Errorf("app: invalid hotkey hints mode %q", mode)
	}
	return a.settings.Update(func(s *settings.Settings) {
		s.UI.HotkeyHints = mode
	})
}

// === What's New (aria.fm-7lx1) ===

// GetWhatsNew returns the user-facing release notes authored for the
// running version, or nil when none exist (including 0.0.0-dev builds).
// This is the on-demand path — Preferences shows it regardless of the
// auto-show toggle or whether the modal was already dismissed.
func (a *App) GetWhatsNew() *whatsnew.Notes {
	return whatsnew.For(a.GetVersion())
}

// PendingWhatsNew returns the notes to auto-show on this launch, or nil
// when the modal should stay silent: auto-show disabled, no notes
// authored for this version, or this version already seen. A fresh
// install (settings.json created this run) seeds last_seen_version here
// so the modal never greets a first run — the seed happens regardless
// of the toggle, so enabling it later doesn't surface a stale release.
func (a *App) PendingWhatsNew() *whatsnew.Notes {
	if a.settings == nil {
		return nil
	}
	v := a.GetVersion()
	if a.settings.CreatedFresh() {
		_ = a.settings.Update(func(s *settings.Settings) {
			s.Update.LastSeenVersion = v
		})
		return nil
	}
	s := a.settings.Get()
	if !s.Update.WhatsNewAutoShow || s.Update.LastSeenVersion == v {
		return nil
	}
	return whatsnew.For(v)
}

// DismissWhatsNew records the running version as seen so the auto-show
// modal fires once per version.
func (a *App) DismissWhatsNew() error {
	if a.settings == nil {
		return nil
	}
	v := a.GetVersion()
	return a.settings.Update(func(s *settings.Settings) {
		s.Update.LastSeenVersion = v
	})
}

// SetWhatsNewAutoShow persists the auto-popup preference (Preferences ▸
// General toggle).
func (a *App) SetWhatsNewAutoShow(on bool) error {
	if a.settings == nil {
		return nil
	}
	return a.settings.Update(func(s *settings.Settings) {
		s.Update.WhatsNewAutoShow = on
	})
}

// themeRef matches the shape of a ui.theme value: "aria", "omarchy", or a
// provider-qualified slug. Deliberately shape-only — see settings.UISettings.
var themeRef = regexp.MustCompile(`^(?:aria|omarchy|(?:builtin|custom):[a-z0-9]+(?:-[a-z0-9]+)*)$`)

// SetTheme persists the selected palette (Preferences ▸ Appearance,
// aria.fm-dxxs).
//
// "aria" is the native palette and the default on every platform; "omarchy"
// follows the desktop and only appears in the list on Linux when a theme is
// detected; "builtin:<slug>" and "custom:<slug>" name a shipped or
// user-authored theme.
//
// The catalog is the frontend's, so this validates the shape and not the
// slug. Rejecting a name this build has not heard of would make a settings
// file written by a newer build unloadable by an older one, for no gain: an
// unresolvable theme falls back to the native palette at apply time, which is
// both visible and harmless.
func (a *App) SetTheme(ref string) error {
	if !themeRef.MatchString(ref) {
		return fmt.Errorf("app: invalid theme reference %q", ref)
	}
	return a.settings.Update(func(s *settings.Settings) {
		s.UI.Theme = ref
	})
}
