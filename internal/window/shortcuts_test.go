package window

import (
	"aria.fm/internal/webapi"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
)

// The keymap, key by key (lib/useGlobalShortcuts.ts).

func TestSpaceTogglesPlayback(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	tt.Key(0, ui.KeySpace)
	settle(tt)
	if got := next(t, calls); got != "pause" || s.st.playing {
		t.Errorf("Space: call %q, playing %v", got, s.st.playing)
	}
	// A second press, not the first one held: the keymap is given neither
	// the key going up nor its repeat flag, so it tells the two apart by
	// when they come, and the tester's clock stands still between presses
	// (aria.fm-i24e.19.17; TestSpacePressedTwiceTogglesTwice has the press
	// that comes sooner).
	tt.Advance(spaceRepeatDelay + time.Second)
	tt.Key(0, ui.KeySpace)
	settle(tt)
	if got := next(t, calls); got != "play" || !s.st.playing {
		t.Errorf("Space again: call %q, playing %v", got, s.st.playing)
	}
}

func TestTransportKeys(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	tt.Key(0, ui.KeyN)
	settle(tt)
	if got := next(t, calls); got != "next" {
		t.Errorf("n called %q", got)
	}
	tt.Key(0, ui.KeyP)
	settle(tt)
	if got := next(t, calls); got != "previous" {
		t.Errorf("p called %q", got)
	}
	// The arrows seek five seconds either way, from where the clock is,
	// and the bar's own clock lands there at once.
	// The clock plays on between the presses (every tester step moves it
	// 16ms in mygo 1.0), so "from where the clock is" is the clock as it
	// stood before the press, read at the same instant (aria.fm-gt8g).
	before := s.st.clk
	tt.Key(0, ui.KeyLeft)
	settle(tt)
	now := testerNow(s, tt)
	at := int(before.read(now, float64(s.st.track.DurationMs)))
	if got, pos := next(t, calls), s.st.positionMs(now); got != "seek" || pos != at-5000 {
		t.Errorf("Left: call %q, position %d, want %d", got, pos, at-5000)
	}
	tt.Key(0, ui.KeyRight)
	settle(tt)
	now = testerNow(s, tt)
	at = int(before.read(now, float64(s.st.track.DurationMs)))
	if got, pos := next(t, calls), s.st.positionMs(now); got != "seek" || pos != at {
		t.Errorf("Right: call %q, position %d, want %d", got, pos, at)
	}
}

// Ctrl+S is Liked Songs membership for the PLAYING track, whatever the page
// shows; Ctrl+, opens Preferences.
func TestLikeCurrentAndPreferencesChords(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	id := s.st.track.ID
	if saved, _ := s.isSaved(libTrack, id); !saved {
		t.Fatalf("the fixture's playing track isn't saved")
	}
	tt.Key(ui.Cmd, ui.KeyS)
	settle(tt)
	if got := next(t, calls); got != "unlike" {
		t.Errorf("Ctrl+S called %q", got)
	}
	if saved, _ := s.isSaved(libTrack, id); saved {
		t.Error("the playing track is still saved")
	}
	tt.Key(ui.Cmd, ui.KeyComma)
	settle(tt)
	if !s.preferencesOpen {
		t.Error("Ctrl+, didn't open Preferences")
	}
}

// Escape and Alt+Left pop the nav stack; neither does while an overlay is
// over the page.
func TestBackKeys(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.update(func() { s.navAlbum("al-1") })
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.nav.canBack() {
		t.Errorf("Escape left the stack at %+v", s.nav.current())
	}
	s.update(func() { s.navAlbum("al-1") })
	settle(tt)
	tt.Key(ui.Alt, ui.KeyLeft)
	settle(tt)
	if s.nav.canBack() {
		t.Errorf("Alt+Left left the stack at %+v", s.nav.current())
	}
	// The queue panel is over the page: it answers Escape itself.
	s.update(func() {
		s.navAlbum("al-1")
		s.queueOpen = true
	})
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if !s.nav.canBack() {
		t.Error("Escape popped the stack from under the queue panel")
	}
	if s.queueOpen {
		t.Error("Escape left the queue panel open (aria.fm-tjtm)")
	}
}

// "/" focuses the Library's filter, and the field then takes the key as
// text — which is the guard the 0.8.x app writes out as an editable-target check.
func TestFilterShortcut(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	if tt.Focused("Filter library") {
		t.Fatal("the filter had the focus before anything was pressed")
	}
	tt.Key(0, ui.KeySlash)
	settle(tt)
	if !tt.Focused("Filter library") {
		t.Fatalf("\"/\" didn't focus the filter: %q", tt.Texts())
	}
	tt.Type("/dark")
	settle(tt)
	if s.songs.filter != "/dark" {
		t.Errorf("the focused filter holds %q, so it didn't take the keys as text", s.songs.filter)
	}
}

// A field that takes text swallows the bare transport keys, so typing never
// pauses the music (aria.fm-yvdb).
func TestTypingSwallowsTransportKeys(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	tt.Key(0, ui.KeySlash)
	settle(tt)
	tt.Type("n p ")
	settle(tt)
	if !s.st.playing {
		t.Error("typing into the filter paused the music")
	}
	if s.songs.filter != "n p " {
		t.Errorf("the filter holds %q", s.songs.filter)
	}
}

// The hotkey-hint preference decides whether the caps show at all.
func TestHintModes(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	// The default is hold: the chorded caps wait for the modifier, and the
	// filter's unchorded "/" shows without one.
	if _, ok := tt.Find(modKeyName()); ok {
		t.Errorf("a chorded cap showed with no modifier held: %q", tt.Texts())
	}
	if _, ok := tt.Find("/"); !ok {
		t.Errorf("the filter's unchorded hint is missing: %q", tt.Texts())
	}
	s.update(func() { s.setHintMode("always") })
	settle(tt)
	if _, ok := tt.Find(modKeyName()); !ok {
		t.Errorf("always: no caps without the modifier: %q", tt.Texts())
	}
	s.update(func() { s.setHintMode("never") })
	settle(tt)
	if _, ok := tt.Find("/"); ok {
		t.Error("never: the unchorded hint still showed")
	}
	tt.HoldModifiers(ui.Cmd)
	settle(tt)
	if _, ok := tt.Find(modKeyName()); ok {
		t.Error("never: a cap showed with the modifier held")
	}
	tt.HoldModifiers(0)
	// An unknown mode normalizes to the default.
	s.update(func() { s.setHintMode("sideways") })
	settle(tt)
	if s.hintPrefs().mode != "hold" {
		t.Errorf("an unknown mode left %q", s.hintPrefs().mode)
	}
}

// While the palette is open the keymap stands down: it owns the keyboard.
func TestPaletteOwnsTheKeyboard(t *testing.T) {
	s, tt, _ := openPalette(t, 1280, 800, "")
	tt.Type(" n")
	settle(tt)
	tt.Advance(100 * time.Millisecond)
	if !s.st.playing {
		t.Error("a space typed into the palette paused the music")
	}
	if s.paletteState().query != " n" {
		t.Errorf("the palette's field holds %q", s.paletteState().query)
	}
}

// Parked, the transport keys stand down: the backend can't be reached, so
// seeking or skipping would be an order nothing can carry out
// (aria.fm-ry1t). Space still toggles — the 0.8.x app's handler doesn't gate it.
func TestParkedTransportKeysStandDown(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	s.update(func() {
		s.conn.reach = app.ReachStatePayload{State: app.ReachLost, LastOKUnixMs: ui.Current().Now().UnixMilli() - 12_000}
	})
	settle(tt)
	if !s.parked() {
		t.Fatal("the transport isn't parked")
	}
	// The clock plays on between presses: the position the keys must not
	// have moved is the clock as it stood, read at the same instant.
	before := s.st.clk
	for _, k := range []ui.Key{ui.KeyN, ui.KeyP, ui.KeyLeft, ui.KeyRight} {
		tt.Key(0, k)
	}
	settle(tt)
	select {
	case got := <-calls:
		t.Errorf("a parked transport key called %q", got)
	default:
	}
	now := testerNow(s, tt)
	at := int(before.read(now, float64(s.st.track.DurationMs)))
	if pos := s.st.positionMs(now); pos != at {
		t.Errorf("the position moved to %d from %d", pos, at)
	}
	tt.Key(0, ui.KeySpace)
	settle(tt)
	if got := next(t, calls); got != "pause" {
		t.Errorf("Space called %q while parked", got)
	}
}

// Preferences ▸ Hotkey hints is the one source the caps read: choosing a
// mode shows in the sidebar at once, without reopening anything.
func TestHintModeFollowsPreferences(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.update(func() { s.preferencesOpen = true })
	settle(tt)
	if err := tt.Click("Always"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	s.update(func() { s.preferencesOpen = false })
	settle(tt)
	if _, ok := tt.Find(modKeyName()); !ok {
		t.Errorf("always: the caps don't show with no modifier held: %q", tt.Texts())
	}
	s.update(func() { s.preferencesOpen = true })
	settle(tt)
	if err := tt.Click("Never"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	s.update(func() { s.preferencesOpen = false })
	settle(tt)
	if _, ok := tt.Find("/"); ok {
		t.Error("never: the filter's hint is still there")
	}
}

// The stored preference is read once, at boot: a listener who chose
// "always" sees the caps before opening Preferences at all.
func TestHintModeSeedsFromSettings(t *testing.T) {
	RegisterFonts()
	f := newFixture()
	f.GetSettings() // the fixture builds its settings on first ask
	f.settings.UI.HotkeyHints = "always"
	newFlight()
	s := newShell(f, func(fn func()) { testUpdates <- fn })
	testShell = s
	settlesFor(t)
	tt, start := newTesterNow(t, s.view, 1280, 800)
	fixtureOn(s, start, false)
	settle(tt)
	checksReactivity(t, tt)
	if _, ok := tt.Find(modKeyName()); !ok {
		t.Errorf("the stored mode wasn't read: %q", tt.Texts())
	}
	// And a choice made since is not overwritten by that seed.
	s.update(func() { s.setHintMode("never") })
	settle(tt)
	if _, ok := tt.Find("/"); ok {
		t.Error("the seed overwrote the mode chosen since")
	}
}

// What's New is an overlay the keymap waits for, as App.tsx's whatsNewOpen
// guards do: Ctrl/⌘+K doesn't open the palette over it, and neither
// Escape nor Alt+Left pops the page from under it.
func TestWhatsNewHoldsTheKeymap(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.update(func() { s.navAlbum("al-1") })
	settle(tt)
	s.update(func() { featureState(s, "whats-new", func() *whatsNew { return &whatsNew{} }).open = true })
	settle(tt)
	tt.Key(ui.Cmd, ui.KeyK)
	settle(tt)
	if s.paletteOpen {
		t.Error("Ctrl/⌘+K opened the palette over What's New")
	}
	tt.Key(ui.Alt, ui.KeyLeft)
	settle(tt)
	if !s.nav.canBack() {
		t.Error("Alt+Left popped the page from under What's New")
	}
}

// Ctrl/⌘+S runs through runQuiet, as the 0.8.x app's handler does: a failure
// toasts formatError's words alone, with no prefix.
func TestLikeCurrentFailureIsQuiet(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.b.(*fixture).failSave = &webapi.APIError{Status: 502, Message: "bad gateway"}
	tt.Key(ui.Cmd, ui.KeyS)
	settle(tt)
	if len(s.toasts.items) != 1 || s.toasts.items[0].msg != "Spotify is having a moment — try again in a sec." {
		t.Errorf("toasts %+v, want formatError's words alone", s.toasts.items)
	}
}

// lib/shortcuts.ts compares the key, upper-cased, and never Shift: Ctrl or
// ⌘ with Shift still fires a letter chord. Shift changes "." and ","
// themselves, so those never match with it.
func TestChordsIgnoreShift(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyK)
	settle(tt)
	if !s.paletteOpen {
		t.Error("Ctrl+Shift+K didn't open the palette")
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyL)
	settle(tt)
	if s.paletteOpen {
		t.Error("Ctrl+Shift+L didn't take the palette down for the Library")
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyPeriod)
	settle(tt)
	if s.queueOpen {
		t.Error("Ctrl+Shift+. opened the queue; Shift makes it >")
	}
}

// testerNow is the tester's clock now, read on the window's main thread as
// a handler reads it: mygo 1.0's Tester has no Now (aria.fm-gt8g). It runs
// one frame, so the clock moves 16ms first.
func testerNow(s *Shell, tt *ui.Tester) time.Time {
	var now time.Time
	s.post(func() { now = ui.Current().Now() })
	tt.Frame()
	return now
}

// Key priority in mygo 1.0 (aria.fm-gt8g). v0.11's Context.Shortcut gave a
// window key to the first caller in the frame's build, the root's keymap;
// 1.0's ui.Shortcut gives it to the last registered, so a page's or an
// overlay's window shortcut would beat the keymap. These pin each place
// Escape, Space and the arrows meet an overlay or a page to what v0.11
// did: one press acts once, on the thing on top.

// detailWith opens an album over the Library, then opens what over it.
func detailWith(t *testing.T, w int, open func(s *Shell)) (*Shell, *ui.Tester, chan string) {
	t.Helper()
	s, tt, calls := newTestShell(t, w, 800, false)
	s.update(func() { s.navAlbum("al-1") })
	settle(tt)
	if open != nil {
		s.update(func() { open(s) })
		settle(tt)
	}
	return s, tt, calls
}

// Escape closes the one thing on top, and only that: an overlay that
// answers Escape itself (Preferences, the palette, What's New, a context
// menu) takes it from the keymap, which would otherwise pop the page under
// it; the More sheet beats lyrics; lyrics beats the page.
func TestEscapeClosesOnlyWhatIsOnTop(t *testing.T) {
	for _, c := range []struct {
		name   string
		w      int
		open   func(s *Shell)
		closed func(s *Shell) bool
	}{
		{"preferences", 1280, func(s *Shell) { s.preferencesOpen = true }, func(s *Shell) bool { return !s.preferencesOpen }},
		{"palette", 1280, func(s *Shell) { s.paletteOpen = true }, func(s *Shell) bool { return !s.paletteOpen }},
		{"whats-new", 1280, func(s *Shell) { featureState(s, "whats-new", func() *whatsNew { return &whatsNew{} }).open = true },
			func(s *Shell) bool { return !s.whatsNewOpen() }},
		{"lyrics", 1280, func(s *Shell) { s.lyricsOpen = true }, func(s *Shell) bool { return !s.lyricsOpen }},
		{"more-over-lyrics", 420, func(s *Shell) { s.lyricsOpen, s.moreOpen = true, true },
			func(s *Shell) bool { return !s.moreOpen && s.lyricsOpen }},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, tt, _ := detailWith(t, c.w, c.open)
			if c.closed(s) {
				t.Fatalf("%s isn't open", c.name)
			}
			tt.Key(0, ui.KeyEscape)
			settle(tt)
			if !c.closed(s) {
				t.Errorf("Escape left %s open", c.name)
			}
			if !s.nav.canBack() {
				t.Errorf("Escape over %s also popped the page", c.name)
			}
		})
	}
	t.Run("context-menu", func(t *testing.T) {
		s, tt, _ := detailWith(t, 1280, nil)
		if err := tt.RightClick("Midnight Lucidity"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if !s.menu.open {
			t.Fatal("no menu")
		}
		tt.Key(0, ui.KeyEscape)
		settle(tt)
		if s.menu.open || !s.nav.canBack() {
			t.Errorf("Escape over the menu: menu open %v, page kept %v; want the menu closed alone", s.menu.open, s.nav.canBack())
		}
	})
}

// Space is the transport's over a focused button, which it does not press,
// as the root claimed it in v0.11 (aria.fm-i24e.19.47).
func TestSpaceOverAFocusedButtonToggles(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	if err := tt.Focus("Toggle queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	drain(calls)
	tt.Key(0, ui.KeySpace)
	settle(tt)
	if got := pbQuiet(calls); !hasCall(got, "pause") || s.st.playing {
		t.Errorf("Space on a focused button called %q, playing %v; want the transport's pause", got, s.st.playing)
	}
	if s.queueOpen {
		t.Error("Space pressed the focused button too")
	}
}

// The arrows go to what has them before the keymap's seek: a focused
// volume slider, an open context menu, the palette's list, the focused
// sidebar edge. None of them seeks.
func TestArrowsGoToWhatHasThemBeforeTheSeek(t *testing.T) {
	seeks := func(t *testing.T, s *Shell) *pbSeeks {
		rec := &pbSeeks{Backend: s.b}
		s.b = rec
		return rec
	}
	t.Run("volume", func(t *testing.T) {
		s, tt, calls := newTestShell(t, 1280, 800, false)
		rec := seeks(t, s)
		if err := tt.Focus("Volume"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		vol := s.st.volume
		tt.Key(0, ui.KeyLeft)
		settle(tt)
		pbQuiet(calls)
		if len(rec.seeks) != 0 || s.st.volume >= vol {
			t.Errorf("← on the volume: seeks %v, volume %v from %v", rec.seeks, s.st.volume, vol)
		}
	})
	t.Run("menu", func(t *testing.T) {
		s, tt, calls := newTestShell(t, 1280, 800, false)
		rec := seeks(t, s)
		if err := tt.RightClick("Midnight Lucidity"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		for _, k := range []ui.Key{ui.KeyDown, ui.KeyUp, ui.KeyDown} {
			tt.Key(0, k)
			settle(tt)
		}
		pbQuiet(calls)
		if len(rec.seeks) != 0 || !s.menu.open {
			t.Errorf("↑ and ↓ over a context menu: seeks %v, menu open %v", rec.seeks, s.menu.open)
		}
		// ← and → are the menu's only while it has a submenu to open or
		// close; on a row without one they are the keymap's, as v0.11's
		// menuKeys and ContextMenu.tsx leave them (PARITY.md).
		if cur := s.menu.items[s.menu.active]; cur.submenu != nil {
			t.Fatalf("the active row %q has a submenu", cur.label)
		}
		tt.Key(0, ui.KeyRight)
		settle(tt)
		tt.Key(0, ui.KeyLeft)
		settle(tt)
		pbQuiet(calls)
		if len(rec.seeks) != 2 {
			t.Errorf("→ and ← on a menu row without a submenu sent seeks %v; v0.11: both seek", rec.seeks)
		}
	})
	// On a row with a submenu → opens it and ← closes it, and neither
	// seeks: the menu's handler wins, as v0.11's did (PARITY.md).
	t.Run("submenu", func(t *testing.T) {
		s, tt, calls := newTestShell(t, 1280, 800, false)
		rec := seeks(t, s)
		if err := tt.RightClick("Midnight Lucidity"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		found := false
		for range len(s.menu.items) {
			tt.Key(0, ui.KeyDown)
			settle(tt)
			if a := s.menu.active; a >= 0 && s.menu.items[a].submenu != nil {
				found = true
				break
			}
		}
		if !found {
			t.Fatal("no row with a submenu")
		}
		pbQuiet(calls)
		tt.Key(0, ui.KeyRight)
		settle(tt)
		if s.menu.sub < 0 {
			t.Error("→ didn't open the submenu")
		}
		tt.Key(0, ui.KeyLeft)
		settle(tt)
		pbQuiet(calls)
		if s.menu.sub >= 0 || !s.menu.open || len(rec.seeks) != 0 {
			t.Errorf("← after →: submenu %d, menu open %v, seeks %v; want the submenu closed and no seek", s.menu.sub, s.menu.open, rec.seeks)
		}
	})
	t.Run("palette", func(t *testing.T) {
		s, tt, calls := openPalette(t, 1280, 800, "")
		rec := seeks(t, s)
		for _, k := range []ui.Key{ui.KeyDown, ui.KeyLeft, ui.KeyRight, ui.KeyUp} {
			tt.Key(0, k)
			settle(tt)
		}
		pbQuiet(calls)
		if len(rec.seeks) != 0 || !s.paletteOpen {
			t.Errorf("the arrows in the palette: seeks %v, open %v", rec.seeks, s.paletteOpen)
		}
	})
	t.Run("sidebar-edge", func(t *testing.T) {
		s, tt, calls := newTestShell(t, 1280, 800, false)
		rec := seeks(t, s)
		if err := tt.Focus("Resize sidebar"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		tt.Key(0, ui.KeyRight)
		settle(tt)
		pbQuiet(calls)
		if len(rec.seeks) != 0 || s.sidebarWide != sidebarW+sidebarStep {
			t.Errorf("→ on the edge: seeks %v, sidebar %v wide", rec.seeks, s.sidebarWide)
		}
	})
}

// Ctrl/⌘+, has two window shortcuts, the keymap's and Preferences' own
// (overlay_preferences.go). v0.11 gave the press to the first asked, 1.0
// to the last registered; either way one runs, so each press toggles once.
func TestPreferencesChordTogglesOncePerPress(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	for i, want := range []bool{true, false, true} {
		tt.Key(ui.Ctrl, ui.KeyComma)
		settle(tt)
		if s.preferencesOpen != want {
			t.Fatalf("press %d: Preferences open %v, want %v", i+1, s.preferencesOpen, want)
		}
	}
	tt.Key(ui.Super, ui.KeyComma)
	settle(tt)
	if s.preferencesOpen {
		t.Error("⌘+, didn't close Preferences")
	}
}

// A mouse's side buttons are the strip's Back and Forward: MyGo sends
// them as KeyBack and KeyForward, as it does a keyboard's own Back and
// Forward keys, and they wait for an overlay as Alt+Left and Alt+Right do
// (aria.fm-e0u8).
func TestSideButtonsGoBackAndForward(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.update(func() { s.navAlbum("al-1") })
	settle(tt)
	tt.Key(0, ui.KeyBack)
	settleMotion(tt)
	if got := s.nav.current(); got.kind != "library" || !s.nav.canForward() {
		t.Fatalf("the back button left %+v, ahead %+v", got, s.nav.ahead)
	}
	tt.Key(0, ui.KeyForward)
	settleMotion(tt)
	if got := s.nav.current(); got.kind != "album" || got.id != "al-1" || s.nav.canForward() {
		t.Fatalf("the forward button opened %+v", got)
	}
	// With nowhere to go they do nothing, as the dimmed buttons do.
	tt.Key(0, ui.KeyForward)
	settleMotion(tt)
	if got := s.nav.current(); got.kind != "album" {
		t.Errorf("the forward button with nothing ahead opened %+v", got)
	}
	// Preferences hides the page: neither button moves it from under.
	edit(s, tt, func() { s.preferencesOpen = true })
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if got := s.nav.current(); got.kind != "album" {
		t.Errorf("the back button under Preferences opened %+v", got)
	}
	edit(s, tt, func() { s.preferencesOpen = false })
	tt.Key(0, ui.KeyBack)
	settleMotion(tt)
	edit(s, tt, func() { s.preferencesOpen = true })
	tt.Key(0, ui.KeyForward)
	settle(tt)
	if got := s.nav.current(); got.kind != "library" {
		t.Errorf("the forward button under Preferences opened %+v", got)
	}
}
