package app

import (
	"fmt"
	"log"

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
// librespot fixes the setting into its Session at build time, so this
// restarts the session to apply it. That is the same restart the audio-cache
// cap uses, and it resumes where playback was.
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
	a.applyAutoplay(mode)
	a.requestSessionRestart(false)
	return nil
}

// SetNormalisation sets loudness normalisation — "" or "off" to leave the
// stream at unity, "auto", "album" or "track" (Preferences ▸ Playback,
// aria.fm-ny3l).
//
// Like autoplay, librespot fixes this into the player at session-build time,
// so it restarts the session to apply and resumes where playback was. Unlike
// autoplay there is no apply-now path at all: the value travels only as an
// argument to the FFI start call, so the restart IS the mechanism.
//
// Requires librespot-ffi >= 0.1.7. Against an older cdylib the argument does
// not exist; the pin is what guarantees it, not a runtime probe.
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
	a.requestSessionRestart(false)
	return nil
}

// applyAutoplay hands the preference to librespot. Called before a session
// starts (the value is read when the Session is built) and again on change,
// where it lands for the restart that follows.
func (a *App) applyAutoplay(mode string) {
	if a.librespot == nil {
		return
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
	}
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
