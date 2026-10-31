package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// testerShell pairs the tester with the fixture's call log, which the
// artist and station tests both drive.
type testerShell struct {
	tt    *ui.Tester
	calls chan string
}

func openStation(t *testing.T, seed string, w, h int) (*shell, *testerShell) {
	t.Helper()
	s, tt, calls := newTestShell(t, w, h, false)
	s.navigate(route{kind: "station", id: seed})
	settle(tt)
	return s, &testerShell{tt: tt, calls: calls}
}

func TestStationPageShowsSnapshot(t *testing.T) {
	_, h := openStation(t, fixtureStationSeed, 1280, 800)
	for _, want := range []string{
		"RADIO", "Dayseeker Radio", "An endless mix of similar tracks.", "Play",
		"Sleeptalk", "Hollow Hymn",
	} {
		if !h.tt.HasText(want) {
			t.Errorf("no %q among %q", want, h.tt.Texts())
		}
	}
	// The snapshot is a preview, not a playlist: no numbering, so the rows
	// carry artwork and their artists.
	if !h.tt.HasText("Dayseeker") {
		t.Errorf("rows lost their artists: %q", h.tt.Texts())
	}
}

// The header Play starts the station in the order shown, and says so.
func TestStationPlayStartsInOrder(t *testing.T) {
	_, h := openStation(t, fixtureStationSeed, 1280, 800)
	if err := h.tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, h.calls); got != "play-station" {
		t.Errorf("station Play called %q", got)
	}
	settle(h.tt)
	if !h.tt.HasText("Starting radio…") {
		t.Errorf("no toast after Play: %q", h.tt.Texts())
	}
}

// A row click plays the station from that track on — PlayStation, not the
// generic Play that would clear the active station.
func TestStationRowKeepsTheStation(t *testing.T) {
	s, h := openStation(t, fixtureStationSeed, 1280, 1400)
	// The row's title is a link to the album, as every TrackRow's is, so the
	// row itself is clicked over its duration, which takes no clicks of its
	// own. 3:56 is Hollow Hymn's alone in this snapshot.
	dur, ok := h.tt.Find("3:56")
	if !ok {
		t.Fatalf("no Hollow Hymn row: %q", h.tt.Texts())
	}
	h.tt.ClickAt(dur.X+dur.W/2, dur.Y+dur.H/2)
	if got := next(t, h.calls); got != "play-station" {
		t.Errorf("a row called %q", got)
	}
	settle(h.tt)
	// playFrom marks nothing pending: the station restarts, not one track.
	if s.pendingPlayURI != "" {
		t.Errorf("a station row marked %q pending", s.pendingPlayURI)
	}
}

func TestStationErrorRetries(t *testing.T) {
	s, h := openStation(t, "spotify:artist:nope", 1280, 800)
	if !h.tt.HasText("Couldn't load this radio") {
		t.Fatalf("a bad seed: %q", h.tt.Texts())
	}
	shot(t, h.tt, "station-error-1280")
	key := "station:spotify:artist:nope"
	first, ok := s.cache[key]
	if !ok {
		t.Fatal("the station was never fetched")
	}
	if err := h.tt.Click("Try again"); err != nil {
		t.Fatal(err)
	}
	settle(h.tt)
	// Try again drops the failed fetch, so the next frame fetches again
	// rather than redrawing the cached failure.
	if again := s.cache[key]; again == first {
		t.Error("Try again reused the failed fetch")
	}
	if !h.tt.HasText("Couldn't load this radio") {
		t.Errorf("after the retry: %q", h.tt.Texts())
	}
}

// A station seeded from a track menu's Go to radio is reachable from the
// library, which is how a listener gets here.
func TestStationFromTrackMenu(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	if err := tt.RightClick("Neon Grave"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Go to radio"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	r := s.nav.current()
	if r.kind != "station" || r.id != "spotify:track:fx-2-Neon Grave" {
		t.Fatalf("Go to radio went to %+v", r)
	}
	// No station for that seed in the fixture, so the page says so rather
	// than spinning forever.
	if !tt.HasText("Couldn't load this radio") {
		t.Errorf("an unknown seed: %q", tt.Texts())
	}
}

func TestStationScreenshots(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{1600, 900}, {1100, 760}, {800, 700}, {622, 685}, {420, 760}} {
		_, h := openStation(t, fixtureStationSeed, sz.w, sz.h)
		shot(t, h.tt, fmt.Sprintf("station-%dx%d", sz.w, sz.h))
	}
}
