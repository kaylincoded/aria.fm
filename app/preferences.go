package app

import (
	"errors"
	"fmt"
	"regexp"
	"slices"

	"aria.fm/internal/librespot"
	"aria.fm/internal/settings"
	"aria.fm/internal/whatsnew"
)

// The Preferences surface: autoplay, normalization, hotkey hints, theme, and
// the What's New modal's show/dismiss bookkeeping. Each setter persists
// through settings.Store and then applies the change to the live session.

// SetAutoplay persists whether Spotify keeps playing similar tracks once a
// context runs out — "" to follow the account, "off", or "on"
// (Preferences ▸ Playback, aria.fm-bq4w).
//
// Applied live without a restart (aria.fm-oy56); against a cdylib without the
// live setter it falls back to a session restart.
func (a *App) SetAutoplay(mode string) error {
	switch mode {
	case "", "off", "on":
	default:
		return fmt.Errorf("app: invalid autoplay mode %q", mode)
	}
	if err := a.updateSettings(func(s *settings.Settings) {
		s.Playback.Autoplay = mode
	}); err != nil {
		return err
	}
	if a.applyAutoplay(mode) {
		return nil
	}
	return a.requestSessionRestart(false)
}

// SetNormalisation sets loudness normalization: "" or "off" to leave the
// stream at unity, "auto", "album" or "track" (Preferences ▸ Playback,
// aria.fm-ny3l).
//
// Applied live to the loaded track (aria.fm-oy56). The value is also an FFI
// start argument, so later sessions carry it. Needs librespot-ffi >= 0.1.8
// for the live setter; older builds fall back to a restart.
func (a *App) SetNormalisation(mode string) error {
	switch mode {
	case "", "off", "auto", "album", "track":
	default:
		return fmt.Errorf("app: invalid normalisation mode %q", mode)
	}
	if err := a.updateSettings(func(s *settings.Settings) {
		s.Playback.Normalisation = mode
	}); err != nil {
		return err
	}
	a.applySoloLoudness()
	if a.applyNormalisation() {
		return nil
	}
	return a.requestSessionRestart(false)
}

// The pregain each volume level asks of normalization, in dB
// (aria.fm-0hrx.17). The service documents its own clients' three levels
// as loudness targets: Loud -11, Normal -14 and Quiet -19 dB LUFS, and a
// limiter that keeps Loud from clipping ("Loudness normalization",
// https://support.spotify.com/artists/article/loudness-normalization/,
// read 2026-12-11). The player normalizes to the -14 target at a pregain
// of 0, so a level's pregain is its target less -14; and it limits rather
// than clips what a positive pregain pushes over its threshold, which is
// what makes Loud safe to offer.
const (
	pregainLoud   = 3.0
	pregainNormal = 0.0
	pregainQuiet  = -5.0
)

// pregainFor is the pregain of a stored volume level. Empty and anything
// unknown is normal: a file from before the choice, or written by a newer
// build, sounds as it did.
func pregainFor(level string) float64 {
	switch level {
	case "loud":
		return pregainLoud
	case "quiet":
		return pregainQuiet
	}
	return pregainNormal
}

// SetVolumeLevel sets how loud normalization aims: "loud", "normal" or
// "quiet" (Preferences ▸ Playback). Applied as SetNormalisation is: live
// to the loaded track where the player can, by a restart where it cannot.
// With normalization off it is stored and changes nothing yet.
func (a *App) SetVolumeLevel(level string) error {
	switch level {
	case "loud", "normal", "quiet":
	default:
		return fmt.Errorf("app: invalid volume level %q", level)
	}
	if err := a.updateSettings(func(s *settings.Settings) {
		s.Playback.VolumeLevel = level
	}); err != nil {
		return err
	}
	a.applySoloLoudness()
	// The zero mode is off: there is nothing to apply the level to.
	if a.normalisationPreference().Mode == 0 || a.applyNormalisation() {
		return nil
	}
	return a.requestSessionRestart(false)
}

// SetMonoAudio stores and applies mono audio: the mean of the two channels
// in both (Preferences ▸ Playback, aria.fm-0hrx.17).
func (a *App) SetMonoAudio(on bool) error {
	if err := a.updateSettings(func(s *settings.Settings) {
		s.Audio.Mono = on
	}); err != nil {
		return err
	}
	a.applyMono(on)
	return nil
}

// applyMono hands the choice to the audio output.
func (a *App) applyMono(on bool) {
	a.shapeSoloist()
	switch {
	case a.liveMono != nil:
		a.liveMono(on)
	case a.audio != nil:
		a.audio.SetMono(on)
	}
}

// applyNormalisation hands the current preference to the running player and
// reports whether it landed. False (no session, or no setter in this cdylib)
// means the caller falls back to the restart.
func (a *App) applyNormalisation() bool {
	if a.librespot == nil || !a.hasLiveSession() {
		return false
	}
	if err := a.librespot.SetNormalisation(a.normalisationPreference()); err != nil {
		// Unsupported is the expected answer on an older pinned cdylib and
		// says nothing is wrong; anything else is worth the line.
		if !errors.Is(err, librespot.ErrSetNormalisationUnsupported) {
			settingsLog.Warn("normalization not applied live", "err", err)
		}
		return false
	}
	return true
}

// applyAutoplay hands the preference to librespot and reports whether it took
// effect on a running session. Before a session starts it only seeds the
// value and returns false; true means the caller need not restart.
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
		settingsLog.Warn("autoplay preference not applied", "err", err)
		return false
	}
	// Before 0.1.8 the setter only seeded the next session.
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
	return a.updateSettings(func(s *settings.Settings) {
		s.UI.HotkeyHints = mode
	})
}

// SetLibraryTabHidden takes a tab off the Library page or puts it back
// (Preferences ▸ Library, aria.fm-4ppe.4). What the tab lists stays in the
// listener's library. The last tab cannot be taken off.
func (a *App) SetLibraryTabHidden(tab string, hidden bool) error {
	if !slices.Contains(settings.LibraryTabs, tab) {
		return fmt.Errorf("app: no library tab %q", tab)
	}
	if a.settings == nil {
		return errNoSettings
	}
	next := slices.DeleteFunc(slices.Clone(a.settings.Get().UI.HiddenLibraryTabs), func(t string) bool { return t == tab })
	if hidden {
		next = append(next, tab)
		if !slices.ContainsFunc(settings.LibraryTabs, func(t string) bool { return !slices.Contains(next, t) }) {
			return errors.New("At least one tab stays on.") //nolint:staticcheck // shown to the listener as it is
		}
	}
	return a.updateSettings(func(s *settings.Settings) { s.UI.HiddenLibraryTabs = next })
}

// === What's New (aria.fm-7lx1) ===

// GetWhatsNew returns the user-facing release notes authored for the
// running version, or nil when none exist (including 0.0.0-dev builds).
// On-demand: it ignores the auto-show toggle and dismissal.
func (a *App) GetWhatsNew() *whatsnew.Notes {
	return whatsnew.For(a.GetVersion())
}

// WhatsNewHistory returns the notes of every release up to the running one,
// newest first (all of them in a dev build). On-demand, as GetWhatsNew is.
func (a *App) WhatsNewHistory() []*whatsnew.Notes {
	return whatsnew.History(a.GetVersion())
}

// PendingWhatsNew returns the notes to auto-show on this launch, those of
// every release since the one last seen (aria.fm-obkg), or nil when the
// modal should stay silent: auto-show disabled, no notes authored, or this
// version already seen. A fresh install seeds last_seen_version regardless
// of the toggle, so the modal never greets a first run and enabling it later
// doesn't surface a stale release.
func (a *App) PendingWhatsNew() []*whatsnew.Notes {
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
	return whatsnew.PendingSince(s.Update.LastSeenVersion, v)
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
// What's new toggle). Turning it on counts the running version as seen: while
// it was off nothing was recorded, and the next launch would otherwise open
// on every release since (aria.fm-obkg).
func (a *App) SetWhatsNewAutoShow(on bool) error {
	if a.settings == nil {
		return nil
	}
	v := a.GetVersion()
	return a.settings.Update(func(s *settings.Settings) {
		if on && !s.Update.WhatsNewAutoShow {
			s.Update.LastSeenVersion = v
		}
		s.Update.WhatsNewAutoShow = on
	})
}

// themeRef matches the shape of a ui.theme value: "aria", "aria-light", "omarchy", or a
// provider-qualified slug. Deliberately shape-only — see settings.UISettings.
var themeRef = regexp.MustCompile(`^(?:aria|aria-light|omarchy|(?:builtin|custom):[a-z0-9]+(?:-[a-z0-9]+)*)$`)

// SetTheme persists the selected palette (Preferences ▸ Appearance,
// aria.fm-dxxs).
//
// "aria" is the native palette and the default on every platform and
// "aria-light" its light counterpart (aria.fm-kw5t.7); "omarchy"
// follows the desktop and only appears in the list on Linux when a theme is
// detected; "builtin:<slug>" and "custom:<slug>" name a shipped or
// user-authored theme.
//
// Validates shape, not slug: the catalog is the UI's, rejecting unknown
// names would break settings written by a newer build, and an unresolvable
// theme falls back to the native palette harmlessly.
func (a *App) SetTheme(ref string) error {
	if !themeRef.MatchString(ref) {
		return fmt.Errorf("app: invalid theme reference %q", ref)
	}
	return a.updateSettings(func(s *settings.Settings) {
		s.UI.Theme = ref
	})
}

// SetCoverColor turns color from the cover on or off (aria.fm-kw5t.1). It is
// kept whatever theme is in use, though only aria.fm's own two wear it.
func (a *App) SetCoverColor(on bool) error {
	return a.updateSettings(func(s *settings.Settings) {
		s.UI.CoverColorOff = !on
	})
}
