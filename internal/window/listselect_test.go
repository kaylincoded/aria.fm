package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A track list is one Tab stop, its rows moved among with the arrows
// (aria.fm-q8sq): Up, Down, Home and End choose a row, Enter plays it,
// Shift+F10 opens its menu, and a ring shows the row the keys are on. A
// screen reader reads the list as a list box and each row as an option
// named for its song. The links inside a row are the pointer's: the
// keyboard reaches the album and the artists through the row's menu
// (aria.fm-2eep).

// tabsTo presses Tab until label has the focus and returns how many
// presses it took, failing past limit.
func tabsTo(t *testing.T, tt *ui.Tester, label string, limit int) int {
	t.Helper()
	for n := 1; n <= limit; n++ {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if tt.Focused(label) {
			settle(tt)
			return n
		}
	}
	t.Fatalf("Tab does not reach %q in %d presses", label, limit)
	return 0
}

// chosenRow returns the name of the option the list box labeled list has
// chosen, "" for none.
func chosenRow(tt *ui.Tester, list string) string { return chosenOption(tt, list).Name }

// chosenOption is the option the list box labeled list has chosen.
func chosenOption(tt *ui.Tester, list string) ui.AccessInfo {
	in := false
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RoleList {
			in = n.Name == list
			continue
		}
		if in && n.Role == ui.RoleListItem && n.Selected {
			return n
		}
	}
	return ui.AccessInfo{}
}

func TestTheQueueIsAFewTabsAway(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	arrive(tt)
	edit(s, tt, func() { s.showPanel(panelQueue) })
	settle(tt)
	// Some 330 presses while every row and its links were stops.
	if n := tabsTo(t, tt, queueListLabel, 60); n > 60 {
		t.Errorf("the queue's list is %d Tabs away", n)
	}
}

func TestTheArrowsMoveAmongALibrarysRowsAndEnterPlaysOne(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	arrive(tt)
	tabsTo(t, tt, libraryListLabel, 60)
	first := chosenRow(tt, libraryListLabel)
	if first == "" {
		t.Fatalf("the list took the focus with no row chosen")
	}
	press(tt, ui.KeyDown)
	second := chosenRow(tt, libraryListLabel)
	if second == "" || second == first {
		t.Fatalf("Down moved the choice from %q to %q", first, second)
	}
	if !tt.Focused(libraryListLabel) {
		t.Fatalf("Down took the focus off the list")
	}
	press(tt, ui.KeyUp)
	if got := chosenRow(tt, libraryListLabel); got != first {
		t.Errorf("Up chose %q, want %q back", got, first)
	}
	press(tt, ui.KeyDown)
	drain(calls)
	press(tt, ui.KeyEnter)
	if got := next(t, calls); got != "play-library" {
		t.Errorf("Enter on a chosen row called %q", got)
	}
	if s.askedTrack == nil || s.askedTrack.Name != second {
		t.Errorf("Enter played %v, want %q", s.askedTrack, second)
	}
}

func TestATrackListReadsAsAListBoxOfSongs(t *testing.T) {
	_, tt, _ := newTestShell(t, 1280, 800, false)
	arrive(tt)
	tabsTo(t, tt, libraryListLabel, 60)
	press(tt, ui.KeyDown)
	chosen := chosenRow(tt, libraryListLabel)
	var list *ui.AccessInfo
	options := 0
	for _, n := range tt.AccessAll() {
		switch {
		case n.Role == ui.RoleList && n.Name == libraryListLabel:
			list = &n
		case list != nil && n.Role == ui.RoleListItem:
			options++
		}
	}
	if list == nil {
		t.Fatalf("no list box named %q", libraryListLabel)
	}
	if options == 0 || chosen == "" {
		t.Fatalf("the list box holds %d options, %q chosen", options, chosen)
	}
	// Assistive technology is on the chosen option, the list's active
	// descendant, the list keeping the keyboard focus.
	for _, n := range tt.AccessAll() {
		if n.Focused && n.Name != chosen {
			t.Errorf("assistive technology is on %q (%v), not the chosen %q", n.Name, n.Role, chosen)
		}
	}
	if !tt.Focused(libraryListLabel) {
		t.Errorf("the list does not have the keyboard focus")
	}
	// Tab leaves the list, not for a link or button inside one of its
	// rows: those are the pointer's (aria.fm-2eep).
	tt.Key(0, ui.KeyTab)
	settle(tt)
	for _, n := range tt.AccessAll() {
		if n.Focused && (n.Name == chosen || n.Name == "Like" || n.Name == "Add to queue") {
			t.Errorf("Tab from the list landed on %q (%v) inside a row", n.Name, n.Role)
		}
	}
}

func TestShiftF10OpensTheChosenRowsMenu(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	arrive(tt)
	tabsTo(t, tt, libraryListLabel, 60)
	press(tt, ui.KeyDown)
	chosen := chosenRow(tt, libraryListLabel)
	row := place(t, tt, chosen)
	tt.Key(ui.Shift, ui.KeyF10)
	settle(tt)
	if !s.menu.open {
		t.Fatalf("Shift+F10 on the list opens no menu")
	}
	if s.menu.y < row.Y || s.menu.y > row.Y+row.H+8 {
		t.Errorf("the menu opened at y=%v, away from the chosen row at %+v", s.menu.y, row)
	}
	// It is the chosen row's menu, with the row's album and artist in it.
	menuRowIndex(t, s, "Go to album")
	queue := menuRowIndex(t, s, "Add to queue")
	for s.menu.active != queue {
		press(tt, ui.KeyDown)
	}
	drain(calls)
	press(tt, ui.KeyEnter)
	if got := next(t, calls); got != "queue" {
		t.Errorf("Enter on Add to queue called %q", got)
	}
	settle(tt)
	if s.menu.open || !tt.Focused(libraryListLabel) {
		t.Errorf("after the menu: open=%v, the list has the focus=%v", s.menu.open, tt.Focused(libraryListLabel))
	}
}

// The row the keys are on is ringed, in the focus color, at 3:1 against
// the page (WCAG 1.4.11), as the menu's keyed row is.
func TestTheChosenRowIsRinged(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	arrive(tt)
	tabsTo(t, tt, libraryListLabel, 60)
	press(tt, ui.KeyDown)
	chosen := chosenRow(tt, libraryListLabel)
	var b ui.Rect
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RoleListItem && n.Name == chosen {
			b = n.Bounds
		}
	}
	if b.W == 0 {
		t.Fatalf("no option %q", chosen)
	}
	shot(t, tt, "listselect-ring")
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / 1280
	// The ring's left edge, a pixel in from the option's, halfway down.
	x, y := int((b.X+1)*scale), int((b.Y+b.H/2)*scale)
	edge := img.RGBAAt(x, y)
	inside := img.RGBAAt(int((b.X+12)*scale), int((b.Y+3)*scale))
	if c := contrastOf(edge, inside); c < 3 {
		t.Errorf("the chosen row's edge %v against %v is %.2f:1, want 3:1 (focus color %v)", edge, inside, c, focusColor(&s.k))
	}
}

// The album, playlist and station pages' lists are track lists too: their
// header is no choice, the keys start on the first track, and Enter plays
// the chosen one in the page's context.
func TestADetailPagesTracksAreOneTabStop(t *testing.T) {
	for _, c := range []struct {
		r     route
		label string
		call  string
	}{
		{route{kind: "album", id: "al-1"}, albumListLabel, "play-context"},
		{route{kind: "playlist", id: "pl-1"}, playlistLabel, "play-context"},
		{route{kind: "station", id: fixtureStationSeed}, stationListLabel, "play-station"},
	} {
		t.Run(c.r.kind, func(t *testing.T) {
			s, tt, calls := newTestShell(t, 1280, 800, false)
			s.navigate(c.r)
			retouch(s)
			arrive(tt)
			tabsTo(t, tt, c.label, 80)
			first := chosenRow(tt, c.label)
			if first == "" {
				t.Fatalf("the list took the focus with no track chosen")
			}
			// Its options are its tracks: the page's header is none.
			in := false
			for _, n := range tt.AccessAll() {
				if n.Role == ui.RoleList {
					in = n.Name == c.label
					continue
				}
				if in && n.Role == ui.RoleListItem {
					if n.Name != first {
						t.Errorf("the list's first option is %q, before the first track %q", n.Name, first)
					}
					break
				}
			}
			press(tt, ui.KeyHome)
			if got := chosenRow(tt, c.label); got != first {
				t.Errorf("Home chose %q, want the first track %q: the header is no choice", got, first)
			}
			// End, as the album's second track is the one playing, which
			// Enter would pause as a press on it does.
			// By place, not name: the playlist's songs repeat.
			top := chosenOption(tt, c.label).Bounds.Y
			press(tt, ui.KeyEnd)
			end := chosenOption(tt, c.label)
			second := end.Name
			if second == "" || end.Bounds.Y <= top && second == first {
				t.Fatalf("End moved the choice from %q to %q at %v", first, second, end.Bounds)
			}
			drain(calls)
			press(tt, ui.KeyEnter)
			if got := next(t, calls); got != c.call {
				t.Errorf("Enter called %q, want %q", got, c.call)
			}
			if s.askedTrack == nil || s.askedTrack.Name != second {
				t.Errorf("Enter played %v, want %q", s.askedTrack, second)
			}
		})
	}
}
