package window

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"aria.fm/pkg/types"
)

// The queue in three parts, what Next says, and adding a whole album or
// playlist (aria.fm-0hrx.15).

// partTracks is a queue of tracks on the albums named, in order.
func partTracks(albums ...string) []types.Track {
	out := make([]types.Track, len(albums))
	for i, al := range albums {
		out[i] = types.Track{Name: "t" + itoa(i), URI: "fixture:track:" + itoa(i), Album: types.Album{URI: "fixture:album:" + al}}
	}
	return out
}

// The parts are split by what the backend marks and names, and nothing
// else: a track is never listed as from somewhere on a guess.
func TestQueuePartsOf(t *testing.T) {
	album := &types.QueueContext{Type: "album", URI: "fixture:album:a", Name: "A"}
	list := &types.QueueContext{Type: "playlist", URI: "fixture:playlist:p", Name: "P"}
	for _, c := range []struct {
		name string
		q    *types.Queue
		want queueParts
		next int
	}{
		{"no queue", nil, queueParts{}, -1},
		{"nothing behind the playing song", &types.Queue{}, queueParts{}, -1},
		{"the marks say where the queued ones are",
			&types.Queue{Queue: partTracks("x", "a", "a"), Queued: 1, QueuedAt: []int{0}, Context: album},
			queueParts{mine: []int{0}, from: []int{1, 2}}, 0},
		{"with no marks they are the first of the list",
			&types.Queue{Queue: partTracks("x", "y", "a"), Queued: 2, Context: album},
			queueParts{mine: []int{0, 1}, from: []int{2}}, 0},
		{"an add parked behind the list is still listed first",
			&types.Queue{Queue: partTracks("a", "a", "x"), Queued: 1, QueuedAt: []int{2}, Context: album},
			queueParts{mine: []int{2}, from: []int{0, 1}}, 2},
		{"an album stops at the first track that is another's",
			&types.Queue{Queue: partTracks("a", "b", "a"), Context: album},
			queueParts{from: []int{0}, rest: []int{1, 2}}, 0},
		{"a playlist is taken at the backend's word",
			&types.Queue{Queue: partTracks("a", "b", "c"), Context: list},
			queueParts{from: []int{0, 1, 2}}, 0},
		{"with no context nothing is from anywhere",
			&types.Queue{Queue: partTracks("a", "b")},
			queueParts{rest: []int{0, 1}}, 0},
		{"a context with no name is no context",
			&types.Queue{Queue: partTracks("a"), Context: &types.QueueContext{Type: "album", URI: "fixture:album:a"}},
			queueParts{rest: []int{0}}, 0},
		{"marks that do not fit the list are not followed off its end",
			&types.Queue{Queue: partTracks("a"), Queued: 2, QueuedAt: []int{0, 5}},
			queueParts{mine: []int{0}}, 0},
	} {
		got := queuePartsOf(c.q)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: parts %+v, want %+v", c.name, got, c.want)
		}
		if got.next() != c.next {
			t.Errorf("%s: Next goes to %d, want %d", c.name, got.next(), c.next)
		}
	}
}

// Each part is listed under its heading, in the order it plays, and a part
// with nothing in it has no heading.
func TestQueueRowsAreHeadedByTheirPart(t *testing.T) {
	q := &types.Queue{
		Queue: partTracks("x", "a", "a", "b"), Queued: 1, QueuedAt: []int{0},
		Context: &types.QueueContext{Type: "album", URI: "fixture:album:a", Name: "A"},
	}
	want := []queueRow{{0, "Next in queue (1)"}, {1, "Next from: A"}, {2, ""}, {3, "Next up"}}
	if got := queuePartsOf(q).rows(q); !reflect.DeepEqual(got, want) {
		t.Errorf("rows %+v, want %+v", got, want)
	}
	q = &types.Queue{Queue: partTracks("a", "b")}
	want = []queueRow{{0, "Next up"}, {1, ""}}
	if got := queuePartsOf(q).rows(q); !reflect.DeepEqual(got, want) {
		t.Errorf("with nothing queued and no context: rows %+v, want %+v", got, want)
	}
}

// The open panel reads top to bottom as the queue plays: what is playing,
// what the listener queued with its count, the rest of the album by name,
// then what follows it.
func TestQueuePanelHasItsThreeParts(t *testing.T) {
	_, tt, _ := newTestShell(t, 1280, 800, false)
	if err := tt.Click("Toggle queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	last := float32(-1)
	for _, label := range []string{"NOW PLAYING", "NEXT IN QUEUE (2)", "Hollow Static", "NEXT FROM: CREATURE IN THE BLACK NIGHT", "NEXT UP"} {
		if !shows(tt, label) && label != "Hollow Static" {
			t.Fatalf("no %q among %q", label, tt.Texts())
		}
		r := place(t, tt, label)
		if r.Y <= last {
			t.Errorf("%q is at %v, above what plays before it (%v)", label, r.Y, last)
		}
		last = r.Y
	}
	for _, gone := range []string{"Clear", "Remove from queue", "Undo"} {
		if tt.HasText(gone) {
			t.Errorf("the panel offers %q, which nothing behind it can do", gone)
		}
	}
	shot(t, tt, "queue-parts-1280")
}

// A queue nobody added to has no "Next in queue": nothing to report is
// blank, not a zero.
func TestQueuePanelWithNothingQueuedByHand(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	if err := tt.Click("Toggle queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	edit(s, tt, func() {
		s.setQueue(&types.Queue{
			CurrentlyPlaying: &fixtureSongs[3],
			Queue:            []types.Track{fixtureSongs[7], fixtureSongs[1]},
			Context:          &types.QueueContext{Type: "album", URI: fixtureSongs[3].Album.URI, Name: fixtureSongs[3].Album.Name},
		})
	})
	settle(tt)
	if tt.HasText("NEXT IN QUEUE") || !shows(tt, "NEXT FROM: CREATURE IN THE BLACK NIGHT") || tt.HasText("Nothing queued.") {
		t.Errorf("an album with nothing queued by hand: %q", tt.Texts())
	}
	// And with no name for where it comes from, the heading claims none.
	edit(s, tt, func() {
		s.setQueue(&types.Queue{CurrentlyPlaying: &fixtureSongs[3], Queue: []types.Track{fixtureSongs[7]}})
	})
	settle(tt)
	if tt.HasText("NEXT FROM") || !shows(tt, "NEXT UP") {
		t.Errorf("a queue from nowhere known: %q", tt.Texts())
	}
}

const queueStops = "Playback stops when this song ends."

// Nothing behind the playing song says so, and says playback stops only
// where that is known: autoplay switched off here and nothing repeating.
func TestQueuePanelWithNothingQueued(t *testing.T) {
	for _, c := range []struct {
		name, autoplay, repeat string
		stops                  bool
	}{
		{"autoplay off, no repeat", "off", "off", true},
		{"autoplay left to the account", "", "off", false},
		{"autoplay on", "on", "off", false},
		{"the song repeats", "off", "track", false},
		{"the list repeats", "off", "context", false},
	} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		f := s.b.(*fixture)
		cfg := f.GetSettings()
		cfg.Playback.Autoplay = c.autoplay
		f.settings = &cfg
		edit(s, tt, func() { s.st.repeat = c.repeat })
		if err := tt.Click("Toggle queue"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		edit(s, tt, func() { s.setQueue(&types.Queue{CurrentlyPlaying: &fixtureSongs[3]}) })
		settle(tt)
		if !shows(tt, "Nothing queued.") || !shows(tt, "NOW PLAYING") || tt.HasText("NEXT") {
			t.Errorf("%s: %q", c.name, tt.Texts())
		}
		if _, ok := tt.Find("Find something to play"); !ok {
			t.Errorf("%s: no way on to something to play", c.name)
		}
		if got := shows(tt, queueStops); got != c.stops {
			t.Errorf("%s: says playback stops: %v, want %v", c.name, got, c.stops)
		}
	}
}

// The setting is read again at each opening: switched in Preferences while
// the panel was shut, the line follows it.
func TestQueuePanelRereadsAutoplayAtEachOpening(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	f := s.b.(*fixture)
	open := func() {
		t.Helper()
		if err := tt.Click("Toggle queue"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		edit(s, tt, func() { s.setQueue(&types.Queue{CurrentlyPlaying: &fixtureSongs[3]}) })
		settle(tt)
	}
	open()
	if shows(tt, queueStops) {
		t.Fatalf("fixture: autoplay is not off, and the panel says playback stops")
	}
	if err := tt.Click("Close queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	cfg := f.GetSettings()
	cfg.Playback.Autoplay = "off"
	f.settings = &cfg
	open()
	if !shows(tt, queueStops) {
		t.Errorf("autoplay was switched off while the panel was shut: %q", tt.Texts())
	}
}

// "Find something to play" goes to Search, out from under the panel and
// the lyrics, which would cover it.
func TestQueueFindSomethingOpensSearch(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	if err := tt.Click("Toggle queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	edit(s, tt, func() { s.setQueue(&types.Queue{CurrentlyPlaying: &fixtureSongs[3]}) })
	edit(s, tt, func() { s.lyricsOpen = true })
	settle(tt)
	if err := tt.Click("Find something to play"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if r := s.nav.current(); r.kind != "search" || s.queueOpen || s.lyricsOpen {
		t.Errorf("went to %+v with the queue open %v and the lyrics open %v", r, s.queueOpen, s.lyricsOpen)
	}
}

// Next names the track it goes to: the first the listener queued, else the
// first of what follows; and nothing when the queue in hand is another
// track's, or empty.
func TestNextTipNamesWhatItPlays(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	playing := fixtureSongs[3]
	edit(s, tt, func() { s.st.track = &playing })
	theirs := &types.Queue{CurrentlyPlaying: &fixtureSongs[3], Queue: []types.Track{fixtureSongs[7], fixtureQueued}, Queued: 1, QueuedAt: []int{1}}
	noArtist := fixtureSongs[0]
	noArtist.Artists = nil
	for _, c := range []struct {
		name string
		q    *types.Queue
		want string
	}{
		{"the first queued by hand, wherever it is", theirs, "Next: Hollow Static · " + artistNames(fixtureQueued.Artists)},
		{"the first of the rest", &types.Queue{CurrentlyPlaying: &fixtureSongs[3], Queue: []types.Track{fixtureSongs[7]}}, "Next: Midnight Lucidity · Dayseeker"},
		{"a track with no artist", &types.Queue{CurrentlyPlaying: &fixtureSongs[3], Queue: []types.Track{noArtist}}, "Next: Sleeptalk"},
		{"nothing behind it", &types.Queue{CurrentlyPlaying: &fixtureSongs[3]}, ""},
		{"a queue for another track", &types.Queue{CurrentlyPlaying: &fixtureSongs[0], Queue: []types.Track{fixtureSongs[7]}}, ""},
		{"a queue with nothing playing", &types.Queue{Queue: []types.Track{fixtureSongs[7]}}, ""},
		{"no queue", nil, ""},
	} {
		edit(s, tt, func() { s.setQueue(c.q) })
		if got := s.nextTip(); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	edit(s, tt, func() { s.setQueue(theirs) })
	edit(s, tt, func() { s.st.track = nil })
	if got := s.nextTip(); got != "" {
		t.Errorf("with nothing loaded in the bar: %q", got)
	}
}

// And the bar shows it: resting on Next brings up the name.
func TestNextButtonTipIsTheNextTrack(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	playing := fixtureSongs[3]
	edit(s, tt, func() { s.st.track = &playing })
	q, err := s.b.GetQueue()
	if err != nil {
		t.Fatal(err)
	}
	edit(s, tt, func() { s.setQueue(q) })
	settle(tt)
	hoverTip(t, tt, "Next")
	if want := "Next: Neon Grave · Dayseeker"; !shows(tt, want) {
		t.Errorf("no %q among %q", want, tt.Texts())
	}
}

// With no queue to go by, Next says only what it is.
func TestNextButtonTipWithNoQueue(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	edit(s, tt, func() { s.setQueue(nil) })
	settle(tt)
	hoverTip(t, tt, "Next")
	if tt.HasText("Next: ") || !shows(tt, "Next") {
		t.Errorf("Next's tip with no queue: %q", tt.Texts())
	}
}

// "Add to queue" on an album adds every track of it, and says how many.
func TestAlbumAddToQueueAddsAllOfIt(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	edit(s, tt, func() { s.navigate(route{kind: "album", id: "al-2"}) })
	settle(tt)
	if err := tt.RightClick("Dark Sun"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	drain(calls)
	if err := tt.Click("Add to queue"); err != nil {
		t.Fatal(err)
	}
	awaitCall(t, calls, "queue-tracks:3")
	settle(tt)
	if want := "Added 3 songs to the queue"; !shows(tt, want) {
		t.Errorf("no %q among %q", want, tt.Texts())
	}
}

// A playlist's tracks that cannot play are neither added nor counted: one
// of the fixture's nine was taken down.
func TestPlaylistAddToQueueAddsWhatCanPlay(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	edit(s, tt, func() { s.navigate(route{kind: "playlist", id: "pl-1"}) })
	settle(tt)
	if err := tt.RightClick("Late Night Drive"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	drain(calls)
	if err := tt.Click("Add to queue"); err != nil {
		t.Fatal(err)
	}
	awaitCall(t, calls, "queue-tracks:8")
	settle(tt)
	if want := "Added 8 songs to the queue"; !shows(tt, want) {
		t.Errorf("no %q among %q", want, tt.Texts())
	}
}

// A long playlist says it was cut to its first hundred.
func TestPlaylistAddToQueueSaysWhenItIsCut(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	s.b = &longBackend{fixture: s.b.(*fixture), n: 250}
	edit(s, tt, func() { s.queuePlaylist("pl-long") })
	awaitCall(t, calls, "queue-tracks:100")
	settle(tt)
	if want := "Added the first 100 of 250 songs to the queue"; !shows(tt, want) {
		t.Errorf("no %q among %q", want, tt.Texts())
	}
}

// An add that fails says so, and claims nothing.
func TestAddAllToQueueFailure(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	s.b.(*fixture).queueErr = errors.New("nope")
	al := fixtureSongs[2].Album
	edit(s, tt, func() { s.queueAlbum(&al) })
	awaitCall(t, calls, "queue-tracks:3")
	settle(tt)
	if !tt.HasText("Could not add to queue") || tt.HasText("Added") {
		t.Errorf("a failed add: %q", tt.Texts())
	}
}

// The toast's words: a count for every case, in the singular for one.
func TestQueueAddedWords(t *testing.T) {
	boom := errors.New("nope")
	for _, c := range []struct {
		n, total int
		err      error
		want     string
		kind     toastKind
	}{
		{1, 1, nil, "Added 1 song to the queue", toastInfo},
		{12, 12, nil, "Added 12 songs to the queue", toastInfo},
		{100, 2500, nil, "Added the first 100 of 2,500 songs to the queue", toastInfo},
		{0, 0, nil, "No songs here to add.", toastInfo},
		{0, 12, boom, formatError(boom, "Could not add to queue"), toastError},
		{3, 12, boom, "Added 3 of 12 songs to the queue. The rest could not be added.", toastWarn},
	} {
		if got, kind := queueAddedWords(c.n, c.total, c.err); got != c.want || kind != c.kind {
			t.Errorf("%d of %d (err %v): %q as %q, want %q as %q", c.n, c.total, c.err, got, kind, c.want, c.kind)
		}
	}
}

// localList is the fixture with a playlist of one song that plays, one
// file on its owner's own machine and one that was taken down.
type localList struct{ *fixture }

func (l *localList) GetPlaylist(id string) (*types.Playlist, error) {
	plays, local := fixtureSongs[0], fixtureSongs[1]
	items := []types.PlaylistTrack{{Track: &plays}, {Track: &local, IsLocal: true}, {}}
	return &types.Playlist{ID: id, Name: "Mixed", Tracks: &types.PlaylistTracksPage{Items: items, Total: len(items)}}, nil
}

// A local file is not queued: nothing can stream it.
func TestPlaylistAddToQueueLeavesLocalFiles(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	s.b = &localList{s.b.(*fixture)}
	edit(s, tt, func() { s.queuePlaylist("pl-mixed") })
	awaitCall(t, calls, "queue-tracks:1")
	settle(tt)
	if want := "Added 1 song to the queue"; !shows(tt, want) {
		t.Errorf("no %q among %q", want, tt.Texts())
	}
}

// A long name is cut at the panel's edge on one line: the heading does not
// wrap under itself or run out of the panel.
func TestQueueHeadingWithALongNameKeepsToThePanel(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	if err := tt.Click("Toggle queue"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	short := place(t, tt, "NEXT IN QUEUE (2)")
	name := "Songs for the long drive home after the last show of the tour, part two"
	edit(s, tt, func() {
		s.setQueue(&types.Queue{
			CurrentlyPlaying: &fixtureSongs[3],
			Queue:            []types.Track{fixtureSongs[7]},
			Context:          &types.QueueContext{Type: "playlist", URI: "fixture:playlist:long", Name: name},
		})
	})
	settle(tt)
	long := place(t, tt, "NEXT FROM: "+strings.ToUpper(name))
	if long.X+long.W > 1280-16 || long.H != short.H {
		t.Errorf("the heading is %+v in a panel that ends at 1264, a short one %+v", long, short)
	}
	shot(t, tt, "queue-long-name")
}
