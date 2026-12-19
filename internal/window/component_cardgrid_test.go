package window

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Card grids size by the narrowest a card may be, cardMin, not by a count
// of columns for each breakpoint (aria.fm-0hrx.34).

// cardWide is how wide each of cols cards is that share room, gap apart.
func cardWide(room, gap float32, cols int) float32 {
	return (room - gap*float32(cols-1)) / float32(cols)
}

// A row holds as many cards as fit at cardMin or wider, and no more: one
// more would make every card narrower than cardMin. Two stand in a row
// however narrow it is.
func TestCardsAcrossFitAtTheLeastWidth(t *testing.T) {
	for _, gap := range []float32{cardGap, statsRowGap} {
		for room := float32(200); room <= 6000; room += 7 {
			cols := cardsAcross(room, gap)
			if cols < 2 {
				t.Fatalf("%v wide, %d cards to a row", room, cols)
			}
			if wide := cardWide(room, gap, cols); cols > 2 && wide < cardMin {
				t.Errorf("%v wide with a gap of %v, %d cards are %v wide each", room, gap, cols, wide)
			}
			if more := cardWide(room, gap, cols+1); more >= cardMin {
				t.Errorf("%v wide with a gap of %v, %d cards where %d fit at %v", room, gap, cols, cols+1, more)
			}
		}
	}
	if got := cardsAcross(300, cardGap); got != 2 {
		t.Errorf("a grid 300 wide has %d cards to a row, want 2", got)
	}
}

// cardBox is the box of the button named name, which a card is.
func cardBox(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	a, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok {
		t.Fatalf("no card %q among %q", name, tt.Texts())
	}
	return a.Bounds
}

// wholeRow checks that names are one row of cards, each between cardMin
// and 240 wide, and that the card after them, if it shows, begins the
// next row under the first.
func wholeRow(t *testing.T, tt *ui.Tester, where string, names []string, next string) {
	t.Helper()
	first := cardBox(t, tt, names[0])
	for _, name := range names {
		r := cardBox(t, tt, name)
		if r.Y != first.Y {
			t.Errorf("%s: %q is at %+v, not in the row of %q at %+v", where, name, r, names[0], first)
		}
		if r.W < cardMin || r.W > 240 {
			t.Errorf("%s: %q is %v wide, want %v to 240", where, name, r.W, cardMin)
		}
	}
	if next == "" {
		return
	}
	if a, ok := tt.AccessByRole(ui.RoleButton, next); ok && (a.Bounds.Y <= first.Y || a.Bounds.X != first.X) {
		t.Errorf("%s: %q is at %+v, not under %q at %+v", where, next, a.Bounds, names[0], first)
	}
}

// At 2560 with the sidebar open a Library tab's cards are 210 to 240 wide,
// as many to a row as that makes; on a narrow window there are two.
func TestLibraryCardsStandAtTheLeastWidth(t *testing.T) {
	const n = 40
	s, tt, _ := newFlakyShell(t, 2560, 1400, true, func(b *flaky) { b.albums = coverAlbums(n) })
	if s.sidebarCollapsed() {
		t.Fatal("the sidebar is folded at 2560")
	}
	onShell(s, tt, func() { s.selectTab("albums") })
	settle(tt)
	cols := s.pageColumns()
	if cols < 8 {
		t.Fatalf("%d cards to a row at 2560", cols)
	}
	names := make([]string, cols)
	for i := range names {
		names[i] = fmt.Sprintf("Grid grid-%03d", i)
	}
	wholeRow(t, tt, "at 2560", names, fmt.Sprintf("Grid grid-%03d", cols))

	s, tt, _ = newFlakyShell(t, 520, 900, true, func(b *flaky) { b.albums = coverAlbums(n) })
	onShell(s, tt, func() { s.selectTab("albums") })
	settle(tt)
	if got := s.pageColumns(); got != 2 {
		t.Errorf("%d cards to a row at 520, want 2", got)
	}
	a, b, c := cardBox(t, tt, "Grid grid-000"), cardBox(t, tt, "Grid grid-001"), cardBox(t, tt, "Grid grid-002")
	if b.Y != a.Y || c.Y <= a.Y || c.X != a.X {
		t.Errorf("at 520 the first cards are at %+v, %+v and %+v: want two to a row", a, b, c)
	}
}

// The Overview's top artists and albums are a whole row at 2560: the page
// asks for enough of them to fill it.
func TestStatsCardsFillTheRowAtTheLeastWidth(t *testing.T) {
	s, tt, _ := newTestShell(t, 2560, 2300, false)
	s.b.(*fixture).stats.plays = statsMany
	onShell(s, tt, func() { s.nav.reset("stats") })
	arrive(tt)
	cols := s.statsColumns()
	if cols <= 6 {
		t.Fatalf("%d cards to a row at 2560", cols)
	}
	names := make([]string, cols)
	for i := range names {
		names[i] = fmt.Sprintf("Artist %02d", i)
	}
	wholeRow(t, tt, "the top artists at 2560", names, "")
	if _, ok := tt.AccessByRole(ui.RoleButton, fmt.Sprintf("Artist %02d", cols)); ok {
		t.Errorf("the top artists run past one row of %d", cols)
	}
}

// On the artist page "Fans also like" is whole rows of the cards the width
// makes, and a section of fewer releases than a row holds keeps the
// column's width, its cards from the left.
func TestArtistCardsStandAtTheLeastWidth(t *testing.T) {
	s, h := openArtist(t, 2560, 2600)
	tt := h.tt
	cols := s.pageColumns()
	shown := wholeRows(len(fixtureRelatedOrder), cols, 2)
	if shown != cols {
		t.Fatalf("Fans also like shows %d of %d at %d to a row", shown, len(fixtureRelatedOrder), cols)
	}
	var names []string
	for _, a := range fixtureRelatedOrder[:shown] {
		names = append(names, a.Name)
	}
	wholeRow(t, tt, "Fans also like at 2560", names, "")
	if a := fixtureRelatedOrder[shown]; tt.HasText(a.Name) {
		t.Errorf("Fans also like shows %q past its whole row", a.Name)
	}
	if slices.Contains(tt.Texts(), "Show all") {
		t.Errorf("Show all with nothing more to show: %q", tt.Texts())
	}

	// Albums are three, newest first: they keep the column's width, from
	// the left.
	first, second := place(t, tt, "Play Dark Sun"), place(t, tt, "Play Creature In The Black Night")
	room := s.pageWidth() - 2*libraryPadX(2560) - scrollGutter
	want := cardWide(room, cardGap, cols) + cardGap
	if d := second.X - first.X; d < want-1 || d > want+1 {
		t.Errorf("the albums stand %v apart, want a column and a gap, %v", d, want)
	}
	if left := 2560 - s.pageWidth() + libraryPadX(2560); first.X > left+want {
		t.Errorf("the first album's Play is at %v, not in the first column from %v", first.X, left)
	}
}

// The Library, the Stats Overview and an artist page at the widths the
// owner looks at, for the eye (ARIA_SHOTS).
func TestCardGridScreenshots(t *testing.T) {
	for _, w := range []int{2560, 1600, 1100, 800, 520} {
		s, tt, _ := newTestShell(t, w, 1300, false)
		onShell(s, tt, func() { s.selectTab("albums") })
		settle(tt)
		shot(t, tt, fmt.Sprintf("cards-library-%d", w))

		s, tt, _ = newTestShell(t, w, 1300, false)
		s.b.(*fixture).stats.plays = statsMany
		onShell(s, tt, func() { s.nav.reset("stats") })
		arrive(tt)
		shot(t, tt, fmt.Sprintf("cards-stats-%d", w))

		_, h := openArtist(t, w, 2600)
		shot(t, h.tt, fmt.Sprintf("cards-artist-%d", w))
	}
}
