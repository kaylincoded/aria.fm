package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// openPalette opens the palette the way the sidebar's Search row does and
// types a query, waiting out its debounce.
func openPalette(t *testing.T, w, h int, q string) (*shell, *ui.Tester, chan string) {
	t.Helper()
	s, tt, calls := newTestShell(t, w, h, false)
	if err := tt.Click("Search"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if q != "" {
		tt.Type(q)
		settle(tt)
		tt.Advance(paletteDebounce + 20*time.Millisecond)
		settle(tt)
	}
	return s, tt, calls
}

// The sidebar's Search row opens the palette, and Ctrl+K closes it again.
func TestPaletteOpensFromSidebarAndChord(t *testing.T) {
	s, tt, _ := openPalette(t, 1280, 800, "")
	if !s.paletteOpen || !tt.HasText("COMMANDS") {
		t.Fatalf("palette open %v, texts %q", s.paletteOpen, tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyK)
	settle(tt)
	if s.paletteOpen {
		t.Error("Ctrl+K didn't close the palette")
	}
	tt.Key(ui.Cmd, ui.KeyK)
	settle(tt)
	if !s.paletteOpen {
		t.Error("Ctrl+K didn't open the palette")
	}
	// Escape closes it too.
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.paletteOpen {
		t.Error("Escape didn't close the palette")
	}
}

// Empty, the palette is the Commands group alone, each command naming the
// chord that does the same thing.
func TestPaletteCommands(t *testing.T) {
	s, tt, _ := openPalette(t, 1280, 800, "")
	shot(t, tt, "palette-commands-1280")
	for _, want := range []string{"COMMANDS", "Go to Library", "Open Queue", "Shuffle Library", "Open Preferences", "Sign out"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	// Find is exact, so it sees the caps and not the Preferences tooltip
	// that spells the same chord out.
	if _, ok := tt.Find(modKeyName()); ok {
		t.Error("hold mode showed the caps with no modifier held")
	}
	// Hold mode: the caps appear while the modifier is down.
	tt.HoldModifiers(ui.Cmd)
	settle(tt)
	if _, ok := tt.Find(modKeyName()); !ok {
		t.Errorf("caps held down: %q", tt.Texts())
	}
	if _, ok := tt.Find("L"); !ok {
		t.Errorf("Go to Library's own cap is missing: %q", tt.Texts())
	}
	shot(t, tt, "palette-caps-1280")
	tt.HoldModifiers(0)
	settle(tt)
	if err := tt.Click("Open Queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !s.queueOpen || s.paletteOpen {
		t.Errorf("after Open Queue: queue %v, palette %v", s.queueOpen, s.paletteOpen)
	}
}

// A typed query pins the listener's own library above the catalog, and the
// exit row closes the list.
func TestPaletteLibraryFirst(t *testing.T) {
	s, tt, _ := openPalette(t, 1280, 800, "night")
	shot(t, tt, "palette-night-1280")
	for _, want := range []string{"IN YOUR LIBRARY", "TRACKS", "ARTISTS", "ALBUMS", "PLAYLISTS",
		"Pale Moonlight", "Night Terror", "Night Verses", "See all results for “night”"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	// The commands are filtered locally, and none of them is a night.
	if tt.HasText("COMMANDS") {
		t.Errorf("the Commands group survived a query matching none of them: %q", tt.Texts())
	}
	// The library group comes first, above the catalog's own.
	if lib, tracks := textAt(tt, "IN YOUR LIBRARY"), textAt(tt, "TRACKS"); lib < 0 || lib > tracks {
		t.Errorf("library group at %d, Tracks at %d", lib, tracks)
	}
	// The first library hit holds the selection, so Enter acts on it (P8).
	p := s.paletteState()
	if want := "lib-track-" + fixtureSongs[1].ID; p.sel != want {
		t.Errorf("selection %q, want the first library hit %q", p.sel, want)
	}
}

// Enter on a track row navigates to it; Ctrl+Enter plays it instead.
func TestPaletteEnterNavigatesCtrlEnterPlays(t *testing.T) {
	s, tt, calls := openPalette(t, 1280, 800, "night")
	drain(calls)
	tt.Key(ui.Cmd, ui.KeyEnter)
	settle(tt)
	if got := next(t, calls); got != "play-library" {
		t.Errorf("Ctrl+Enter called %q", got)
	}
	if s.paletteOpen {
		t.Error("the palette stayed open after playing")
	}

	s, tt, _ = openPalette(t, 1280, 800, "night")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if r := s.nav.current(); r.kind != "album" || r.id != "al-1" {
		t.Fatalf("Enter went to %+v", r)
	}
	if s.paletteOpen {
		t.Error("the palette stayed open after navigating")
	}
}

// The arrows walk every row, and once the listener has moved the selection
// a library hit landing later must not steal it back.
func TestPaletteArrowsOwnTheSelection(t *testing.T) {
	s, tt, _ := openPalette(t, 1280, 800, "night")
	p := s.paletteState()
	first := p.sel
	tt.Key(0, ui.KeyDown)
	settle(tt)
	if p.sel == first || !p.userNav {
		t.Fatalf("Down left the selection at %q (userNav %v)", p.sel, p.userNav)
	}
	moved := p.sel
	settle(tt)
	if p.sel != moved {
		t.Errorf("the selection was re-anchored to %q after the listener moved it", p.sel)
	}
	tt.Key(0, ui.KeyUp)
	settle(tt)
	if p.sel != first {
		t.Errorf("Up went to %q, not back to %q", p.sel, first)
	}
}

// The chords the palette advertises fire while it is open.
func TestPaletteChordsWhileOpen(t *testing.T) {
	s, tt, _ := openPalette(t, 1280, 800, "night")
	tt.Key(ui.Cmd, ui.KeyPeriod)
	settle(tt)
	if !s.queueOpen || s.paletteOpen {
		t.Errorf("Ctrl+. : queue %v, palette %v", s.queueOpen, s.paletteOpen)
	}

	s, tt, _ = openPalette(t, 1280, 800, "")
	s.navAlbum("al-1")
	settle(tt)
	tt.Key(ui.Cmd, ui.KeyL)
	settle(tt)
	if r := s.nav.current(); r.kind != "library" || s.paletteOpen {
		t.Errorf("Ctrl+L: route %+v, palette %v", r, s.paletteOpen)
	}
}

// A right-click on a palette row opens that row's own menu.
func TestPaletteRowMenu(t *testing.T) {
	s, tt, _ := openPalette(t, 1280, 800, "night")
	if err := tt.RightClick("Night Terror"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	shot(t, tt, "palette-menu-1280")
	if !s.menu.open {
		t.Fatalf("no menu after a right-click: %q", tt.Texts())
	}
	for _, want := range []string{"Add to queue", "Start radio", "Copy link to song"} {
		if !tt.HasText(want) {
			t.Errorf("track menu lacks %q: %q", want, tt.Texts())
		}
	}
	// While the menu is open it owns the keys the palette would otherwise
	// act on (MENU_KEYS): Down walks the menu, and Escape closes the menu
	// alone.
	sel := s.paletteState().sel
	tt.Key(0, ui.KeyDown)
	settle(tt)
	if s.menu.active != 0 || s.paletteState().sel != sel {
		t.Errorf("Down: menu row %d, palette selection %q", s.menu.active, s.paletteState().sel)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.menu.open || !s.paletteOpen {
		t.Errorf("Escape: menu open %v, palette open %v", s.menu.open, s.paletteOpen)
	}
}

// The exit row hands the query to the Search page and drops the stack.
func TestPaletteSeeAllResults(t *testing.T) {
	s, tt, _ := openPalette(t, 1280, 800, "night")
	if err := tt.Click("See all results for “night”"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if r := s.nav.current(); r.kind != "search" || s.paletteOpen {
		t.Fatalf("after the exit row: route %+v, palette %v", r, s.paletteOpen)
	}
	tt.Advance(searchDebounce + 20*time.Millisecond)
	settle(tt)
	if !tt.HasText("Night Terror") {
		t.Errorf("the Search page didn't take the query: %q", tt.Texts())
	}
}

// A query that finds nothing says it is searching while the catalog is
// asked, and then shows the exit row alone: the exit row is an item, so the
// empty line stands down once it appears, as cmdk's Command.Empty does.
func TestPaletteNoResults(t *testing.T) {
	_, tt, _ := openPalette(t, 1280, 800, "")
	tt.Type("zzz")
	settle(tt)
	if !tt.HasText("Searching…") {
		t.Errorf("while the catalog is asked: %q", tt.Texts())
	}
	tt.Advance(paletteDebounce + 20*time.Millisecond)
	settle(tt)
	if tt.HasText("Searching…") || tt.HasText("No results.") {
		t.Errorf("once the exit row showed: %q", tt.Texts())
	}
	if !tt.HasText("See all results for “zzz”") {
		t.Errorf("no exit row: %q", tt.Texts())
	}
	shot(t, tt, "palette-empty-1280")
}

// textAt is where a text sits in the frame's order, -1 when it is absent.
func textAt(tt *ui.Tester, want string) int {
	for i, t := range tt.Texts() {
		if t == want {
			return i
		}
	}
	return -1
}

// A query matching both a command and the library puts the library first.
func TestPaletteLibraryAboveCommands(t *testing.T) {
	_, tt, _ := openPalette(t, 1280, 800, "li")
	lib, cmds := textAt(tt, "IN YOUR LIBRARY"), textAt(tt, "COMMANDS")
	if lib < 0 || cmds < 0 {
		t.Fatalf("groups at %d and %d: %q", lib, cmds, tt.Texts())
	}
	if lib > cmds {
		t.Errorf("the Commands group came first")
	}
}

// TestPaletteScreenshots writes the palette at the widths it is sized
// against: 92vw up to a 576 cap.
func TestPaletteScreenshots(t *testing.T) {
	for _, sz := range [][2]int{{1600, 900}, {1100, 760}, {800, 700}, {622, 685}, {420, 760}} {
		_, tt, _ := openPalette(t, sz[0], sz[1], "night")
		shot(t, tt, fmt.Sprintf("palette-%dx%d", sz[0], sz[1]))
	}
}

// A playlist the listener owns offers Edit and Delete from the palette,
// which open playlistOps' dialogs at the app's root — so the palette gets
// out of the way first.
func TestPalettePlaylistMenu(t *testing.T) {
	// Slowcore Sunday, not Late Night Drive: the playlist dialog's test
	// renames that one through the UI, and the rename reaches the fixture's
	// own slice, so the name a later test sees depends on the order.
	s, tt, _ := openPalette(t, 1280, 800, "slowcore")
	if !tt.HasText("Slowcore Sunday") {
		t.Fatalf("no owned playlist among %q", tt.Texts())
	}
	if err := tt.RightClick("Slowcore Sunday"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{"Edit details", "Delete playlist"} {
		if !tt.HasText(want) {
			t.Errorf("the owned playlist's menu lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Edit details"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if s.paletteOpen {
		t.Error("the palette stayed open behind the dialog")
	}
}

// A press on the scrim beside the palette closes it, as the dialog's
// pointer-down-outside does; a press inside it doesn't.
func TestPaletteClosesOnPressOutside(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.openPalette()
	settle(tt)
	r, ok := tt.Find("Command palette")
	if !ok {
		t.Fatalf("no palette: %q", tt.Texts())
	}
	tt.ClickAt(r.X+20, r.Y+20)
	settle(tt)
	if !s.paletteOpen {
		t.Fatal("a press inside the palette closed it")
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H+60)
	settle(tt)
	if s.paletteOpen {
		t.Error("a press on the scrim left the palette open")
	}
}

// paletteLit reports whether the palette row at (x, y) is drawn selected:
// its background there is the accent.
func paletteLit(s *shell, tt *ui.Tester, x, y float32) bool {
	img := tt.Image()
	sc := float32(img.Bounds().Dx()) / 1280
	px := img.RGBAAt(int(x*sc), int(y*sc))
	want := s.k.accent
	return px.R == want.R && px.G == want.G && px.B == want.B
}

// paletteRowLit is paletteLit for the row labeled title, sampled in its left
// padding at mid-height, clear of the rounded corners.
func paletteRowLit(t *testing.T, s *shell, tt *ui.Tester, title string) bool {
	t.Helper()
	r, ok := tt.Find(title)
	if !ok {
		t.Fatalf("no row %q among %q", title, tt.Texts())
	}
	return paletteLit(s, tt, r.X+4, r.Y+r.H/2)
}

// firstLibraryRowLit is paletteLit for the row under the "In your library"
// heading. Its title is a saved song's, which the Library page under the
// palette shows too, so it is found from the heading instead: the row starts
// where the heading ends and is 48 tall.
func firstLibraryRowLit(t *testing.T, s *shell, tt *ui.Tester) bool {
	t.Helper()
	h, ok := tt.Find("IN YOUR LIBRARY")
	if !ok {
		t.Fatalf("no library group among %q", tt.Texts())
	}
	return paletteLit(s, tt, h.X+4, h.Y+h.H+24)
}

// cmdk selects a row on pointer MOVE (Command.Item's onPointerMove): a
// pointer at rest over the list leaves the selection to the arrow keys
// (aria.fm-i24e.19.15).
func TestPaletteArrowsWithThePointerResting(t *testing.T) {
	s, tt, _ := openPalette(t, 1280, 800, "night")
	p := s.paletteState()
	r, ok := tt.Find("Night Terror")
	if !ok {
		t.Fatalf("no row: %q", tt.Texts())
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	settle(tt)
	hovered := p.sel
	if !strings.HasPrefix(hovered, "track-") {
		t.Fatalf("moving the pointer over a row selected %q", hovered)
	}
	tt.Key(0, ui.KeyDown)
	settle(tt)
	afterDown := p.sel
	if afterDown == hovered {
		t.Errorf("Down did nothing while the pointer rests on a row: the hovered row takes the selection back every frame")
	}
	tt.Key(0, ui.KeyDown)
	settle(tt)
	if p.sel == afterDown || p.sel == hovered {
		t.Errorf("a second Down left the selection at %q (hovered %q, after one Down %q)", p.sel, hovered, afterDown)
	}
	// Moving the pointer again, within the same row, takes the selection
	// back: that is a pointermove over the item.
	tt.Move(r.X+r.W/2+6, r.Y+r.H/2)
	settle(tt)
	if p.sel != hovered {
		t.Errorf("the pointer moving over its row selected %q, not %q", p.sel, hovered)
	}
}

// The pointer sits where the palette opens (Ctrl+K from anywhere): it must
// not own the selection before it moves (aria.fm-i24e.19.15).
func TestPaletteOpensUnderARestingPointer(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	// Rest the pointer where the Commands list will be, then open by chord.
	tt.Move(640, 230)
	settle(tt)
	tt.Key(ui.Cmd, ui.KeyK)
	settle(tt)
	p := s.paletteState()
	first := p.sel
	tt.Key(0, ui.KeyDown)
	settle(tt)
	second := p.sel
	tt.Key(0, ui.KeyDown)
	settle(tt)
	if first != "cmd-go-library" {
		t.Errorf("the palette opened with %q selected, not its first row: a pointer that never moved picked it", first)
	}
	if second == p.sel {
		t.Errorf("the arrow keys can't leave the row under the resting pointer (%q)", p.sel)
	}
}

// With library hits showing, the row the pointer moved to is the one
// selected row: the first library hit doesn't stay lit beside it, because
// the selection is re-anchored when the query or the hits change and not on
// every frame (CommandPalette.tsx's effect on [open, query, libTick];
// aria.fm-i24e.19.15).
func TestPaletteHoverSelectsOneRow(t *testing.T) {
	s, tt, _ := openPalette(t, 1280, 800, "night")
	p := s.paletteState()
	if !firstLibraryRowLit(t, s, tt) {
		t.Fatal("the first library hit isn't drawn selected to begin with")
	}
	r, _ := tt.Find("Night Terror")
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	settle(tt)
	shot(t, tt, "palette-hover-one-row")
	if !strings.HasPrefix(p.sel, "track-") {
		t.Fatalf("moving the pointer over a catalog row selected %q", p.sel)
	}
	if !paletteRowLit(t, s, tt, "Night Terror") {
		t.Error("the row under the moved pointer isn't drawn selected")
	}
	if firstLibraryRowLit(t, s, tt) {
		t.Error("two rows are drawn selected: the first library hit kept its highlight while the pointer selected another row")
	}
	// And it holds: nothing re-anchors on a later frame.
	tt.Advance(time.Second)
	settle(tt)
	if !strings.HasPrefix(p.sel, "track-") || firstLibraryRowLit(t, s, tt) {
		t.Errorf("a later frame re-anchored the selection to %q", p.sel)
	}
}

// cmdk takes the first row whenever the search changes (its store's
// setState("search") schedules selectFirstItem), so a selection arrowed to
// under one query doesn't carry into the next (aria.fm-i24e.19.15).
func TestPaletteQueryChangeSelectsTheFirstRow(t *testing.T) {
	s, tt, _ := openPalette(t, 1280, 800, "")
	p := s.paletteState()
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyDown)
	settle(tt)
	if p.sel != "cmd-preferences" {
		t.Fatalf("three Downs from the top reached %q", p.sel)
	}
	// "o" keeps Go to Library, Open Queue, Open Preferences and Sign out.
	tt.Type("o")
	settle(tt)
	if p.sel != "cmd-go-library" {
		t.Errorf("after the query changed the selection is %q, not the first row", p.sel)
	}
}
