package window

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The artist page's grids are windowed (aria.fm-i24e.32): its sections are
// rows of one list, and a frame builds the cards in view and a row or two
// beyond, not every release and related artist of a large catalog.

// openRoomyArtist opens the artist page of an account with 50 releases and
// 20 related artists, its covers in.
func openRoomyArtist(t *testing.T, w, h int) (*Shell, *ui.Tester, *artistState) {
	t.Helper()
	s, tt := newRoomyShell(t, w, h)
	r := route{kind: "artist", id: fixtureArtistID}
	s.navigate(r)
	retouch(s)
	coversIn(t, tt, s.art)
	restPage(tt)
	return s, tt, pageState(s, r, func() *artistState { return nil })
}

// builtCards are the names of the release and related-artist cards the
// frame built, by the label their own Play button or name carries, each
// once (a card's name is its label and its text).
func builtCards(tt *ui.Tester) (releases, related []string) {
	seen := map[string]bool{}
	for _, s := range tt.Texts() {
		if seen[s] {
			continue
		}
		seen[s] = true
		switch {
		case strings.HasPrefix(s, "Play Release disc-"):
			releases = append(releases, strings.TrimPrefix(s, "Play "))
		case strings.HasPrefix(s, "Related rel-"):
			related = append(related, s)
		}
	}
	return releases, related
}

// scrollArtistToEnd wheels the page down until the list is at its end.
// The cap counts wheels, not wall clock: a page a few thousand pixels tall
// ends in under ten, and under the race detector, with the suite's other
// processes on the same cores, a minute was not enough for those ten
// (aria.fm-2uga).
func scrollArtistToEnd(t *testing.T, tt *ui.Tester, st *artistState) {
	t.Helper()
	const wheels = 100
	for i := 0; st.scroll.MaxY() == 0 || st.scroll.Y() < st.scroll.MaxY()-1; i++ {
		if i == wheels {
			t.Fatalf("the page never reached its end in %d wheels (Y %v of %v)", wheels, st.scroll.Y(), st.scroll.MaxY())
		}
		tt.Wheel(ui.Point{X: 900, Y: 500}, 0, 600, false, 0)
		restPage(tt) // the wheel glides
	}
	restPage(tt)
}

// At the top, the page builds the cards of its first rows, not all 50
// releases and 20 related artists: those were 63 bitmaps decoded with five
// cards in the window. At the end it builds the related artists and none of
// the first releases.
func TestArtistPageBuildsTheCardsInView(t *testing.T) {
	s, tt, st := openRoomyArtist(t, 1600, 900)
	releases, related := builtCards(tt)
	if len(releases) == 0 || len(releases) > 15 || len(related) > 0 {
		t.Errorf("at the top the page built %d release cards and %d related: %q %q", len(releases), len(related), releases, related)
	}
	if _, n := onScreen(s.art); n > 25 {
		t.Errorf("at the top the frame drew %d bitmaps", n)
	}
	scrollArtistToEnd(t, tt, st)
	releases, related = builtCards(tt)
	if len(related) == 0 || len(related) > 10 {
		t.Errorf("at the end the page built %d related cards: %q", len(related), related)
	}
	for _, r := range releases {
		if r == "Release disc-00" || r == "Release disc-01" {
			t.Errorf("at the end the page still built the first release card %q", r)
		}
	}
	shot(t, tt, "artist-window-end")
}

// The page's scroll stands while an album is opened over it and comes back
// as it was, with the same cards.
func TestArtistPageKeepsItsPlaceUnderAnotherPage(t *testing.T) {
	s, tt, st := openRoomyArtist(t, 1600, 900)
	for range 4 {
		tt.Wheel(ui.Point{X: 900, Y: 500}, 0, 500, false, 0)
		restPage(tt)
	}
	restPage(tt)
	y := st.scroll.Y()
	before, _ := builtCards(tt)
	if y < 1000 || len(before) == 0 {
		t.Fatalf("the wheel left the page at Y %v with cards %q", y, before)
	}
	if err := tt.Click(before[len(before)/2]); err != nil {
		t.Fatal(err)
	}
	restPage(tt)
	if r := s.nav.current(); r.kind != "album" {
		t.Fatalf("the card opened %+v", r)
	}
	s.nav.back()
	retouch(s)
	restPage(tt)
	after, _ := builtCards(tt)
	if st.scroll.Y() != y {
		t.Errorf("back on the artist page it is at Y %v, was %v", st.scroll.Y(), y)
	}
	if strings.Join(after, ",") != strings.Join(before, ",") {
		t.Errorf("back on the artist page it built %q, was %q", after, before)
	}
}

// "Fans also like" and its Show all, reached by scrolling in a window that
// shows the section only at the end: Show all adds its rows, which the list
// then scrolls to, and Show less takes them away.
func TestArtistShowAllRelatedInAWindowedPage(t *testing.T) {
	s, tt, st := openRoomyArtist(t, 1280, 700)
	cols := s.pageColumns()
	scrollArtistToEnd(t, tt, st)
	_, related := builtCards(tt)
	if len(related) != 2*cols {
		t.Fatalf("collapsed, Fans also like built %d cards at 1280 (%d columns, two rows): %q", len(related), cols, related)
	}
	// Two rows of cards cardMin wide or more stand taller than the window
	// leaves under the title (aria.fm-0hrx.34): back up to its pill.
	for deadline := time.Now().Add(time.Minute); ; {
		if r, ok := tt.Find("Show all"); ok && r.H > 0 && r.Y > 60 && r.Y+r.H < 640 {
			break
		}
		tt.Wheel(ui.Point{X: 900, Y: 400}, 0, -200, false, 0)
		restPage(tt)
		if time.Now().After(deadline) {
			t.Fatalf("Show all never came into the window (Y %v)", st.scroll.Y())
		}
	}
	if err := tt.Click("Show all"); err != nil {
		t.Fatal(err)
	}
	restPage(tt)
	scrollArtistToEnd(t, tt, st)
	if last := fmt.Sprintf("Related rel-%02d", min(20, 4*cols)-1); !tt.HasText(last) || !tt.HasText("Show less") {
		t.Errorf("after Show all the end of the page has %q", tt.Texts())
	}
	// The pill is rows above the end now: back up to it, as a listener does.
	for deadline := time.Now().Add(time.Minute); ; {
		if r, ok := tt.Find("Show less"); ok && r.H > 0 && r.Y > 60 && r.Y+r.H < 640 {
			break
		}
		tt.Wheel(ui.Point{X: 900, Y: 400}, 0, -200, false, 0)
		restPage(tt)
		if time.Now().After(deadline) {
			t.Fatalf("Show less never came into the window (Y %v)", st.scroll.Y())
		}
	}
	if err := tt.Click("Show less"); err != nil {
		t.Fatal(err)
	}
	restPage(tt)
	scrollArtistToEnd(t, tt, st)
	if tt.HasText(fmt.Sprintf("Related rel-%02d", 2*cols)) || !tt.HasText("Show all") {
		t.Errorf("after Show less the end of the page has %q", tt.Texts())
	}
}

// Tab walks the cards in order through rows the window doesn't show yet:
// the list builds the row past the focus and scrolls the focused card into
// view, so every release is reached, as when the page built them all.
func TestTabReachesEveryCardOfAWindowedArtistPage(t *testing.T) {
	_, tt, st := openRoomyArtist(t, 1600, 900)
	if err := tt.Click("Show all 10"); err != nil { // a button on the page to start from
		t.Fatal(err)
	}
	settle(tt)
	seen := map[string]bool{}
	for range 400 {
		tt.Key(0, ui.KeyTab)
		settle(tt)
		for _, name := range []string{"Release disc-49", "Related rel-09"} {
			if tt.Focused(name) || tt.Focused("Play "+name) {
				seen[name] = true
			}
		}
		if seen["Related rel-09"] {
			break
		}
	}
	if !seen["Related rel-09"] {
		t.Fatalf("400 Tabs didn't reach the last related artist (Y %v of %v)", st.scroll.Y(), st.scroll.MaxY())
	}
	if !seen["Release disc-49"] {
		t.Error("Tab skipped the last release card on its way to the related artists")
	}
	if r, ok := tt.Find("Related rel-09"); !ok || r.Y < 0 || r.Y+r.H > 900 {
		t.Errorf("the focused card is at %+v, out of the window", r)
	}
}
