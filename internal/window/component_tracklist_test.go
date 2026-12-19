package window

import (
	"fmt"
	"math"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

// longBackend is the fixture with one playlist of n tracks, whichever id is
// asked for, and no track saved. checks counts the saved-state requests.
type longBackend struct {
	*fixture
	n      int
	checks atomic.Int64
}

func longTrack(i int) types.Track {
	t := fixtureTrack(fmt.Sprintf("Track %d", i), "Album", 180_000, i%3)
	t.ID, t.URI = fmt.Sprintf("big-%d", i), fmt.Sprintf("track:big-%d", i)
	return t
}

func (b *longBackend) GetPlaylist(id string) (*types.Playlist, error) {
	items := make([]types.PlaylistTrack, b.n)
	for i := range items {
		tr := longTrack(i)
		items[i] = types.PlaylistTrack{Track: &tr}
	}
	return &types.Playlist{
		ID: id, URI: "playlist:" + id, Name: "Long",
		Tracks: &types.PlaylistTracksPage{Items: items, Total: b.n},
	}, nil
}

func (b *longBackend) CheckSavedTracks(ids []string) ([]bool, error) {
	b.checks.Add(1)
	return make([]bool, len(ids)), nil
}

// longList is what opening a playlist of n tracks costs, by the QA sweep's
// method (qa-robust-7): the time to open it and come to rest, and the time
// one frame takes to build with the library in front, with the playlist
// in front, and with it one page down the stack.
type longList struct {
	n                         int
	base, open, front, buried time.Duration
	openBuilds, checks        int64
	// rows is how many of the playlist's rows the frame in front built.
	rows int
}

func (l longList) String() string {
	return fmt.Sprintf("%6d tracks: library frame %v | open took %v over %d builds, %d CheckSavedTracks calls | frame with it in front %v (%d rows built) | frame with it one page down %v",
		l.n, l.base.Round(100*time.Microsecond), l.open.Round(time.Millisecond), l.openBuilds, l.checks,
		l.front.Round(100*time.Microsecond), l.rows, l.buried.Round(100*time.Microsecond))
}

func measureLongList(t *testing.T, n int, limit time.Duration) longList {
	t.Helper()
	RegisterFonts()
	b := &longBackend{fixture: newFixture(), n: n}
	newFlight()
	s := newShell(b, func(fn func()) { testUpdates <- fn })
	testShell = s
	var builds atomic.Int64
	tt, start := newTesterNow(func() { builds.Add(1); s.view() }, 1280, 800)
	loadFixture(s, start, true)
	settle(tt)
	frame := func() time.Duration {
		var best time.Duration
		for i := range 3 {
			before := builds.Load()
			start := time.Now()
			tt.MoveTo(ui.Point{X: float32(600 + i), Y: 400}) // the cheapest thing that builds the view
			d := time.Since(start)
			if k := builds.Load() - before; k > 0 {
				d /= time.Duration(k)
			}
			if best == 0 || d < best {
				best = d
			}
		}
		return best
	}
	out := longList{n: n, base: frame()}
	// Open it, and time until the page has stopped asking for work.
	start, b0 := time.Now(), builds.Load()
	onShell(s, tt, func() { s.navigate(route{kind: "playlist", id: "big"}) })
	tt.Frame()
	quiet, deadline := 0, time.Now().Add(limit)
	for quiet < 3 && time.Now().Before(deadline) {
		select {
		case fn := <-testUpdates:
			landUpdate(fn)
			tt.Frame()
			quiet = 0
		case <-time.After(60 * time.Millisecond):
			quiet++
		}
	}
	out.open, out.openBuilds, out.checks = time.Since(start), builds.Load()-b0, b.checks.Load()
	tt.Advance(time.Second)
	out.front = frame()
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, "Track ") {
			out.rows++
		}
	}
	onShell(s, tt, func() { s.navigate(route{kind: "artist", id: "ar-dayseeker"}) })
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
	out.buried = frame()
	return out
}

// Track lists other than Liked Songs were plain loops in a ui.Scroll, built
// whole every frame, and a page under another was built too: 1,000 tracks
// took 22ms a frame, 3,000 took 77ms, and 10,000 never came to rest
// (aria.fm-i24e.19.9). A windowed list builds the rows in view whatever
// the playlist's length, and a page under another isn't built at all.
func TestLongListFrameTime(t *testing.T) {
	const budget = 33 * time.Millisecond
	for _, n := range []int{1000, 10_000} {
		l := measureLongList(t, n, 30*time.Second)
		t.Log(l)
		// The rows of an 800-high window, with the list's overscan: the
		// label, the title and its link each carry the name.
		if l.rows > 3*40 {
			t.Errorf("a %d-track playlist built %d row texts in one frame: the list isn't windowed", n, l.rows)
		}
		if l.front > budget {
			t.Errorf("a %d-track playlist takes %v to build one frame (the library: %v): the list isn't windowed", n, l.front, l.base)
		}
		if l.buried > budget {
			t.Errorf("with a %d-track playlist one page down the stack, every frame of the page in front takes %v", n, l.buried)
		}
		if l.open > 10*time.Second {
			t.Errorf("opening a %d-track playlist took %v", n, l.open)
		}
		// The saved state is asked for the rows that show, not the list.
		if l.checks > 4 {
			t.Errorf("opening a %d-track playlist asked for saved state %d times", n, l.checks)
		}
	}
}

// ARIA_LONGLIST=1 prints the QA sweep's table, 100 to 10,000 tracks, for
// measuring a change by; it asserts nothing.
func TestLongListTable(t *testing.T) {
	if os.Getenv("ARIA_LONGLIST") == "" {
		t.Skip("set ARIA_LONGLIST=1 to print the table")
	}
	sizes := []int{100, 1000, 3000, 10_000}
	if os.Getenv("ARIA_LONGLIST") == "short" {
		sizes = sizes[:3]
	}
	for _, n := range sizes {
		t.Log(measureLongList(t, n, 120*time.Second))
	}
}

// openLong opens a playlist of n tracks at 1280x800 with nothing playing.
func openLong(t *testing.T, n int) (*Shell, *ui.Tester, *longBackend, *playlistState) {
	t.Helper()
	s, tt, _ := newTestShell(t, 1280, 800, true)
	b := &longBackend{fixture: s.b.(*fixture), n: n}
	b.calls = make(chan string, 256)
	s.b = b
	r := route{kind: "playlist", id: "big"}
	onShell(s, tt, func() { s.navigate(r) })
	restPage(tt)
	return s, tt, b, pageState(s, r, func() *playlistState { return nil })
}

// longRows are the playlist rows the frame built, by their track's number.
func longRows(tt *ui.Tester) []int {
	seen := map[int]bool{}
	var out []int
	for _, text := range tt.Texts() {
		var i int
		if _, err := fmt.Sscanf(text, "Track %d", &i); err == nil && !seen[i] {
			seen[i] = true
			out = append(out, i)
		}
	}
	return out
}

// A windowed row is the row it was: it plays in the playlist's context
// from its own track, opens the track menu, takes the heart, and the last
// row of the list is there to reach.
func TestWindowedRowsKeepTheirBehavior(t *testing.T) {
	const n = 500
	s, tt, b, st := openLong(t, n)
	if rows := longRows(tt); len(rows) == 0 || len(rows) > 40 || rows[0] != 0 {
		t.Fatalf("at the top the list built rows %v", rows)
	}
	// Somewhere in the middle, by the wheel.
	for range 12 {
		tt.Wheel(ui.Point{X: 900, Y: 400}, 0, 1000, false, 0)
		settle(tt)
	}
	restPage(tt)
	rows := longRows(tt)
	if len(rows) == 0 || len(rows) > 40 || rows[0] < 100 {
		t.Fatalf("after scrolling the list built rows %v (Y %v)", rows, st.scroll.Y())
	}
	// A row in the middle of the window: the built ones run two past each
	// edge.
	mid := rows[len(rows)/2]
	name := fmt.Sprintf("Track %d", mid)
	uri := longTrack(mid).URI
	row, ok := tt.Find(name)
	if !ok || row.Y < 40 || row.Y+row.H > 720 {
		t.Fatalf("row %q at %+v", name, row)
	}
	drain(b.calls)
	// Beside the title, where a click plays the row.
	tt.ClickAt(ui.Point{X: row.X + 0.4*row.W, Y: row.Y + row.H/2})
	if got := takeCalls(tt, b.calls); !hasCall(got, "play-context") {
		t.Errorf("a click on %q called %q", name, got)
	}
	if s.pendingPlayURI != uri {
		t.Errorf("a click on %q marked %q pending", name, s.pendingPlayURI)
	}
	tt.RightClickAt(ui.Point{X: row.X + 0.4*row.W, Y: row.Y + row.H/2})
	settle(tt)
	for _, want := range []string{"Add to playlist", "Go to radio", "View credits"} {
		if !tt.HasText(want) {
			t.Errorf("the menu of %q lacks %q", name, want)
		}
	}
	onShell(s, tt, func() { s.closeMenu() })
	settle(tt)
	// The heart of that row, and no other.
	hearts := 0
	for _, text := range tt.Texts() {
		if text == "Remove from Liked Songs" {
			hearts++
		}
	}
	if hearts != 0 {
		t.Fatalf("%d rows are liked before any was", hearts)
	}
	// The heart, left of the duration and its margin (aria.fm-kifv).
	tt.ClickAt(ui.Point{X: row.X + row.W - 126, Y: row.Y + row.H/2})
	settle(tt)
	if saved, _ := s.isSaved(libTrack, fmt.Sprintf("big-%d", mid)); !saved {
		t.Errorf("the heart of %q did not save it", name)
	}
	// The end of the list.
	st.scroll.ScrollTo(0, math.MaxFloat32)
	restPage(tt)
	rows = longRows(tt)
	if len(rows) == 0 || rows[len(rows)-1] != n-1 || len(rows) > 40 {
		t.Errorf("at its end the list built rows %v", rows)
	}
	if tt.HasText("Loading…") {
		t.Errorf("a playlist that came whole says it is loading")
	}
}

// The list's key carries the position, so a track held twice is two rows:
// a playlist may hold one any number of times. (Two rows under one key
// share their state, and a click fires both.)
func TestHeadedListKeysCarryThePosition(t *testing.T) {
	RegisterFonts()
	s := &Shell{art: newArtwork(func(func()) {})}
	clicked := map[int]int{}
	same := func(int) string { return "track:same" }
	tt := ui.NewTester(func() {
		s.headedList(func() int { return 5 }, same,
			func() { ui.Text("head") },
			func(i int) {
				b := ui.ButtonBase().Key("row").Label(fmt.Sprintf("row %d", i))
				b.OnClick(func() {
					clicked[i]++
				})
				b.Children(func() { ui.Textf("row %d", i).Style(style.Padding(8)) })
			},
			func() { ui.Text("tail") }).Style(style.Grow(1))
	}, 400, 600)
	checksReactivity(t, tt)
	tt.Frame()
	for _, want := range []string{"head", "row 0", "row 4", "tail"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	if err := tt.Click("row 3"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(clicked) != 1 || clicked[3] != 1 {
		t.Errorf("a click on row 3 fired %v", clicked)
	}
	// The mounted list's keys, which v0.11's ListState told (st.Key). 1.0's
	// List keeps them to itself, but a List that chooses rows holds the
	// key of the row chosen: the same list, choosing, walked from its head
	// to its tail with Down, tells each row's key (aria.fm-gt8g.21).
	chosen := ui.NewSignal("")
	kt := ui.NewTester(func() {
		s.headedList(func() int { return 5 }, same,
			func() { ui.Text("head") },
			func(i int) { ui.Textf("row %d", i).Style(style.Padding(8)) },
			func() { ui.Text("tail") }).Style(style.Grow(1)).Select(chosen)
	}, 400, 600)
	checksReactivity(t, kt)
	kt.Frame()
	if err := kt.Click("head"); err != nil {
		t.Fatal(err)
	}
	kt.Frame()
	var walked []string
	for range 7 {
		walked = append(walked, chosen.Get())
		kt.Key(0, ui.KeyDown)
		kt.Frame()
	}
	keys := map[string]bool{}
	for i, k := range walked {
		if keys[k] {
			t.Errorf("row %d shares the key %q: the list's keys are %q", i, k, walked)
		}
		keys[k] = true
	}
	if len(keys) != 7 || walked[0] != "head" || walked[6] != "tail" {
		t.Errorf("the list's keys are %q, want a head, five rows and a tail", walked)
	}
}

// A page under another one isn't built, and comes back where it was left:
// the playlist at its row, the artist and the station at their offsets.
func TestCoveredPageIsNotBuiltAndKeepsItsPlace(t *testing.T) {
	for _, c := range []struct {
		r    route
		mark string // something on the page once it is scrolled
	}{
		{route{kind: "playlist", id: "pl-1"}, "Midnight Lucidity"},
		{route{kind: "artist", id: fixtureArtistID}, "Show all 10"},
		// Hollow Hymn in v0.11, whose list built rows past the window's
		// bottom that Find saw; 1.0's List builds what shows, and at 300
		// down it is 36 below the 420 window. Midnight Lucidity shows
		// there, and is past the bottom before the scroll (aria.fm-gt8g).
		{route{kind: "station", id: fixtureStationSeed}, "Midnight Lucidity"},
		{route{kind: "album", id: "al-1"}, "Deep Cut 9"},
	} {
		s, tt, _ := newTestShell(t, 1100, 420, true)
		builds := 0
		draw := pages[c.r.kind]
		pages[c.r.kind] = func(s *Shell, r route) { builds++; draw(s, r) }
		t.Cleanup(func() { pages[c.r.kind] = draw })
		onShell(s, tt, func() { s.navigate(c.r) })
		restPage(tt)
		tt.Wheel(ui.Point{X: 700, Y: 250}, 0, 300, false, 0)
		restPage(tt)
		was, ok := tt.Find(c.mark)
		if !ok {
			t.Fatalf("%s: no %q once scrolled: %q", c.r.kind, c.mark, tt.Texts())
		}
		onShell(s, tt, func() { s.navigate(route{kind: "show", id: "placeholder"}) })
		restPage(tt)
		before := builds
		// v0.11 built the whole window on every frame, so the pointer's
		// frames were what would have built a covered page. In 1.0 a view
		// runs again on a revision, and the pointer's moves make none, so
		// each move here comes with a handler's write elsewhere in the
		// window: the revision every binding, the covered page's included,
		// wakes on (aria.fm-gt8g.21).
		for range 10 {
			tt.MoveTo(ui.Point{X: 600, Y: 200})
			poke(s, func() {})
			tt.MoveTo(ui.Point{X: 601, Y: 201})
			poke(s, func() {})
		}
		tt.Frame()
		tt.Advance(time.Second)
		if builds != before {
			t.Errorf("%s: built %d times while it lay under another page", c.r.kind, builds-before)
		}
		onShell(s, tt, func() { s.nav.back() })
		restPage(tt)
		now, ok := tt.Find(c.mark)
		if !ok || now != was {
			t.Errorf("%s: %q was at %+v, and is at %+v after a page was opened over it and closed", c.r.kind, c.mark, was, now)
		}
		pages[c.r.kind] = draw
	}
}

// longQueue is the fixture with a queue of the test's own.
type longQueue struct {
	*fixture
	q *types.Queue
}

func (l *longQueue) GetQueue() (*types.Queue, error) { return l.q, nil }

// The queue's rows are windowed too, and the panel opens at the top each
// time, as a QueuePanel mounted afresh does.
func TestQueueListIsWindowedAndReopensAtTheTop(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	q := &types.Queue{CurrentlyPlaying: &fixtureSongs[3]}
	for i := range 2000 {
		q.Queue = append(q.Queue, longTrack(i))
	}
	s.b = &longQueue{fixture: s.b.(*fixture), q: q}
	onShell(s, tt, func() { s.queueOpen = true })
	restPage(tt)
	for _, want := range []string{"NOW PLAYING", "NEXT UP", "Track 0"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	if rows := longRows(tt); len(rows) > 40 {
		t.Errorf("the queue built %d of its 2,000 rows", len(rows))
	}
	tt.Wheel(ui.Point{X: 1200, Y: 400}, 0, 3000, false, 0)
	restPage(tt)
	if rows := longRows(tt); len(rows) == 0 || rows[0] == 0 || len(rows) > 40 {
		t.Fatalf("the wheel did not move the queue: rows %v", rows)
	}
	onShell(s, tt, func() { s.queueOpen = false })
	restPage(tt)
	onShell(s, tt, func() { s.queueOpen = true })
	restPage(tt)
	if rows := longRows(tt); len(rows) == 0 || rows[0] != 0 || !tt.HasText("NOW PLAYING") {
		t.Errorf("the reopened queue is not at its top: rows %v", rows)
	}
}

// manyResults is the fixture answering every search with a full page of
// tracks.
type manyResults struct{ *fixture }

func (m *manyResults) Search(string, []string, int, int) (*sdk.SearchResponse, error) {
	r := &sdk.SearchResponse{}
	for i := range searchPageSize {
		t := catalogTrack(fmt.Sprintf("many-%d", i), fmt.Sprintf("Result %d", i), "Results", "ar-many", "Many", 200_000, i%3)
		r.Items = append(r.Items, &sdk.MediaItem{Item: &sdk.MediaItem_Track{Track: t}})
	}
	return r, nil
}

// The search field takes the focus as the page appears. Its row of the
// list is built again when it scrolls back into the window, and must not
// take the focus again then: Space would type into the query instead of
// pausing.
func TestSearchFieldFocusesAsThePageAppearsOnly(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 420, false)
	s.b = &manyResults{fixture: s.b.(*fixture)}
	onShell(s, tt, func() { s.nav.reset("search") })
	settle(tt)
	typeSearch(tt, "da", searchDebounce)
	restPage(tt)
	p := pageState(s, route{kind: "search"}, func() *searchState { return nil })
	if p.query != "da" || !p.focused {
		t.Fatalf("the field did not take the focus as the page appeared: query %q, focused %v", p.query, p.focused)
	}
	if len(p.results.tracks) < 8 {
		t.Fatalf("only %d tracks to scroll through", len(p.results.tracks))
	}
	// A click on a row takes the focus from the field.
	row, ok := tt.Find(p.results.tracks[1].Name)
	if !ok {
		t.Fatalf("no row for %q", p.results.tracks[1].Name)
	}
	tt.ClickAt(ui.Point{X: row.X + 0.4*row.W, Y: row.Y + row.H/2})
	restPage(tt)
	// Down past the field, and back.
	tt.Wheel(ui.Point{X: 900, Y: 300}, 0, 5000, false, 0)
	restPage(tt)
	if tt.HasText("Search") && func() bool { _, ok := tt.Find("Artists, albums, tracks, playlists…"); return ok }() {
		t.Fatalf("the field is still built at the end of the list; nothing to check")
	}
	tt.Wheel(ui.Point{X: 900, Y: 300}, 0, -5000, false, 0)
	restPage(tt)
	tt.Type("x")
	restPage(tt)
	if p.query != "da" {
		t.Errorf("the field took the focus again as it scrolled back in: typing made the query %q", p.query)
	}
}

// A return to Search from a detail page focuses the field (the 0.8.x app does on
// each edge of `visible`), also when its row was scrolled out of the window
// and so wasn't built: the list brings it back, as focusing an input brings
// it into view.
func TestSearchRefocusesOnReturnFromFarDownTheList(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 420, false)
	s.b = &manyResults{fixture: s.b.(*fixture)}
	onShell(s, tt, func() { s.nav.reset("search") })
	settle(tt)
	typeSearch(tt, "da", searchDebounce)
	restPage(tt)
	p := pageState(s, route{kind: "search"}, func() *searchState { return nil })
	row, ok := tt.Find(p.results.tracks[1].Name)
	if !ok {
		t.Fatalf("no row for %q", p.results.tracks[1].Name)
	}
	tt.ClickAt(ui.Point{X: row.X + 0.4*row.W, Y: row.Y + row.H/2}) // the focus leaves the field
	restPage(tt)
	tt.Wheel(ui.Point{X: 900, Y: 300}, 0, 5000, false, 0)
	restPage(tt)
	if _, ok := tt.Find("Artists, albums, tracks, playlists…"); ok || p.focused {
		t.Fatalf("the field is still built or focused at the end of the list; nothing to check")
	}
	onShell(s, tt, func() { s.navigate(route{kind: "album", id: "al-1"}) })
	restPage(tt)
	onShell(s, tt, func() { s.nav.back() })
	restPage(tt)
	if !p.focused {
		t.Errorf("back on Search, the field did not take the focus")
	}
	tt.Type("y")
	restPage(tt)
	if p.query != "day" {
		t.Errorf("typing on the return made the query %q, want %q", p.query, "day")
	}
	if title, ok := tt.Find("Search"); !ok || title.Y < 40 {
		t.Errorf("the field's row did not come back into the window: %+v", title)
	}
}
