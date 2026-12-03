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
	at := s.st.positionMs(tt.Now())
	tt.Key(0, ui.KeyLeft)
	settle(tt)
	if got, pos := next(t, calls), s.st.positionMs(tt.Now()); got != "seek" || pos != at-5000 {
		t.Errorf("Left: call %q, position %d, want %d", got, pos, at-5000)
	}
	tt.Key(0, ui.KeyRight)
	settle(tt)
	if got, pos := next(t, calls), s.st.positionMs(tt.Now()); got != "seek" || pos != at {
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
	s.navAlbum("al-1")
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.nav.canBack() {
		t.Errorf("Escape left the stack at %+v", s.nav.current())
	}
	s.navAlbum("al-1")
	settle(tt)
	tt.Key(ui.Alt, ui.KeyLeft)
	settle(tt)
	if s.nav.canBack() {
		t.Errorf("Alt+Left left the stack at %+v", s.nav.current())
	}
	// The queue panel is over the page: it answers Escape itself.
	s.navAlbum("al-1")
	s.queueOpen = true
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if !s.nav.canBack() {
		t.Error("Escape popped the stack from under the queue panel")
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
	s.setHintMode("always")
	settle(tt)
	if _, ok := tt.Find(modKeyName()); !ok {
		t.Errorf("always: no caps without the modifier: %q", tt.Texts())
	}
	s.setHintMode("never")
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
	s.setHintMode("sideways")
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
	s.conn.reach = app.ReachStatePayload{State: app.ReachLost, LastOKUnixMs: tt.Now().UnixMilli() - 12_000}
	settle(tt)
	if !s.parked() {
		t.Fatal("the transport isn't parked")
	}
	at := s.st.positionMs(tt.Now())
	for _, k := range []ui.Key{ui.KeyN, ui.KeyP, ui.KeyLeft, ui.KeyRight} {
		tt.Key(0, k)
	}
	settle(tt)
	select {
	case got := <-calls:
		t.Errorf("a parked transport key called %q", got)
	default:
	}
	if pos := s.st.positionMs(tt.Now()); pos != at {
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
	s.preferencesOpen = true
	settle(tt)
	if err := tt.Click("Always"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	s.preferencesOpen = false
	settle(tt)
	if _, ok := tt.Find(modKeyName()); !ok {
		t.Errorf("always: the caps don't show with no modifier held: %q", tt.Texts())
	}
	s.preferencesOpen = true
	settle(tt)
	if err := tt.Click("Never"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	s.preferencesOpen = false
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
	tt := ui.NewTester(s.view, 1280, 800)
	loadFixture(s, tt.Now(), false)
	settle(tt)
	if _, ok := tt.Find(modKeyName()); !ok {
		t.Errorf("the stored mode wasn't read: %q", tt.Texts())
	}
	// And a choice made since is not overwritten by that seed.
	s.setHintMode("never")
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
	s.navAlbum("al-1")
	settle(tt)
	featureState(s, "whats-new", func() *whatsNew { return &whatsNew{} }).open = true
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
