package window

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/settings"
	"aria.fm/internal/theme"
)

// lib/shortcuts.ts, lib/useGlobalShortcuts.ts, lib/hintPrefs.ts and
// KeyCaps.tsx: every chord the UI advertises, defined once, the keymap that
// answers them, and the caps that name them (aria.fm-0f8p).

// shortcutID names a row of the shortcut table (lib/shortcuts.ts's
// ShortcutId).
type shortcutID string

const (
	scPalette     shortcutID = "palette"
	scLibrary     shortcutID = "library"
	scQueue       shortcutID = "queue"
	scLikeCurrent shortcutID = "likeCurrent"
	scPreferences shortcutID = "preferences"
	scFilter      shortcutID = "filter"
)

// chord is one row of SHORTCUTS: mod is Ctrl or ⌘, either of which fires
// it, though the caps name only the host's own; cap is the key as a hint
// shows it.
type chord struct {
	mod bool
	key ui.Key
	cap string
}

var shortcuts = map[shortcutID]chord{
	scPalette:     {mod: true, key: ui.KeyK, cap: "K"},
	scLibrary:     {mod: true, key: ui.KeyL, cap: "L"},
	scQueue:       {mod: true, key: ui.KeyPeriod, cap: "."},
	scLikeCurrent: {mod: true, key: ui.KeyS, cap: "S"},
	scPreferences: {mod: true, key: ui.KeyComma, cap: ","},
	// Unchorded: with a modifier held, "/" means something else.
	scFilter: {mod: false, key: ui.KeySlash, cap: "/"},
}

// chordSource is what a chord is asked of: the window, or an element inside
// the palette's modal, where the window's shortcuts wait.
type chordSource interface {
	Shortcut(mods ui.Modifiers, key ui.Key) bool
}

// pressed answers a mod chord on Ctrl or ⌘ (Super) alike, on every
// platform, as matchesShortcut does; ui.Cmd alone would take only the
// host's own.
func pressed(src chordSource, id shortcutID) bool {
	s := shortcuts[id]
	if s.mod {
		if src.Shortcut(ui.Ctrl, s.key) || src.Shortcut(ui.Super, s.key) {
			return true
		}
		// matchesShortcut compares the key upper-cased and never asks about
		// Shift, so a letter chord fires with it held. Shift turns "." and
		// "," into ">" and "<", which never matched.
		if c := s.cap; len(c) == 1 && c[0] >= 'A' && c[0] <= 'Z' {
			return src.Shortcut(ui.Ctrl|ui.Shift, s.key) || src.Shortcut(ui.Super|ui.Shift, s.key)
		}
		return false
	}
	return src.Shortcut(0, s.key)
}

// bare answers a key the keymap takes unchorded. The web handler stands
// those down for meta, ctrl and alt only (`if (e.metaKey || e.ctrlKey ||
// e.altKey) return;`), so Shift passes: Shift+N is "N", which is Next, and
// Shift with Space, the arrows or Escape leaves e.key what it was. MyGo's
// Shortcut matches its modifiers exactly, so each is asked both ways
// (aria.fm-i24e.19.47).
func bare(src chordSource, key ui.Key) bool {
	return src.Shortcut(0, key) || src.Shortcut(ui.Shift, key)
}

// arrow is bare for the seek keys, less v0.8.2's "a focused slider does
// own its arrow keys" guard. MyGo's slider takes a plain arrow before the
// window sees it, which is that guard; it leaves a shifted one, so the
// keymap stands down for it itself.
func (s *Shell) arrow(key ui.Key) bool {
	c := ui.Current()
	// TODO(mygo 1.0):  (left as it is: the if has an init, an else, or leaves the function)
	// TODO(mygo 1.0): c.Shortcut(mods, key) is gone: use ui.Shortcut(mods, key, func() { … })
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	if c.Shortcut(0, key) {
		return true
	}
	return c.Shortcut(ui.Shift, key) && !s.seekBox.Focused() && !s.volumeBox.Focused()
}

// keymap is useGlobalShortcuts' handler. The order of its guards is the
// behavior: the chords that fire even while typing, then Escape's precedence
// over the overlays, then the bare transport keys (aria.fm-3j7i).
//
// Two of v0.8.2's guards have no code here. A focused control that takes text
// swallows bare keys on its own in MyGo — Context.Shortcut skips a key the
// focus handled — so neither the TYPING_INPUT_TYPES allowlist nor the
// focused-slider arrow guard has anything to do.
func (s *Shell) keymap() {
	c := ui.Current()
	if !s.acct.signedIn {
		return
	}
	// Asked before the guards below: a press they stand down is still a
	// press the latch has to have seen.
	space := s.spaceToggles()
	if s.overlayChords() {
		return
	}
	// While the palette is open it owns the keyboard. Its modal already
	// holds the window's shortcuts back; this says so where v0.8.2 did.
	if s.paletteOpen {
		return
	}
	if pressed(scPreferences) {
		s.preferencesOpen = !s.preferencesOpen
		return
	}
	// Ctrl or ⌘ with ↑ and ↓ is the volume, a wheel notch a press, and
	// goes out at once as the wheel's does (aria.fm-0hrx.3). It works over
	// Preferences and the queue as the bar's slider does; a focused
	// slider or text field takes its own arrows before the window sees
	// them. They are not rows of the shortcuts table: that is the 0.8.x
	// app's SHORTCUTS, which had neither.
	if up, down := modArrow(ui.KeyUp), modArrow(ui.KeyDown); up != down {
		step := float64(volumeWheelStep)
		if down {
			step = -step
		}
		if v := min(100, max(0, s.st.volume+step)); v != s.st.volume {
			s.st.volume = v
			s.sendVolume()
		}
		return
	}
	// Alt+Left goes back, but not while an overlay hides the page.
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	if c.Shortcut(ui.Alt, ui.KeyLeft) && s.nav.canBack() && !s.overlaid() {
		s.nav.back()
		return
	}
	// Alt+Right goes forward again, under the same rule (aria.fm-0hrx.11).
	if c.Shortcut(ui.Alt, ui.KeyRight) && s.nav.canForward() && !s.overlaid() {
		s.nav.forward()
		return
	}
	// Alt+Shift+D is the devices panel, the chord the approved frame gives
	// it (aria.fm-0hrx.5). Like the volume's it is no row of the table.
	// TODO(mygo 1.0):  (left as it is: the if has an init, an else, or leaves the function)
	// TODO(mygo 1.0): c.Shortcut(mods, key) is gone: use ui.Shortcut(mods, key, func() { … })
	if c.Shortcut(ui.Alt|ui.Shift, ui.KeyD) {
		s.togglePanel(panelDevices)
		return
	}
	// The compact bar's More sheet takes Escape before anything else does,
	// and alone: NowPlayingBar's listener captures the key and stops it, or
	// the press would also close lyrics or pop the page under the sheet
	// (aria.fm-i24e.19.18). Like that listener it goes by the open state,
	// not by whether the sheet is drawn.
	if s.moreOpen && bare(ui.KeyEscape) {
		s.moreOpen = false
		return
	}
	// Lyrics takes Escape before the nav stack, except under overlays that
	// handle Escape themselves, so one press never closes two things
	// (aria.fm-df1h).
	if bare(ui.KeyEscape) && !s.menu.open && !s.dates.open && !s.preferencesOpen && !s.whatsNewOpen() {
		switch {
		case s.lyricsOpen:
			s.closeLyrics()
		case s.nav.canBack() && s.openPanel() == "":
			s.nav.back()
		}
		return
	}
	if space {
		s.togglePlay()
	}
	// No seek or skip while the transport is parked (aria.fm-ry1t).
	if s.parked() {
		return
	}
	if t := s.st.track; t != nil {
		if s.arrow(ui.KeyLeft) {
			s.seekTo(max(0, s.st.positionMs(c.Now())-5000), c.Now())
		}
		if s.arrow(ui.KeyRight) {
			s.seekTo(min(t.DurationMs, s.st.positionMs(c.Now())+5000), c.Now())
		}
	}
	if bare(ui.KeyN) {
		s.runQuiet("next", s.b.Next)
	}
	if bare(ui.KeyP) {
		s.runQuiet("previous", s.b.Previous)
	}
}

// modArrow is an arrow pressed with Ctrl or ⌘ and nothing else, either of
// which answers on every platform, as pressed has it for the chords.
func modArrow(key ui.Key) bool {
	c := ui.Current()
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	return c.Shortcut(ui.Ctrl, key) || c.Shortcut(ui.Super, key)
}

// spaceLatch is useGlobalShortcuts' `if (e.repeat) break`: one toggle per
// press of Space, however long it is held (aria.fm-i24e.19.17).
//
// The web reads the repeat off the event. MyGo v0.7.3 gives a shortcut
// neither that flag (the Linux surface never sets it; the engine drops it
// for shortcuts on the others) nor the key going up, which reaches only a
// focused element that handles its own input. All the keymap sees of a held
// key is its presses, so a repeat is told by when it comes: a keyboard's
// repeats follow one another by its repeat interval, far closer than a hand
// presses twice, and the first of them follows the press by its repeat
// delay.
//
//   - A press within spaceRepeatGap of the last one is a repeat, and is
//     dropped.
//   - A press within spaceRepeatDelay of the last one may be a new press or
//     a held key's first repeat, which only what follows can tell: it is
//     held back for spaceRepeatGap, dropped if a repeat follows it, and
//     toggles if none does.
//   - Any other press toggles at once.
//
// So a deliberate second press soon after the first lands spaceRepeatGap
// late, and a keyboard set to repeat slower than that still toggles on each
// repeat, as every keyboard did before.
type spaceLatch struct {
	// last is the last press of Space, of either kind; pending is when a
	// held-back press toggles, zero with none.
	last, pending time.Time
}

const (
	// spaceRepeatGap is longer than the repeat interval of a keyboard at
	// its desktop's default (25 to 33ms on Linux and Windows, 90ms on
	// macOS) and shorter than two presses of a hand.
	spaceRepeatGap = 120 * time.Millisecond
	// spaceRepeatDelay is the longest repeat delay a desktop offers (2s on
	// GNOME, 1.8s on macOS, 1s on Windows).
	spaceRepeatDelay = 2 * time.Second
)

// press takes a press of Space at now and reports whether it toggles at
// once.
func (l *spaceLatch) press(now time.Time) bool {
	gap := now.Sub(l.last)
	first := l.last.IsZero()
	l.last, l.pending = now, time.Time{}
	switch {
	case first || gap > spaceRepeatDelay:
		return true
	case gap > spaceRepeatGap:
		l.pending = now.Add(spaceRepeatGap)
	}
	return false
}

// due reports, once, that a held-back press has waited out the repeat it
// might have been.
func (l *spaceLatch) due(now time.Time) bool {
	if l.pending.IsZero() || now.Before(l.pending) {
		return false
	}
	l.pending = time.Time{}
	return true
}

// wait is how long a held-back press has left, zero with none.
func (l *spaceLatch) wait(now time.Time) time.Duration {
	if l.pending.IsZero() {
		return 0
	}
	return max(l.pending.Sub(now), time.Nanosecond)
}

// spaceToggles reports whether Space toggles playback this frame: a press
// that is nobody's repeat, or one held back whose wait is over, for which
// it asks for the frame.
func (s *Shell) spaceToggles() bool {
	c := ui.Current()
	now := c.Now()
	toggles := s.space.due(now)
	if s.spacePressed && s.space.press(now) {
		toggles = true
	}
	if left := s.space.wait(now); left > 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(left)
	}
	return toggles
}

// overlayChords are the four chords that fire wherever the keyboard is, the
// palette included: they sat above the typing guard in v0.8.2's handler, and
// the palette advertises three of them, so they have to work while it is
// open. src is the window outside the palette and its panel within.
func (s *Shell) overlayChords(src chordSource) bool {
	switch {
	case pressed(src, scPalette):
		if !s.preferencesOpen && !s.whatsNewOpen() {
			s.paletteOpen = !s.paletteOpen
		}
	case pressed(src, scLibrary):
		s.paletteOpen = false
		s.lyricsOpen = false
		s.nav.reset("library")
	case pressed(src, scQueue):
		s.paletteOpen = false
		s.togglePanel(panelQueue)
	case pressed(src, scLikeCurrent):
		// Liked Songs membership for the PLAYING track.
		if t := s.st.track; t != nil && t.ID != "" {
			s.toggleSaved(libTrack, t.ID, "") // runQuiet, as v0.8.2's

		}
	default:
		return false
	}
	return true
}

// overlaid reports whether an overlay is hiding the page, which Alt+Left and
// Escape both wait for.
func (s *Shell) overlaid() bool {
	return s.preferencesOpen || s.whatsNewOpen() || s.lyricsOpen || s.openPanel() != ""
}

// seekTo is the keymap's seek, which lands the bar's clock on the new
// position at once, as the seek line's own commit does (motion.go).
func (s *Shell) seekTo(ms int, now time.Time) {
	s.st.clk = s.st.clk.seekTo(float64(ms), now, float64(s.st.durationMs()))
	s.runQuiet("seek", func() error { return s.b.Seek(ms) })
}

// hintPrefs is lib/hintPrefs.ts: when the hotkey caps show. "hold" is the
// default — always-on caps made the sidebar read as a keyboard manual.
type hintPrefs struct {
	mode string // "always" | "hold" | "never"
	// set is true once the stored value has been read or Preferences has
	// chosen one, so the seed below happens once and never overwrites a
	// choice made since.
	set bool
}

// hintPrefs is the live mode every KeyCaps reads. It seeds itself from the
// stored setting the first time that lands, as App.tsx seeds it at boot
// from GetSettings; Preferences sets it after that.
func (s *Shell) hintPrefs() *hintPrefs {
	p := featureState(s, "hint-prefs", func() *hintPrefs { return &hintPrefs{mode: "hold"} })
	if !p.set {
		cfg, done, err := load(s, "settings", func(b Backend) (settings.Settings, error) {
			return b.GetSettings(), nil
		})
		if done && err == nil {
			p.mode, p.set = hintMode(cfg.UI.HotkeyHints), true
		}
	}
	return p
}

// setHintMode applies a Preferences change; an unknown value normalizes to
// the default, as hintMode reads it.
func (s *Shell) setHintMode(m string) {
	p := s.hintPrefs()
	p.mode, p.set = hintMode(m), true
}

// hintsVisible is hintPrefs' of the same name. The hold modifier is ⌘ on
// macOS and Ctrl elsewhere, which is what ui.Cmd is, so Linux's Super never
// triggers hints. Hold mode can't teach an unchorded key (the library
// filter's "/"), so a chordless hint stays visible there.
func (s *Shell) hintsVisible(chordless bool) bool {
	c := ui.Current()
	mode := s.hintPrefs().mode
	if chordless {
		return mode != "never"
	}
	return mode == "always" || (mode == "hold" && c.Modifiers()&ui.Cmd != 0)
}

// keyCaps is KeyCaps.tsx: hotkey caps in the Linear/Notion grammar, each key
// its own cap with a quiet "+" between. The keys come from the shared table,
// so a hint always names the chord the keymap answers. The TSX pushes them
// right with ml-auto; here the caller places a ui.Spacer, as the row it sits
// in decides.
// It returns the row it drew, so a caller can fade it as the library
// filter's does; a hidden hint is the zero element, which takes the same
// calls and draws nothing.
func (s *Shell) keyCaps(key string, id shortcutID) ui.Element {
	sc := shortcuts[id]
	if !s.hintsVisible(!sc.mod) {
		return ui.Element{}
	}
	k := &s.k
	keys := []string{sc.cap}
	if sc.mod {
		keys = []string{modKeyName(), sc.cap}
	}
	return ui.Row().Key(key).Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, name := range keys {
			if i > 0 {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				text10.on(ui.Text("+")).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.5)))
			}
			// The background is translucent foreground, not a fixed gray: a
			// solid gray reads sunken on a selected row's lighter accent.
			// MinWidth keeps single-character keys rectangular.
			// TODO(mygo 1.0): .Background(theme.WithAlpha(k.Foreground, 0.05)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			text10.on(ui.Text(name).Key(i).Style(style.MinWidth(18), style.Padding(0, 4, 0, 4), style.Radius(rounded), style.TextAlign(style.Center), style.Background(theme.WithAlpha(k.Foreground, 0.05)), style.BorderWidth(1), style.BorderColor(k.Border), style.Font(fontMono))).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.7)))
		}
	})
}
