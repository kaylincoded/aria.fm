package window

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

// openPalette opens the palette the way the sidebar's Search row does and
// types a query, waiting out its debounce.
func openPalette(t *testing.T, w, h int, q string) (*Shell, *ui.Tester, chan string) {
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
	asHandler(s, func() { s.navAlbum("al-1") })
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
	asHandler(s, s.openPalette)
	settle(tt)
	r, ok := tt.Find("Command palette")
	if !ok {
		t.Fatalf("no palette: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + 20, Y: r.Y + 20})
	settle(tt)
	if !s.paletteOpen {
		t.Fatal("a press inside the palette closed it")
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H + 60})
	settle(tt)
	if s.paletteOpen {
		t.Error("a press on the scrim left the palette open")
	}
}

// paletteLit reports whether the palette row at (x, y) is drawn selected:
// its background there is the accent.
func paletteLit(s *Shell, tt *ui.Tester, x, y float32) bool {
	img := tt.Image()
	sc := float32(img.Bounds().Dx()) / 1280
	px := img.RGBAAt(int(x*sc), int(y*sc))
	want := s.k.Accent
	return px.R == want.R && px.G == want.G && px.B == want.B
}

// paletteRowLit is paletteLit for the row labeled title, sampled in its left
// padding at mid-height, clear of the rounded corners.
func paletteRowLit(t *testing.T, s *Shell, tt *ui.Tester, title string) bool {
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
func firstLibraryRowLit(t *testing.T, s *Shell, tt *ui.Tester) bool {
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
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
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
	// back: that is a pointermove over the item. The row is looked up
	// again: the second Down scrolled the list to show its row whole above
	// the exit row, which is inside the list's 52vh as the 0.8.x app's is
	// (aria.fm-i24e.23), and that is more than the half row this assumed
	// the list would stay within.
	if r, ok = tt.Find("Night Terror"); !ok {
		t.Fatalf("no row: %q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2 + 6, Y: r.Y + r.H/2})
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
	tt.MoveTo(ui.Point{X: 640, Y: 230})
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
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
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

// paletteTexts is the texts of the palette alone: the frame's, from the
// dialog on, without the page it covers.
func paletteTexts(tt *ui.Tester) []string {
	all := tt.Texts()
	for i, s := range all {
		if s == "Command palette" {
			return all[i:]
		}
	}
	return nil
}

// heldSearch is the fixture with a hold on chosen searches: a query that has
// a channel in held doesn't answer until the channel closes, so a test can
// look at the frames a request is out for. sent counts every search asked.
type heldSearch struct {
	*fixture
	mu   sync.Mutex
	held map[string]chan struct{}
	sent []string
}

func (h *heldSearch) Search(query string, kinds []string, limit, offset int) (*sdk.SearchResponse, error) {
	h.mu.Lock()
	h.sent = append(h.sent, query)
	gate := h.held[query]
	h.mu.Unlock()
	if gate != nil {
		holdOn(gate)
	}
	return h.fixture.Search(query, kinds, limit, offset)
}

// hold makes searches for query wait, and returns what lets them go.
func (h *heldSearch) hold(query string) (release func()) {
	gate := make(chan struct{})
	h.mu.Lock()
	h.held[query] = gate
	h.mu.Unlock()
	var once sync.Once
	return func() { once.Do(func() { openGate(gate) }) }
}

func (h *heldSearch) asked() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.sent...)
}

// newHeldSearchShell is newTestShell over a heldSearch.
func newHeldSearchShell(t *testing.T, w, h int) (*Shell, *ui.Tester, *heldSearch) {
	t.Helper()
	RegisterFonts()
	f := newFixture()
	f.calls = make(chan string, 4096)
	b := &heldSearch{fixture: f, held: map[string]chan struct{}{}}
	newFlight()
	s := newShell(b, func(fn func()) { testUpdates <- fn })
	testShell = s
	settlesFor(t)
	tt, start := newTesterNow(s.view, w, h)
	fixtureOn(s, start, false)
	settle(tt)
	checksReactivity(t, tt)
	return s, tt, b
}

// The items of a palette row's menu that leave the palette close it: the
// TSX builds them through run(), "or the palette stays open behind the
// modal" (CommandPalette.tsx:332-385; aria.fm-i24e.19.26).
func TestPaletteRowMenuExitsCloseIt(t *testing.T) {
	for _, c := range []struct{ row, item, lands string }{
		{"Night Terror", "Go to artist", "artist"},
		{"Night Terror", "Go to album", "album"},
		{"Night Terror", "Go to radio", "station"},
		{"Night Terror", "View credits", "credits"},
		{"Night Verses", "Go to radio", "station"},
		{"Nightjar", "Go to artist", "artist"},
	} {
		// A window tall enough to show every row: at 800 high the Nightjar
		// row starts under the exit row, where this used to press its
		// lower half showing past the list's end. The exit row is inside
		// the list's 52vh, as CommandPalette.tsx:854 has it, so there a
		// press lands on the exit row in the 0.8.x app too (aria.fm-i24e.23).
		s, tt, _ := openPalette(t, 1280, 1000, "night")
		if err := tt.RightClick(c.row); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if err := tt.Click(c.item); err != nil {
			t.Errorf("%s ▸ %s: %v (menu %q)", c.row, c.item, err, paletteTexts(tt))
			continue
		}
		settle(tt)
		if c.lands == "credits" {
			if s.creditsFor == nil {
				t.Errorf("%s ▸ %s asked for no credits", c.row, c.item)
			}
		} else if got := s.nav.current().kind; got != c.lands {
			t.Errorf("%s ▸ %s went to %q, want %q", c.row, c.item, got, c.lands)
		}
		if s.paletteOpen {
			t.Errorf("%s ▸ %s left the palette open over what it opened", c.row, c.item)
		}
		if c.lands == "credits" {
			shot(t, tt, "palette-menu-view-credits")
		}
	}
}

// An artist's name in a palette row is a link, and following it closes the
// palette (goArtist is run(); aria.fm-i24e.19.26).
func TestPaletteArtistLinkClosesIt(t *testing.T) {
	s, tt, _ := openPalette(t, 1280, 800, "night")
	if err := tt.Click("VOWWS"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := s.nav.current().kind; got != "artist" {
		t.Errorf("the artist link went to %+v", s.nav.current())
	}
	if s.paletteOpen {
		t.Error("the palette stayed open after an artist link")
	}
	artist := s.nav.current()
	// The same from the page it leads to, where the navigation itself is a
	// no-op: run() closes the palette whatever fn did.
	asHandler(s, s.openPalette)
	settle(tt)
	asHandler(s, func() { s.navigate(artist) })
	settle(tt)
	if s.paletteOpen {
		t.Error("a navigation to the page already in front left the palette open")
	}
}

// paletteListSpan is the palette's scrollport, top to bottom: from under
// the field's rule to the exit row's top edge. Call it before anything
// scrolls, with a query whose first group is the library's.
func paletteListSpan(t *testing.T, tt *ui.Tester, exit string) (x, top, bottom float32) {
	t.Helper()
	h, ok := tt.Find("IN YOUR LIBRARY")
	e, ok2 := tt.Find(exit)
	if !ok || !ok2 {
		t.Fatalf("no library heading or exit row among %q", tt.Texts())
	}
	// The list is p-2, and the heading its first child.
	return h.X, h.Y - 8, e.Y
}

// litRows is how tall the selected row's highlight shows between top and
// bottom, in DIPs. It is read 350 DIPs into the rows, which is past every
// title of the "night" results and short of the trailing verbs, so the whole
// height of a row is its background there.
func litRows(s *Shell, tt *ui.Tester, x, top, bottom float32) float32 {
	img := tt.Image()
	sc := float32(img.Bounds().Dx()) / 1280
	want := s.k.Accent
	n := 0
	for y := int(top * sc); y < int(bottom*sc); y++ {
		px := img.RGBAAt(int((x+350)*sc), y)
		if px.R == want.R && px.G == want.G && px.B == want.B {
			n++
		}
	}
	return float32(n) / sc
}

// cmdk scrolls the selected row into view as the keyboard moves it
// (scrollSelectedIntoView, block: "nearest"), and the group's heading with
// it when the row is the group's first (aria.fm-i24e.19.26).
func TestPaletteArrowScrollsTheSelectionIntoView(t *testing.T) {
	// Over an album page, to keep the Library's own labels out of Find's
	// way.
	s, tt, _ := newTestShell(t, 1280, 800, false)
	asHandler(s, func() { s.navigate(route{kind: "album", id: "al-1"}) })
	settle(tt)
	if _, ok := tt.Find("IN YOUR LIBRARY"); ok {
		t.Fatal("the page under the palette has an \"IN YOUR LIBRARY\" of its own")
	}
	asHandler(s, s.openPalette)
	settle(tt)
	tt.Type("night")
	settle(tt)
	tt.Advance(paletteDebounce + 20*time.Millisecond)
	settle(tt)
	p := s.paletteState()
	const exit = "See all results for “night”"
	x, top, bottom := paletteListSpan(t, tt, exit)
	home, _ := tt.Find("IN YOUR LIBRARY")
	first := p.sel

	// Down through every row: the highlight is whole inside the list at each
	// step. A row is 48 tall.
	steps := 0
	for ; steps < 40 && p.sel != "see-all-results"; steps++ {
		if got := litRows(s, tt, x, top, bottom); got < 47 {
			shot(t, tt, "palette-selection-out-of-view")
			t.Fatalf("after %d Downs the selection %q shows %.0f of its 48 DIPs inside the list (y %.0f to %.0f): the list didn't scroll to it",
				steps, p.sel, got, top, bottom)
		}
		tt.Key(0, ui.KeyDown)
		settle(tt)
	}
	if p.sel != "see-all-results" {
		t.Fatalf("never reached the exit row: %q", p.sel)
	}
	if steps < 9 {
		t.Fatalf("only %d rows: the list never had to scroll", steps)
	}
	shot(t, tt, "palette-arrowed-to-the-end")

	// Up from the end, row by row, to the first row of the first group. The
	// list has scrolled away from it, and its heading comes back into view
	// with it: a row alone, scrolled as little as shows it, would stop with
	// the heading cut off above.
	for i := 0; i < 40 && p.sel != first; i++ {
		tt.Key(0, ui.KeyUp)
		settle(tt)
		if got := litRows(s, tt, x, top, bottom); got < 47 {
			t.Fatalf("after %d Ups the selection %q shows %.0f of its 48 DIPs inside the list", i+1, p.sel, got)
		}
	}
	if p.sel != first {
		t.Fatalf("Up never returned to %q: %q", first, p.sel)
	}
	// A box scrolled out of the list reads as empty, at the list's edge.
	whole := func() bool {
		h, _ := tt.Find("IN YOUR LIBRARY")
		return h.H >= home.H-0.5 && h.Y >= top-0.5 && h.Y+h.H <= bottom+0.5
	}
	if !whole() {
		shot(t, tt, "palette-heading-out-of-view")
		h, _ := tt.Find("IN YOUR LIBRARY")
		t.Errorf("with the first row of its group selected the heading isn't whole in the list: %+v, the list is y %.0f to %.0f", h, top, bottom)
	}

	// Up wraps to the exit row, and once more reaches the last row, which
	// scrolls the list to its end; Home brings the first heading back.
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyUp)
	settle(tt)
	if whole() {
		t.Fatalf("the list is still at its top with %q selected", p.sel)
	}
	tt.Key(0, ui.KeyHome)
	settle(tt)
	if p.sel != first || !whole() {
		h, _ := tt.Find("IN YOUR LIBRARY")
		t.Errorf("Home selected %q and left the first heading at %+v", p.sel, h)
	}
	shot(t, tt, "palette-home-after-the-end")
}

// The last results stay on screen while the next query debounces and loads:
// CommandPalette.tsx clears `results` only under two characters
// (:286-312; aria.fm-i24e.19.26).
func TestPaletteKeepsResultsWhileTyping(t *testing.T) {
	s, tt, b := newHeldSearchShell(t, 1280, 800)
	asHandler(s, s.openPalette)
	settle(tt)
	tt.Type("night")
	settle(tt)
	tt.Advance(paletteDebounce + 20*time.Millisecond)
	settle(tt)
	p := s.paletteState()
	if !tt.HasText("Night Verses") || !p.have {
		t.Fatalf("no catalog rows: %q", paletteTexts(tt))
	}
	// "night t" is Night Terror alone: the artist Night Verses is in the
	// results on screen and not in the ones on their way.
	release := b.hold("night t")
	defer release()

	// Two more characters: inside the debounce the previous groups are
	// still up.
	tt.Type(" t")
	tt.Frame()
	if !tt.HasText("Night Verses") || !tt.HasText("TRACKS") || !tt.HasText("See all results for “night t”") {
		t.Errorf("a keystroke blanked the catalog groups for its debounce: %q", paletteTexts(tt))
	}
	if !p.loading {
		t.Error("not loading while the next query debounces")
	}
	// The debounce over and the request out: still the previous groups.
	tt.Advance(paletteDebounce + 20*time.Millisecond)
	settle(tt)
	if asked := b.asked(); len(asked) == 0 || asked[len(asked)-1] != "night t" {
		t.Fatalf("the new query wasn't asked: %q", asked)
	}
	if !tt.HasText("Night Verses") || !p.loading {
		t.Errorf("the catalog groups went while the next request was out (loading %v): %q", p.loading, paletteTexts(tt))
	}
	if tt.HasText("Searching…") {
		t.Errorf("\"Searching…\" over results that are still up: %q", paletteTexts(tt))
	}
	shot(t, tt, "palette-results-held-while-loading")
	// The response lands and replaces them.
	release()
	settle(tt)
	if p.loading || tt.HasText("Night Verses") || !tt.HasText("Night Terror") {
		t.Errorf("after the response (loading %v): %q", p.loading, paletteTexts(tt))
	}
	// Under two characters the results go at once.
	asHandler(s, func() { p.query = "n" })
	settle(tt)
	if p.have || tt.HasText("Night Terror") {
		t.Errorf("one character left the old results up: %q", paletteTexts(tt))
	}
}

// "Go to Library" from the palette, with lyrics open: asking for a page
// closes lyrics (PARITY.md, "Navigating while lyrics are open"), as Ctrl+L
// and the sidebar's Library do (aria.fm-i24e.19.49).
func TestPaletteGoToLibraryClosesLyrics(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	asHandler(s, func() { s.navigate(route{kind: "album", id: "al-1"}) })
	settle(tt)
	asHandler(s, func() { s.lyricsOpen = true })
	settle(tt)
	asHandler(s, s.openPalette)
	settle(tt)
	if err := tt.Click("Go to Library"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if r := s.nav.current(); r.kind != "library" || s.paletteOpen {
		t.Fatalf("after Go to Library: route %+v, palette open %v", r, s.paletteOpen)
	}
	if s.lyricsOpen {
		t.Error("\"Go to Library\" from the palette left lyrics covering the Library")
	}
}

// Ctrl/⌘+Enter on a row with nothing to play activates it: the TSX takes the
// chord only when the selected row has a play action
// (CommandPalette.tsx:501-508), and otherwise cmdk's own Enter runs, which
// doesn't look at the modifiers (aria.fm-i24e.19.49).
func TestPaletteCtrlEnterOnARowWithNothingToPlay(t *testing.T) {
	s, tt, _ := openPalette(t, 1280, 800, "")
	p := s.paletteState()
	tt.Key(0, ui.KeyDown)
	settle(tt)
	if p.sel != "cmd-open-queue" {
		t.Fatalf("selection %q", p.sel)
	}
	tt.Key(ui.Cmd, ui.KeyEnter)
	settle(tt)
	if s.paletteOpen || !s.queueOpen {
		t.Errorf("Ctrl+Enter on a command row: palette open %v, queue open %v (the 0.8.x app activates the row)", s.paletteOpen, s.queueOpen)
	}

	// An artist row has nothing to play either: the chord opens the artist.
	s, tt, _ = openPalette(t, 1280, 800, "night verses")
	p = s.paletteState()
	if p.sel != "artist-ar-nightverses" {
		t.Fatalf("selection %q among %q", p.sel, paletteTexts(tt))
	}
	tt.Key(ui.Cmd, ui.KeyEnter)
	settle(tt)
	if r := s.nav.current(); r.kind != "artist" || s.paletteOpen {
		t.Errorf("Ctrl+Enter on an artist row: route %+v, palette open %v", r, s.paletteOpen)
	}
}

// pbRecordingPlay records every Play request and lets it through.
type pbRecordingPlay struct {
	Backend
	reqs chan types.PlayRequest
}

func (b *pbRecordingPlay) Play(req types.PlayRequest) error {
	b.reqs <- req
	return b.Backend.Play(req)
}

// A catalog track played from the palette plays in its album, starting at
// that track. The player refuses a lone track on a session with nothing
// loaded yet, which left the palette's ▶ doing nothing on a fresh launch;
// an album with an offset always loads (aria.fm-dcvh).
func TestPalettePlaysACatalogTrackInItsAlbum(t *testing.T) {
	s, tt, _ := openPalette(t, 1280, 800, "night")
	p := s.paletteState()
	rec := &pbRecordingPlay{Backend: s.b, reqs: make(chan types.PlayRequest, 4)}
	s.b = rec
	var track *types.Track
	for i := range p.results.tracks {
		if p.results.tracks[i].Name == "Night Terror" {
			track = &p.results.tracks[i]
		}
	}
	if track == nil || track.Album.URI == "" {
		t.Fatalf("no catalog track with an album to play: %+v", track)
	}
	r, ok := tt.Find("Night Terror")
	if !ok {
		t.Fatal("no Night Terror row")
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	settle(tt)
	tt.Key(ui.Cmd, ui.KeyEnter)
	settle(tt)
	select {
	case req := <-rec.reqs:
		if req.ContextURI != track.Album.URI || req.OffsetURI != track.URI || len(req.URIs) != 0 {
			t.Errorf("played %+v; want the album %q starting at %q, with no lone uris", req, track.Album.URI, track.URI)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Ctrl+Enter on a catalog track played nothing")
	}
}

// The Search page's track rows play the same way as the palette's
// (aria.fm-dcvh): in the track's album, starting at it.
func TestSearchPagePlaysATrackInItsAlbum(t *testing.T) {
	s, tt, _ := openPalette(t, 1280, 800, "night")
	if err := tt.Click("See all results for “night”"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.Advance(searchDebounce + 20*time.Millisecond)
	settle(tt)
	rec := &pbRecordingPlay{Backend: s.b, reqs: make(chan types.PlayRequest, 4)}
	s.b = rec
	r, ok := tt.Find("Night Terror")
	if !ok {
		t.Fatalf("no Night Terror row: %q", tt.Texts())
	}
	// The row's cover, at its left edge: the title and the album column are
	// links, the rest of the row plays.
	tt.ClickAt(ui.Point{X: r.X + 16, Y: r.Y + r.H/2})
	settle(tt)
	select {
	case req := <-rec.reqs:
		if req.ContextURI == "" || req.ContextURI == req.OffsetURI || req.OffsetURI == "" || len(req.URIs) != 0 {
			t.Errorf("played %+v; want an album context starting at the track, with no lone uris", req)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("clicking a Search page track row played nothing")
	}
}

// asHandler runs fn in s's window as a handler, on the tester's next frame
// (the settle after it): a test that changes the Shell's state itself
// does it as a click would, so the revision after shows it
// (PORTING-1.0.md, aria.fm-gt8g).
func asHandler(s *Shell, fn func()) { s.post(s.act(fn)) }
