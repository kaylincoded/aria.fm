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

// keyPress is a key with exactly these modifiers, as a shortcut takes it.
type keyPress struct {
	mods ui.Modifiers
	key  ui.Key
}

// chordPresses are the presses a row of the table fires on: a mod chord on
// Ctrl or ⌘ (Super) alike, on every platform, as matchesShortcut does;
// ui.Cmd alone would take only the host's own.
func chordPresses(id shortcutID) []keyPress {
	s := shortcuts[id]
	if !s.mod {
		return []keyPress{{0, s.key}}
	}
	out := []keyPress{{ui.Ctrl, s.key}, {ui.Super, s.key}}
	// matchesShortcut compares the key upper-cased and never asks about
	// Shift, so a letter chord fires with it held. Shift turns "." and ","
	// into ">" and "<", which never matched.
	if c := s.cap; len(c) == 1 && c[0] >= 'A' && c[0] <= 'Z' {
		out = append(out, keyPress{ui.Ctrl | ui.Shift, s.key}, keyPress{ui.Super | ui.Shift, s.key})
	}
	return out
}

// barePresses are the presses of a key the keymap takes unchorded. The web
// handler stands those down for meta, ctrl and alt only (`if (e.metaKey ||
// e.ctrlKey || e.altKey) return;`), so Shift passes: Shift+N is "N", which
// is Next, and Shift with Space, the arrows or Escape leaves e.key what it
// was. MyGo's Shortcut matches its modifiers exactly, so each is taken both
// ways (aria.fm-i24e.19.47).
func barePresses(key ui.Key) []keyPress { return []keyPress{{0, key}, {ui.Shift, key}} }

// chordSource is what a chord is asked of: a press, as the tests make one.
type chordSource interface {
	Shortcut(mods ui.Modifiers, key ui.Key) bool
}

// pressed reports whether src is one of the presses id fires on.
func pressed(src chordSource, id shortcutID) bool {
	for _, p := range chordPresses(id) {
		if src.Shortcut(p.mods, p.key) {
			return true
		}
	}
	return false
}

// shortcutBinder gives a key a handler: ui.Shortcut for the window, or
// onElement's for the keys of an element and what is inside it, as the
// palette's modal, where the window's shortcuts wait.
type shortcutBinder func(mods ui.Modifiers, key ui.Key, fn func())

// onElement binds keys pressed while the focus is inside el.
func onElement(el ui.Element) shortcutBinder {
	return func(mods ui.Modifiers, key ui.Key, fn func()) { el.OnShortcut(mods, key, fn) }
}

// bindPresses gives each of presses fn.
func bindPresses(on shortcutBinder, presses []keyPress, fn func()) {
	for _, p := range presses {
		on(p.mods, p.key, fn)
	}
}

// onChord binds the presses of a row of the table, as KeyCaps names them:
// the library filter's "/" is bound this way (page_library.go).
func onChord(on shortcutBinder, id shortcutID, fn func()) { bindPresses(on, chordPresses(id), fn) }

// keymap is useGlobalShortcuts' handler. The order of its guards is the
// behavior: the chords that fire even while typing, then Escape's precedence
// over the overlays, then the bare transport keys (aria.fm-3j7i). The root
// calls it once; each key is its own window shortcut, whose handler asks the
// guards that stood before it in v0.8.2's one handler (aria.fm-gt8g).
//
// Two of v0.8.2's guards have no code here. A focused control that takes text
// swallows bare keys on its own in MyGo — a window's Shortcut leaves the
// keys that type to a field taking text — so neither the TYPING_INPUT_TYPES
// allowlist nor the focused-slider arrow guard has anything to do.
func (s *Shell) keymap() {
	// Signed out the 0.8.x app bound no keys at all.
	window := func(mods ui.Modifiers, key ui.Key, fn func()) {
		ui.Shortcut(mods, key, func() {
			if s.acct.signedIn {
				fn()
			}
		})
	}
	s.overlayChords(window)
	// While the palette is open it owns the keyboard. Its modal already
	// holds the window's shortcuts back; this says so where v0.8.2 did.
	on := func(presses []keyPress, fn func()) {
		bindPresses(window, presses, s.act(func() {
			if !s.paletteOpen {
				fn()
			}
		}))
	}
	s.dialogKeys(on)
	// Alt+Left goes back, but not while an overlay hides the page.
	on([]keyPress{{ui.Alt, ui.KeyLeft}}, func() {
		if s.nav.canBack() && !s.overlaid() {
			s.nav.back()
		}
	})
	// Alt+Right goes forward again, under the same rule (aria.fm-0hrx.11).
	on([]keyPress{{ui.Alt, ui.KeyRight}}, func() {
		if s.nav.canForward() && !s.overlaid() {
			s.nav.forward()
		}
	})
	// Alt+Shift+D is the devices panel, the chord the approved frame gives
	// it (aria.fm-0hrx.5). Like the volume's it is no row of the table.
	on([]keyPress{{ui.Alt | ui.Shift, ui.KeyD}}, func() {
		s.togglePanel(panelDevices)
	})
	on(barePresses(ui.KeyEscape), func() {
		// The compact bar's More sheet takes Escape before anything else
		// does, and alone: NowPlayingBar's listener captures the key and
		// stops it, or the press would also close lyrics or pop the page
		// under the sheet (aria.fm-i24e.19.18). Like that listener it goes
		// by the open state, not by whether the sheet is drawn.
		if s.moreOpen {
			s.moreOpen = false
			return
		}
		// Lyrics takes Escape before the nav stack, except under overlays
		// that handle Escape themselves, so one press never closes two
		// things (aria.fm-df1h).
		if s.menu.open || s.dates.open || s.preferencesOpen || s.whatsNewOpen() {
			return
		}
		switch {
		case s.lyricsOpen:
			s.closeLyrics()
		case s.openPanel() != "":
			// A side panel lies over the page: it is what is on top, so it
			// closes and the page stays (aria.fm-tjtm).
			s.showPanel("")
		case s.nav.canBack():
			s.nav.back()
		}
	})
	// No seek or skip while the transport is parked (aria.fm-ry1t).
	transport := func(presses []keyPress, fn func()) {
		on(presses, func() {
			if !s.parked() {
				fn()
			}
		})
	}
	seek := func(by int) func() {
		return func() {
			t := s.st.track
			if t == nil {
				return
			}
			now := ui.Current().Now()
			s.seekTo(min(t.DurationMs, max(0, s.st.positionMs(now)+by)), now)
		}
	}
	s.arrow(ui.KeyLeft, transport, seek(-5000))
	s.arrow(ui.KeyRight, transport, seek(5000))
	transport(barePresses(ui.KeyN), func() { s.runQuiet("next", s.b.Next) })
	transport(barePresses(ui.KeyP), func() { s.runQuiet("previous", s.b.Previous) })
}

// arrow binds a seek key as bare does, less v0.8.2's "a focused slider
// does own its arrow keys" guard. MyGo's slider takes a plain arrow before
// the window sees it, which is that guard; it leaves a shifted one, so the
// keymap stands down for it itself.
func (s *Shell) arrow(key ui.Key, take func([]keyPress, func()), fn func()) {
	take([]keyPress{{0, key}}, fn)
	take([]keyPress{{ui.Shift, key}}, func() {
		if !s.seekBox.Focused() && !s.volumeBox.Focused() {
			fn()
		}
	})
}

// modArrow is an arrow pressed with Ctrl or ⌘ and nothing else, either of
// which answers on every platform, as the chords' presses have it.
func modArrow(key ui.Key) []keyPress { return []keyPress{{ui.Ctrl, key}, {ui.Super, key}} }

// spaceKey claims Space on the root, an element around every focus, so it
// reaches no focused button or slider, and on the window for when nothing
// has the focus: the transport's wherever the focus is. A field taking text
// still types it. Only signed in: signed out the root leaves the key to the
// stage's focused button (aria.fm-i24e.19.47). s.spacePressed is set while
// the press is handled, as bare(root, ui.KeySpace) set it for the frame.
func (s *Shell) spaceKey(root ui.Element) {
	c := ui.Current()
	if s.windowOpening {
		s.windowOpening = false
		s.spaceFrom = c.Now().Add(spaceOpenGrace)
	}
	press := s.act(func() {
		s.spacePressed = true
		s.pressSpace()
		s.spacePressed = false
	})
	root.OnKey(func(k ui.KeyEvent) bool {
		if k.Key != ui.KeySpace || k.Mods != 0 && k.Mods != ui.Shift || !s.acct.signedIn || c.FocusTakesText() {
			return false
		}
		press()
		return true
	})
	bindPresses(ui.Shortcut, barePresses(ui.KeySpace), func() {
		if s.acct.signedIn {
			press()
		}
	})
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

// spaceOpenGrace is how long a window that has just opened ignores Space. It
// takes the keyboard as it opens, so a space being typed in another app
// lands here and would start the music (aria.fm-se5c).
const spaceOpenGrace = time.Second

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

// pressSpace takes a press of Space: it toggles playback at once if it is
// nobody's repeat, and a press held back toggles once its wait is over, if
// no repeat came in it. The latch sees every press, even one the palette
// stands down.
func (s *Shell) pressSpace() {
	c := ui.Current()
	now := c.Now()
	if now.Before(s.spaceFrom) {
		// Seen, so that a key held past the grace is still a repeat, and
		// never held back to toggle once the grace is over.
		s.space.press(now)
		s.space.pending = time.Time{}
		return
	}
	if s.space.press(now) && !s.paletteOpen {
		s.togglePlay()
	}
	if left := s.space.wait(now); left > 0 {
		c.After(left, s.act(func() {
			if s.space.due(ui.Current().Now()) && s.acct.signedIn && !s.paletteOpen {
				s.togglePlay()
			}
		}))
	}
}

// overlayChords are the four chords that fire wherever the keyboard is, the
// palette included: they sat above the typing guard in v0.8.2's handler, and
// the palette advertises three of them, so they have to work while it is
// open. on binds them on the window outside the palette (keymap) and on its
// panel within (onElement).
func (s *Shell) overlayChords(on shortcutBinder) {
	onChord(on, scPalette, s.act(func() {
		if !s.preferencesOpen && !s.whatsNewOpen() {
			s.paletteOpen = !s.paletteOpen
		}
	}))
	onChord(on, scLibrary, s.act(func() {
		s.paletteOpen = false
		s.lyricsOpen = false
		s.nav.reset("library")
	}))
	onChord(on, scQueue, s.act(func() {
		s.paletteOpen = false
		s.togglePanel(panelQueue)
	}))
	onChord(on, scLikeCurrent, s.act(func() {
		// Liked Songs membership for the PLAYING track.
		if t := s.st.track; t != nil && t.ID != "" {
			s.toggleSaved(likeKind(t), t.ID, "") // runQuiet, as v0.8.2's
		}
	}))
}

// dialogKeys are the window's keys that answer over Preferences and the
// report dialog as over the page. Those are modal (aria.fm-qt5w), and under
// a modal the window's shortcuts wait, so each binds these inside itself
// too (modalKeys); the window binds them for the page.
func (s *Shell) dialogKeys(on func([]keyPress, func())) {
	on(chordPresses(scPreferences), func() {
		s.preferencesOpen = !s.preferencesOpen
	})
	// Ctrl or ⌘ with ↑ and ↓ is the volume, a wheel notch a press, and
	// goes out at once as the wheel's does (aria.fm-0hrx.3). It works over
	// Preferences and the queue as the bar's slider does; a focused
	// slider or text field takes its own arrows before the window sees
	// them. They are not rows of the shortcuts table: that is the 0.8.x
	// app's SHORTCUTS, which had neither.
	volume := func(step float64) func() {
		return func() {
			if v := min(100, max(0, s.st.volume+step)); v != s.st.volume {
				s.st.volume = v
				s.sendVolume()
			}
		}
	}
	on(modArrow(ui.KeyUp), volume(volumeWheelStep))
	on(modArrow(ui.KeyDown), volume(-volumeWheelStep))
	// F6 takes the focus to the newest toast, where Tab does not go, so its
	// action can be reached before it leaves (aria.fm-lyq1). F6 is the
	// desktop's key for the next region of a window.
	on([]keyPress{{0, ui.KeyF6}}, func() { s.focusToast() })
}

// modalKeys binds, inside a modal dialog's backdrop, the window's keys
// that answer over it: the chords that fire wherever the keyboard is, and
// dialogKeys.
func (s *Shell) modalKeys(modal ui.Element) {
	s.overlayChords(onElement(modal))
	s.dialogKeys(func(presses []keyPress, fn func()) {
		bindPresses(onElement(modal), presses, s.act(fn))
	})
}

// overlaid reports whether an overlay is hiding the page, which Alt+Left and
// Escape both wait for.
func (s *Shell) overlaid() bool {
	return s.preferencesOpen || s.whatsNewOpen() || s.lyricsOpen || (s.openPanel() != "" && !s.docked())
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
// filter's "/"), so a chordless hint stays visible there. It reads the
// modifiers held and Shell state, so it is read in a binding.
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
// filter's does; while the hint is hidden the row is too, taking no room
// and drawing nothing, and it shows again as the hint mode or the held
// modifier says (aria.fm-gt8g).
func (s *Shell) keyCaps(key string, id shortcutID) ui.Element {
	sc := shortcuts[id]
	k := &s.k
	keys := []string{sc.cap}
	if sc.mod {
		keys = []string{modKeyName(), sc.cap}
	}
	return ui.Row().Key(key).Style(style.Gap(4), style.Align(style.Center)).Hidden(s.when(func() bool { return !s.hintsVisible(!sc.mod) })).Children(func() {
		for i, name := range keys {
			if i > 0 {
				text10.on(ui.Text("+")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.5) })))
			}
			// The background is translucent foreground, not a fixed gray: a
			// solid gray reads sunken on a selected row's lighter accent.
			// MinWidth keeps single-character keys rectangular.
			text10.on(ui.Text(name).Key(i).Style(style.MinWidth(18), style.Padding(0, 4, 0, 4), style.Radius(rounded), style.TextAlign(style.Center),
				style.Background(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.05) })), style.BorderWidth(1),
				style.BorderColor(s.color(func() style.Color { return k.Border })))).Style(style.Font(fontMono)).
				Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.7) })))
		}
	})
}

// keepsPresses has panel, a dialog over a scrim that closes it, take the
// presses that land on nothing in it. An element that asks for no pointer
// lets them through to what is under it, so a press just beside a switch
// closed Preferences (aria.fm-o8hf). It asks by following the pointer and
// not by a click, which would make it a button to assistive technology.
func keepsPresses(panel ui.Element) ui.Element { return panel.OnHover(func(bool) {}) }
