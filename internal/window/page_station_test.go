package window

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

// testerShell pairs the tester with the fixture's call log, which the
// artist and station tests both drive.
type testerShell struct {
	tt    *ui.Tester
	calls chan string
}

func openStation(t *testing.T, seed string, w, h int) (*Shell, *testerShell) {
	t.Helper()
	s, tt, calls := newTestShell(t, w, h, false)
	s.navigate(route{kind: "station", id: seed})
	retouch(s)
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

// The header Play starts the station in the order shown, and says so. The
// window is tall enough for the whole snapshot: in a shorter one the page
// opens centered on the playing row, with the header scrolled away.
func TestStationPlayStartsInOrder(t *testing.T) {
	_, h := openStation(t, fixtureStationSeed, 1280, 1400)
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
	h.tt.ClickAt(ui.Point{X: dur.X + dur.W/2, Y: dur.Y + dur.H/2})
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
	if !h.tt.HasText("This page could not be loaded.") {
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
	if !h.tt.HasText("This page could not be loaded.") {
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
	if !tt.HasText("This page could not be loaded.") {
		t.Errorf("an unknown seed: %q", tt.Texts())
	}
}

func TestStationScreenshots(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{1600, 900}, {1100, 760}, {800, 700}, {622, 685}, {420, 760}} {
		_, h := openStation(t, fixtureStationSeed, sz.w, sz.h)
		shot(t, h.tt, fmt.Sprintf("station-%dx%d", sz.w, sz.h))
	}
}

// rowMiddle is where the row named name sits, by its middle.
func rowMiddle(t *testing.T, tt *ui.Tester, name string) float32 {
	t.Helper()
	r, ok := tt.Find(name)
	if !ok {
		t.Fatalf("no %q row: %q", name, tt.Texts())
	}
	return r.Y + r.H/2
}

// StationPage.tsx:50-55 centers the playing row (scrollRowToCenter) when
// the station loads and again each time the track changes, where the port
// nudged it to the edge once and then left it (aria.fm-i24e.19.25).
func TestStationCentersThePlayingRow(t *testing.T) {
	s, tt, _ := newTestShell(t, 1100, 800, false)
	r := route{kind: "station", id: fixtureStationSeed}
	s.navigate(r)
	retouch(s)
	restPage(tt)
	// The page is 680 high under the 40px back bar: its middle is y=380.
	if mid := rowMiddle(t, tt, "Pale Moonlight"); mid < 330 || mid > 430 {
		t.Errorf("playing row not centered on arrival: y=%.0f, the page's middle is 380", mid)
	}
	shot(t, tt, "station-centered-1100")
	// The station moves on to Hollow Hymn, row 10 of 12. Two rows from the
	// end there isn't the content to center it in a page this tall, and
	// scrollTo stops at the end of the content: the list goes as far as it
	// can.
	st := pageState(s, r, func() *stationState { return nil })
	playing(s, tt, &fixtureTopTracks[9], 1000)
	restPage(tt)
	if mid := rowMiddle(t, tt, "Hollow Hymn"); st.scroll.Y() != st.scroll.MaxY() || mid > 720 {
		t.Errorf("the list did not go to its end for a playing row near it: Y %.0f of %.0f, row at y=%.0f", st.scroll.Y(), st.scroll.MaxY(), mid)
	}
	shot(t, tt, "station-after-track-change-1100")

	// In a page short enough for the row to reach the middle, it does: 300
	// high under the back bar, middle y=190.
	s, tt, _ = newTestShell(t, 1100, 420, false)
	s.navigate(r)
	retouch(s)
	restPage(tt)
	if mid := rowMiddle(t, tt, "Pale Moonlight"); mid < 180 || mid > 200 {
		t.Errorf("playing row not centered on arrival in a short page: y=%.0f, the page's middle is 190", mid)
	}
	playing(s, tt, &fixtureTopTracks[9], 1000)
	restPage(tt)
	if mid := rowMiddle(t, tt, "Hollow Hymn"); mid < 180 || mid > 200 {
		t.Errorf("new playing row not centered after the track changed: y=%.0f, the page's middle is 190", mid)
	}
	shot(t, tt, "station-after-track-change-420h")
}

// StationPage's effect runs on [station, currentTrackUri]: every track
// change brings the new current row into view.
func TestStationFollowsThePlayingTrack(t *testing.T) {
	const wh = 420
	s, h := openStation(t, fixtureStationSeed, 1280, wh)
	tt := h.tt
	view, _ := s.b.GetStation(fixtureStationSeed)
	next := view.Tracks[9] // Hollow Hymn: in this station alone
	inView := func(name string) bool {
		r, ok := tt.Find(name)
		return ok && r.H >= 50 && r.Y >= 0 && r.Y+r.H <= wh
	}
	restPage(tt)
	if !inView(s.st.track.Name) {
		t.Errorf("the playing row, %q, is out of view on arrival", s.st.track.Name)
	}
	if inView(next.Name) {
		t.Fatalf("%q is already in view; nothing to follow", next.Name)
	}
	pagesEmitter(s).Emit(app.WireEvent("playback:state", &types.PlaybackState{Item: &next, IsPlaying: true, RepeatState: "off"}))
	restPage(tt)
	if s.st.track.URI != next.URI {
		t.Fatalf("the bar did not move on: %q", s.st.track.Name)
	}
	shot(t, tt, "station-follow")
	if !inView(next.Name) {
		t.Errorf("the station moved on to %q and the list did not bring it into view", next.Name)
	}
}

// The aim is the effect's, on a change of the station or the track, not a
// hold: between changes the list is the listener's to scroll.
func TestStationAimsOnlyWhenTheTrackChanges(t *testing.T) {
	s, tt, _ := newTestShell(t, 1100, 500, false)
	r := route{kind: "station", id: fixtureStationSeed}
	s.navigate(r)
	retouch(s)
	restPage(tt)
	st := pageState(s, r, func() *stationState { return nil })
	aimed := st.scroll.Y()
	if aimed <= 0 {
		t.Fatalf("the station did not scroll to the playing row: Y %v of %v", aimed, st.scroll.MaxY())
	}
	tt.Wheel(ui.Point{X: 700, Y: 300}, 0, -400, false, 0)
	restPage(tt)
	if st.scroll.Y() >= aimed {
		t.Fatalf("the wheel did not move the list: Y %v", st.scroll.Y())
	}
	// The clock ticks, the listener pauses: the track is the same one.
	onWindow(s, func(now time.Time) { s.st.playerEvent(false, now) })
	restPage(tt)
	if st.scroll.Y() >= aimed {
		t.Errorf("the list went back to the playing row with no change of track: Y %v", st.scroll.Y())
	}
	// A track that isn't in the snapshot moves nothing.
	away := st.scroll.Y()
	elsewhere := fixtureTrack("Elsewhere", "Dark Sun", 200_000, 2)
	playing(s, tt, &elsewhere, 0)
	restPage(tt)
	if st.scroll.Y() != away {
		t.Errorf("a track outside the station moved the list: Y %v, was %v", st.scroll.Y(), away)
	}
}

// The same track twice in a snapshot: the ref lands on the last row that
// is current, which is the one the TSX centers.
func TestStationAimIsTheLastCurrentRow(t *testing.T) {
	tracks := []types.Track{{URI: "a"}, {URI: "b"}, {URI: "a"}, {URI: "c"}}
	for uri, want := range map[string]int{"a": 2, "b": 1, "c": 3, "d": -1, "": -1} {
		if got := lastRowOf(tracks, uri); got != want {
			t.Errorf("lastRowOf(%q) = %d, want %d", uri, got, want)
		}
	}
}

// A station under another page chases nothing: the track changes, the row
// to center has no box there, and the window is left at rest. Back in
// front, the list is on the new row.
func TestBuriedStationWaitsToCenter(t *testing.T) {
	s, tt, _ := newTestShell(t, 1100, 420, false)
	r := route{kind: "station", id: fixtureStationSeed}
	s.navigate(r)
	retouch(s)
	restPage(tt)
	s.navigate(route{kind: "artist", id: "ar-holding-absence"})
	retouch(s)
	restPage(tt)
	onWindow(s, func(now time.Time) {
		s.st.apply(&types.PlaybackState{Item: &fixtureTopTracks[9], IsPlaying: false, RepeatState: "off"}, now)
	})
	restPage(tt)
	// The frames that did work: v0.11 counted the views built, one a
	// frame (aria.fm-gt8g).
	before := tt.Stats().Frames
	tt.Advance(5 * time.Second)
	if n := tt.Stats().Frames - before; n > 10 {
		t.Errorf("the view was built %d times in 5 idle, paused seconds with a station waiting to center under another page", n)
	}
	s.nav.back()
	retouch(s)
	restPage(tt)
	if mid := rowMiddle(t, tt, "Hollow Hymn"); mid < 180 || mid > 200 {
		t.Errorf("back on the station, the playing row is at y=%.0f; the page's middle is 190", mid)
	}
}
