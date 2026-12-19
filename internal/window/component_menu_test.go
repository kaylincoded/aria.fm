package window

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// The context menu's keyboard and submenu handling, against
// ContextMenu.tsx:224-272 (its document-level keydown listener) and
// :336-352 (the rows' hover) (aria.fm-i24e.19.16).

// openRowMenu right-clicks the row named label on the page the shell
// shows, and fails the test if no menu opens.
func openRowMenu(t *testing.T, s *Shell, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.RightClick(label); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !s.menu.open {
		t.Fatalf("no menu after a right-click on %q", label)
	}
}

// menuRowIndex is the index of the open menu's row labelled label.
func menuRowIndex(t *testing.T, s *Shell, label string) int {
	t.Helper()
	for i, it := range s.menu.items {
		if !it.sep && it.label == label {
			return i
		}
	}
	t.Fatalf("the menu has no %q row: %q", label, rowsLabels(s.menu.items))
	return -1
}

// menuRowRect is where the open menu's row labelled label is drawn. A page
// can hold the same label (every library row has an "Add to queue"
// button), so the row is placed from "Start radio", which only a menu has:
// rows are 28 high and separators 9.
func menuRowRect(t *testing.T, s *Shell, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	anchor, ok := tt.Find("Start radio")
	if !ok {
		t.Fatalf("no Start radio row to place the menu by: %q", tt.Texts())
	}
	top := func(i int) float32 {
		var y float32
		for _, it := range s.menu.items[:i] {
			if it.sep {
				y += 9
			} else {
				y += 28
			}
		}
		return y
	}
	anchor.Y += top(menuRowIndex(t, s, label)) - top(menuRowIndex(t, s, "Start radio"))
	return anchor
}

// walkTo presses key until the menu's active row is want, and fails the
// test if a lap of the menu doesn't get there.
func walkTo(t *testing.T, s *Shell, tt *ui.Tester, key ui.Key, want int) {
	t.Helper()
	for range len(s.menu.items) + 1 {
		if s.menu.active == want {
			return
		}
		press(tt, key)
	}
	if s.menu.active != want {
		t.Fatalf("the arrows never reached row %d: active %d", want, s.menu.active)
	}
}

// press sends one key and lets the frames settle.
func press(tt *ui.Tester, key ui.Key) {
	tt.Key(0, key)
	settle(tt)
}

// A menu opened by a right-click on a page takes the keyboard although
// nothing in it was clicked: Escape closes the menu and nothing else, the
// arrows walk it.
func TestMenuTakesTheKeyboardOnAPage(t *testing.T) {
	for _, page := range []string{"library", "album"} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		if page == "album" {
			onShell(s, tt, func() { s.navigate(route{kind: "album", id: "al-2"}) })
			settle(tt)
		}
		openRowMenu(t, s, tt, "Neon Grave")
		press(tt, ui.KeyDown)
		if s.menu.active != 0 {
			t.Errorf("%s: ArrowDown left the menu's active row at %d, want 0", page, s.menu.active)
		}
		press(tt, ui.KeyEscape)
		if s.menu.open {
			t.Errorf("%s: Escape left the menu open", page)
		}
		if page == "album" && s.nav.current().kind != "album" {
			t.Errorf("%s: Escape popped the page", page)
		}
	}
}

// stepActionable: the arrows skip separators and wrap, and from no row at
// all ArrowUp lands on the last row. Enter runs the active row and closes
// the menu.
func TestMenuArrowsAndEnter(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	openRowMenu(t, s, tt, "Neon Grave")
	last := menuRowIndex(t, s, "Copy link to song")
	press(tt, ui.KeyUp)
	if s.menu.active != last {
		t.Errorf("ArrowUp from no row: active %d, want the last row %d", s.menu.active, last)
	}
	press(tt, ui.KeyDown)
	if s.menu.active != 0 {
		t.Errorf("ArrowDown from the last row: active %d, want 0 (wraps)", s.menu.active)
	}
	// Go to radio is the last row above the first separator.
	walkTo(t, s, tt, ui.KeyDown, menuRowIndex(t, s, "Go to radio"))
	press(tt, ui.KeyDown)
	if got := s.menu.items[s.menu.active]; got.sep || got.label != "Go to artist" {
		t.Errorf("ArrowDown over the separator landed on %+v", got.label)
	}
	// Enter on Add to queue.
	walkTo(t, s, tt, ui.KeyUp, menuRowIndex(t, s, "Add to queue"))
	drain(calls)
	press(tt, ui.KeyEnter)
	awaitCall(t, calls, "queue")
	settle(tt)
	if s.menu.open {
		t.Error("Enter ran the row and left the menu open")
	}
}

// ArrowRight opens the active row's submenu beside that row, ArrowLeft
// closes it, Enter opens it too, and Escape closes the submenu before the
// menu. The pointer never visits the menu, so the submenu's place comes
// from the row the keys chose.
func TestMenuSubmenuFromTheKeyboard(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	openRowMenu(t, s, tt, "Neon Grave")
	parent := menuRowIndex(t, s, "Add to playlist")
	walkTo(t, s, tt, ui.KeyDown, parent)
	if tt.HasText("+ New playlist") {
		t.Fatal("the submenu is open before any key asked for it")
	}
	besideItsRow := func(how string) {
		t.Helper()
		if s.menu.sub != parent || !tt.HasText("+ New playlist") {
			t.Fatalf("%s did not open the submenu: sub %d, texts %q", how, s.menu.sub, tt.Texts())
		}
		row, _ := tt.Find("Add to playlist")
		first, _ := tt.Find("+ New playlist")
		// The submenu's card starts at its parent row's top
		// (ContextMenu.tsx:150, `top: rowRect.top`), so its first row,
		// under the card's border and p-1.5, is 7 below it. This asked
		// for the two rows level, which the 0.8.x app's are not
		// (aria.fm-i24e.23).
		if first.Y-7 != row.Y {
			t.Errorf("%s: the submenu's card starts at y=%v, its parent row at y=%v", how, first.Y-7, row.Y)
		}
		if first.X <= row.X {
			t.Errorf("%s: the submenu at x=%v is not beside the menu's row at x=%v", how, first.X, row.X)
		}
	}
	press(tt, ui.KeyRight)
	besideItsRow("ArrowRight")
	shot(t, tt, "menu-submenu-by-keyboard")

	press(tt, ui.KeyLeft)
	if s.menu.sub >= 0 || tt.HasText("+ New playlist") {
		t.Errorf("ArrowLeft left the submenu open (sub %d)", s.menu.sub)
	}
	if !s.menu.open {
		t.Fatal("ArrowLeft closed the whole menu")
	}

	press(tt, ui.KeyEnter)
	besideItsRow("Enter")
	if !s.menu.open {
		t.Fatal("Enter on a submenu's row closed the menu")
	}

	press(tt, ui.KeyEscape)
	if !s.menu.open {
		t.Fatal("Escape closed the whole menu while its submenu was open")
	}
	if s.menu.sub >= 0 {
		t.Errorf("Escape left the submenu open (sub %d)", s.menu.sub)
	}
	press(tt, ui.KeyEscape)
	if s.menu.open {
		t.Error("the second Escape left the menu open")
	}
}

// A row is chosen as the pointer enters it (onMouseEnter), not for as long
// as the pointer rests there: the arrows move on from under a still
// pointer.
func TestMenuRestingPointerDoesNotPinTheActiveRow(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	openRowMenu(t, s, tt, "Neon Grave")
	queue := menuRowIndex(t, s, "Add to queue")
	r := menuRowRect(t, s, tt, "Add to queue")
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	settle(tt)
	if s.menu.active != queue {
		t.Fatalf("the pointer on Add to queue made row %d active, want %d", s.menu.active, queue)
	}
	press(tt, ui.KeyDown)
	settle(tt)
	if s.menu.active != queue+1 {
		t.Errorf("ArrowDown under a resting pointer: active %d, want %d", s.menu.active, queue+1)
	}
	press(tt, ui.KeyDown)
	settle(tt)
	if s.menu.active != queue+2 {
		t.Errorf("a second ArrowDown: active %d, want %d", s.menu.active, queue+2)
	}
	shot(t, tt, "menu-arrows-past-resting-pointer")
}

// glide moves the pointer from one point to another in ten steps, as a
// hand does: the menu samples the pointer's travel to tell where it is
// heading, which one jump doesn't show. It returns the clock at the first
// step after which seen reports true (zero if none does).
//
// v0.11 spaced the steps 20ms apart over 200ms. Every step of a 1.0 Tester
// is a 16ms frame and an Advance ends with one more, so the steps are the
// moves alone, 16ms apart over 160ms: as near the hand's pace as the
// tester's frames come, well inside the 60ms sample either way
// (aria.fm-gt8g).
func glide(tt *ui.Tester, x0, y0, x1, y1 float32, seen func() bool) time.Time {
	const steps = 10
	var at time.Time
	for i := 1; i <= steps; i++ {
		f := float32(i) / steps
		tt.MoveTo(ui.Point{X: x0 + (x1-x0)*f, Y: y0 + (y1-y0)*f})
		if at.IsZero() && seen != nil && seen() {
			at = testNow(tt)
		}
	}
	settle(tt)
	return at
}

// until runs the tester's clock on so that its last frame is d after t0:
// a 1.0 Advance ends with a frame 16ms past what it is given, and each
// input and settle moved the clock already, so a wait measured from an
// event is measured from the clock at it, not added after the steps that
// followed (aria.fm-gt8g).
func until(tt *ui.Tester, t0 time.Time, d time.Duration) {
	if r := t0.Add(d).Sub(testNow(tt)) - 16*time.Millisecond; r >= 0 {
		tt.Advance(r)
	}
}

// The submenu's hover timing: it opens 120ms after the pointer reaches its
// row (SUBMENU_OPEN_MS); a move straight to another row closes it at once;
// a move toward the submenu that crosses another row keeps it for 220ms
// (SUBMENU_CLOSE_MS), long enough to arrive, and arriving keeps it.
func TestMenuSubmenuHoverGrace(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	openRowMenu(t, s, tt, "Neon Grave")
	parent, _ := tt.Find("Add to playlist")
	below := menuRowRect(t, s, tt, "Add to queue")
	x, y := parent.X+parent.W/2, parent.Y+parent.H/2
	by := below.Y + below.H/2
	hoverParent := func() {
		t.Helper()
		tt.MoveTo(ui.Point{X: x - 40, Y: y})
		t0 := testNow(tt)
		settle(tt)
		if tt.HasText("+ New playlist") {
			t.Fatal("the submenu opened the moment the pointer reached its row; the TSX waits 120ms")
		}
		until(tt, t0, 100*time.Millisecond)
		if tt.HasText("+ New playlist") {
			t.Fatal("the submenu opened before 120ms")
		}
		until(tt, t0, 140*time.Millisecond)
		settle(tt)
		if !tt.HasText("+ New playlist") {
			t.Fatalf("the submenu is not open 140ms after the pointer reached its row: %q", tt.Texts())
		}
	}

	// Straight down to the next row: no travel toward the submenu.
	hoverParent()
	glide(tt, x-40, y, x-40, by, nil)
	if tt.HasText("+ New playlist") {
		t.Error("a move straight down to another row left the submenu open")
	}

	// Toward the submenu, crossing the row below on the way: 70px right
	// and one row down, which enters that row halfway.
	hoverParent()
	queue := menuRowIndex(t, s, "Add to queue")
	crossed := glide(tt, x-40, y, x+30, by, func() bool { return s.menu.active == queue })
	if s.menu.active != queue || crossed.IsZero() {
		t.Fatalf("the pointer did not cross onto Add to queue: active %d", s.menu.active)
	}
	if !tt.HasText("+ New playlist") {
		t.Fatal("crossing another row on the way to the submenu closed it at once; the TSX waits 220ms")
	}
	until(tt, crossed, 180*time.Millisecond) // 180ms after the crossing
	if !tt.HasText("+ New playlist") {
		t.Error("the submenu closed before its 220ms grace was up")
	}
	// The pointer arrives in the submenu inside the grace: it stays.
	first, _ := tt.Find("+ New playlist")
	tt.MoveTo(ui.Point{X: first.X + first.W/2, Y: first.Y + first.H/2})
	settle(tt)
	tt.Advance(400 * time.Millisecond)
	settle(tt)
	if !tt.HasText("+ New playlist") {
		t.Error("the submenu closed with the pointer in it")
	}
	shot(t, tt, "menu-submenu-kept-for-the-pointer")

	// Out of the menu altogether, from the submenu: gone 220ms later, and
	// not before.
	tt.MoveTo(ui.Point{X: first.X + first.W + 200, Y: first.Y + first.H/2})
	left := testNow(tt)
	settle(tt)
	until(tt, left, 150*time.Millisecond)
	if !tt.HasText("+ New playlist") {
		t.Error("the submenu closed less than 220ms after the pointer left it")
	}
	until(tt, left, 250*time.Millisecond)
	settle(tt)
	if tt.HasText("+ New playlist") {
		t.Error("the submenu is still open 250ms after the pointer left it")
	}
	if !s.menu.open {
		t.Error("the menu closed with its submenu")
	}
}

// The menu's keys are the menu's whatever had the focus when it opened. A
// row that was clicked holds the focus: without the menu taking the keys,
// Enter would press that row again and the arrows would scroll the page
// under the menu.
func TestMenuKeysBeatAFocusedRow(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	// Click a row where nothing but the row is (left of its duration): it
	// plays, and the row has the focus.
	dur, ok := tt.Find("3:43")
	if !ok {
		t.Fatalf("no Sleeptalk duration: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: dur.X - 200, Y: dur.Y + dur.H/2})
	awaitCall(t, calls, "play-library")
	settle(tt)
	openRowMenu(t, s, tt, "Neon Grave")
	before, _ := tt.Find("Sleeptalk")
	queue := menuRowIndex(t, s, "Add to queue")
	for range queue + 1 {
		press(tt, ui.KeyDown)
	}
	if s.menu.active != queue {
		t.Fatalf("ArrowDown ×%d with a row focused: active %d, want %d", queue+1, s.menu.active, queue)
	}
	if after, _ := tt.Find("Sleeptalk"); after.Y != before.Y {
		t.Errorf("the arrows scrolled the page under the menu: Sleeptalk moved from y=%v to y=%v", before.Y, after.Y)
	}
	drain(calls)
	press(tt, ui.KeyEnter)
	if got := next(t, calls); got != "queue" {
		t.Errorf("Enter with a row focused called %q, want the menu's %q", got, "queue")
	}
	settle(tt)
	if s.menu.open {
		t.Error("Enter left the menu open")
	}
}

// What the menu has no use for still reaches the global keymap, as the 0.8.x app
// listener only swallows Escape: Space toggles playback under an open
// menu, and ArrowRight on a row without a submenu seeks.
func TestMenuLeavesTheKeysItDoesNotUse(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	openRowMenu(t, s, tt, "Neon Grave")
	press(tt, ui.KeyDown) // the first row: no submenu
	drain(calls)
	wasPlaying := s.st.playing
	press(tt, ui.KeySpace)
	settle(tt)
	if s.st.playing == wasPlaying {
		t.Errorf("Space under an open menu did not toggle playback (playing %v)", s.st.playing)
	}
	if !s.menu.open {
		t.Error("Space closed the menu")
	}
	drain(calls)
	press(tt, ui.KeyRight)
	awaitCall(t, calls, "seek")
	if !s.menu.open || s.menu.sub >= 0 {
		t.Errorf("ArrowRight on a row without a submenu: open %v, sub %d", s.menu.open, s.menu.sub)
	}
}

// The panel holds the focus only while the menu is open: closing the menu
// hands it back to whatever had it, as the 0.8.x app's menu never took it.
func TestMenuGivesTheFocusBack(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	if err := tt.Click("Filter library"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.Focused("Filter library") {
		t.Fatal("the filter did not take the focus")
	}
	openRowMenu(t, s, tt, "Neon Grave")
	press(tt, ui.KeyDown)
	if s.menu.active != 0 {
		t.Errorf("ArrowDown with the filter focused: active %d, want 0", s.menu.active)
	}
	press(tt, ui.KeyEscape)
	if s.menu.open {
		t.Fatal("Escape left the menu open")
	}
	settle(tt)
	if !tt.Focused("Filter library") {
		t.Error("closing the menu did not give the focus back to the filter")
	}
}

// A listener with more playlists than the window is tall can still reach
// the last of them in "Add to playlist": the submenu stays inside the
// window and scrolls (aria.fm-i24e.19.48; the 0.8.x app's menu runs off the bottom
// and the rest can't be reached, PARITY.md).
func TestMenuSubmenuScrollsToItsLastPlaylist(t *testing.T) {
	s, tt, calls, rb := rowsShell(t, 1280, 800, false)
	for i := range 40 {
		id := "pl-many-" + itoa(i)
		rb.playlists = append(rb.playlists, types.Playlist{
			ID: id, Name: "Playlist number " + itoa(i+1),
			Owner: types.UserRef{ID: "listener", DisplayName: "Kaylin"},
		})
	}
	onShell(s, tt, func() { s.forget("user:playlists") })
	openRowMenu(t, s, tt, "Neon Grave")
	if err := tt.Click("Add to playlist"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	first, ok := tt.Find("+ New playlist")
	if !ok {
		t.Fatalf("no submenu: %q", tt.Texts())
	}
	if first.Y < 0 || first.Y > 800 {
		t.Fatalf("the submenu's first row is at y=%v", first.Y)
	}
	shot(t, tt, "menu-submenu-many-playlists")
	// Scroll down inside the submenu until the last playlist is in the
	// window, or give up.
	const last = "Playlist number 40"
	inWindow := func() bool {
		r, ok := tt.Find(last)
		return ok && r.H >= 28 && r.Y >= 0 && r.Y+r.H <= 800 // the whole row
	}
	for range 30 {
		if inWindow() {
			break
		}
		tt.Scroll(ui.Point{X: first.X + first.W/2, Y: 400}, 0, 120)
		settle(tt)
	}
	if !inWindow() {
		r, _ := tt.Find(last)
		t.Fatalf("the last of 40 playlists can't be reached: it is at y=%v in a window 800 high", r.Y)
	}
	shot(t, tt, "menu-submenu-many-playlists-scrolled")
	drain(calls)
	if err := tt.Click(last); err != nil {
		t.Fatal(err)
	}
	awaitCall(t, calls, "add-to-playlist")
	settle(tt)
	if !tt.HasText("Added to " + last) {
		t.Errorf("no toast after adding to the last playlist: %+v", s.toasts.items)
	}
}

// ContextMenu.tsx:113-124 paints the menu hidden where it was asked for,
// measures it, and nudges it into the viewport:
//
//	if (nx + r.width > vw - 4) nx = Math.max(4, vw - r.width - 4);
//	if (ny + r.height > vh - 4) ny = Math.max(4, vh - r.height - 4);
//
// Here it was kept in from its 220 minimum and by 8, so a menu a long
// label had widened to 280 ran up to 52 past the window's right edge
// (aria.fm-i24e.33).
func TestRootMenuIsKeptInsideTheWindowAsMeasured(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	const long = "Remove from the longest playlist name there is"
	// A row is inside its card's 1px border and p-1.5.
	card := func() (left, top, right, bottom float32) {
		first, last := found(t, tt, long), found(t, tt, "Last")
		return first.X - 7, first.Y - 7, first.X + first.W + 7, last.Y + last.H + 7
	}
	for _, at := range []struct {
		where string
		x, y  float32
	}{
		// Its 220 minimum would fit 8 clear of the edge; its own width
		// doesn't.
		{"where only its minimum width fits", 1280 - 8 - 220, 200},
		{"in the window's bottom right corner", 1275, 795},
	} {
		wideMenu(s, at.x, at.y)
		settle(tt)
		shot(t, tt, "menu-clamp-"+strings.ReplaceAll(at.where, " ", "-"))
		left, top, right, bottom := card()
		if right-left < 280-0.5 {
			t.Errorf("%s: the menu is %.1f wide; its long row makes the 0.8.x app's 280 wherever it opens", at.where, right-left)
		}
		if !near1(right, 1280-4) {
			t.Errorf("%s: the menu's right edge is at x=%.1f of 1280 (%.1f wide, opened at %.0f); the 0.8.x app keeps it 4 inside, at 1276",
				at.where, right, right-left, at.x)
		}
		if at.y+(bottom-top) > 800-4 && !near1(bottom, 800-4) {
			t.Errorf("%s: the menu's bottom edge is at y=%.1f of 800; the 0.8.x app keeps it 4 inside, at 796", at.where, bottom)
		}
		onShell(s, tt, func() { s.closeMenu() })
		settle(tt)
	}
	// Between its minimum and its maximum the card is as wide as its widest
	// row, whatever that row carries: a glyph, a chevron, an external mark.
	build := func() []menuItem {
		return []menuItem{
			{label: "Add this one to a playlist of mine", icon: "list-plus", trailing: "submenu", submenu: []menuItem{{label: "One"}}},
			{label: "Open it somewhere else", icon: "external-link", trailing: "external"},
			menuSep(),
			{label: "Saved", check: true},
		}
	}
	onShell(s, tt, func() {
		s.menu = menuState{open: true, x: 1270, y: 200, build: build, items: build(), stamp: s.menuStamp(),
			sub: -1, active: -1, hover: -1, asked: map[string]bool{}}
	})
	settle(tt)
	shot(t, tt, "menu-clamp-mid-width")
	row := found(t, tt, "Add this one to a playlist of mine")
	if w := row.W + 14; w <= 225 || w >= 275 {
		t.Fatalf("the menu is %.1f wide: not between its 220 minimum and its 280 maximum", w)
	}
	if right := row.X + row.W + 7; !near1(right, 1280-4) {
		t.Errorf("a menu %.1f wide ends at x=%.1f of 1280; the 0.8.x app keeps it 4 inside, at 1276", row.W+14, right)
	}
	onShell(s, tt, func() { s.closeMenu() })
	settle(tt)
	// One that fits stays at the pointer.
	wideMenu(s, 300, 200)
	settle(tt)
	if left, top, _, _ := card(); !near1(left, 300) || !near1(top, 200) {
		t.Errorf("a menu with room is at %.1f,%.1f; it was opened at 300,200", left, top)
	}
}
