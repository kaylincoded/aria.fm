package app

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"aria.fm/pkg/types"
)

// queueApp is an App over a scripted API whose background reads end with
// the test.
func queueApp(t *testing.T) (*App, *fakeAPI) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	f := newFakeAPI()
	return &App{ctx: ctx, api: f}, f
}

// A snapshot says where the hand-queued tracks are, not only how many: the
// panel lists them apart from the rest (aria.fm-0hrx.15).
func TestQueueSaysWhereTheHandQueuedTracksAre(t *testing.T) {
	a := &App{userQueued: map[string]int{track("b").URI: 1, track("c").URI: 2}}
	q := a.withCounts(&types.Queue{Queue: []types.Track{track("c"), track("a"), track("b"), track("c"), track("c")}})
	if want := []int{0, 2, 3}; !reflect.DeepEqual(q.QueuedAt, want) || q.Queued != 3 {
		t.Errorf("hand-queued at %v (%d), want %v: the third c was never queued", q.QueuedAt, q.Queued, want)
	}
	// Adds parked behind a list that is not this app's are at its end.
	a = &App{pendingQueue: []types.Track{track("parked")}, userQueued: map[string]int{track("parked").URI: 1}}
	q = a.withCounts(a.withPending(&types.Queue{Queue: []types.Track{track("theirs"), track("theirs too")}}))
	if want := []int{2}; !reflect.DeepEqual(q.QueuedAt, want) || q.Queued != 1 {
		t.Errorf("a parked add is at %v (%d), want %v", q.QueuedAt, q.Queued, want)
	}
	if q := a.withCounts(&types.Queue{Queue: []types.Track{track("a")}}); q.QueuedAt != nil || q.Queued != 0 {
		t.Errorf("nothing of the list was queued by hand: %v (%d)", q.QueuedAt, q.Queued)
	}
}

// The queue names what its tracks come from, and reads a name once.
func TestQueueNamesItsContext(t *testing.T) {
	on := track("one")
	on.Album = types.Album{URI: "fixture:album:al", Name: "Dark Sun"}
	for _, c := range []struct {
		name    string
		ctx     *types.PlaybackContext
		playing *types.Track
		want    string
		asks    string
	}{
		{"an album the playing track is on", &types.PlaybackContext{Type: "album", URI: "fixture:album:al"}, &on, "Dark Sun", ""},
		{"an album it is not on", &types.PlaybackContext{Type: "album", URI: "fixture:album:other"}, &on, "Replica", "GetAlbum(other)"},
		{"a playlist", &types.PlaybackContext{Type: "playlist", URI: "fixture:playlist:pl"}, &on, "Sad heavy", "GetPlaylist(pl)"},
		{"an artist", &types.PlaybackContext{Type: "artist", URI: "fixture:artist:ar"}, &on, "Dayseeker", "GetArtist(ar)"},
		{"the saved tracks", &types.PlaybackContext{Type: "collection", URI: "fixture:user:me:collection"}, &on, "Liked Songs", ""},
		{"a podcast", &types.PlaybackContext{Type: "show", URI: "fixture:show:sh"}, &on, "Bad Friends", "GetShow(sh)"},
		{"a kind with no name", &types.PlaybackContext{Type: "station", URI: "fixture:station:st"}, &on, "", ""},
		{"no context", nil, &on, "", ""},
	} {
		a, f := queueApp(t)
		f.returns("GetQueue", &types.Queue{CurrentlyPlaying: c.playing, Queue: []types.Track{track("two"), track("three")}})
		f.returns("GetAlbum", &types.Album{ID: "other", Name: "Replica"})
		f.returns("GetPlaylist", &types.Playlist{ID: "pl", Name: "Sad heavy"})
		f.returns("GetArtist", &types.Artist{ID: "ar", Name: "Dayseeker"})
		f.returns("GetShow", &types.Show{ID: "sh", Name: "Bad Friends"})
		a.lastState = &types.PlaybackState{Item: c.playing, Context: c.ctx}
		for range 2 {
			q, err := a.GetQueue()
			if err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			switch {
			case c.want == "" && q.Context != nil:
				t.Errorf("%s: named %+v", c.name, q.Context)
			case c.want != "" && (q.Context == nil || *q.Context != types.QueueContext{Type: c.ctx.Type, URI: c.ctx.URI, Name: c.want}):
				t.Errorf("%s: context %+v, want %q", c.name, q.Context, c.want)
			}
		}
		var asked []string
		for _, call := range f.log() {
			if call != "GetQueue()" {
				asked = append(asked, call)
			}
		}
		if want := []string(nil); c.asks != "" {
			want = []string{c.asks}
			if !reflect.DeepEqual(asked, want) {
				t.Errorf("%s: two snapshots asked %v, want %v once", c.name, asked, want)
			}
		} else if len(asked) != 0 {
			t.Errorf("%s: asked %v, want nothing asked", c.name, asked)
		}
	}
}

// A queue with nothing behind the hand-queued tracks comes from nowhere,
// and a name that could not be read is asked for again, a minute on and
// not at every snapshot.
func TestQueueContextWithNothingToName(t *testing.T) {
	a, f := queueApp(t)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	a.nowFn = func() time.Time { return now }
	a.lastState = &types.PlaybackState{Context: &types.PlaybackContext{Type: "playlist", URI: "fixture:playlist:pl"}}
	a.userQueued = map[string]int{track("mine").URI: 1}
	f.returns("GetQueue", &types.Queue{Queue: []types.Track{track("mine")}})
	f.returns("GetPlaylist", &types.Playlist{ID: "pl", Name: "Sad heavy"})
	if q, err := a.GetQueue(); err != nil || q.Context != nil || f.count("GetPlaylist") != 0 {
		t.Errorf("only hand-queued tracks: context %+v, %d asked, err=%v", q.Context, f.count("GetPlaylist"), err)
	}
	f.returns("GetQueue", &types.Queue{Queue: []types.Track{track("mine"), track("theirs")}})
	f.fails("GetPlaylist", errors.New("offline"))
	if q, err := a.GetQueue(); err != nil || q.Context != nil {
		t.Errorf("a name that could not be read: context %+v err=%v", q.Context, err)
	}
	delete(f.err, "GetPlaylist")
	now = now.Add(queueContextRetryAfter - time.Second)
	if q, err := a.GetQueue(); err != nil || q.Context != nil || f.count("GetPlaylist") != 1 {
		t.Errorf("within the minute: context %+v after %d asks, err=%v", q.Context, f.count("GetPlaylist"), err)
	}
	now = now.Add(time.Second)
	if q, err := a.GetQueue(); err != nil || q.Context == nil || q.Context.Name != "Sad heavy" || f.count("GetPlaylist") != 2 {
		t.Errorf("a minute on: context %+v after %d asks, err=%v", q.Context, f.count("GetPlaylist"), err)
	}
}

// A whole album goes to the queue in order, on this device, and counts as
// queued by hand.
func TestQueueTracksAddsThemInOrder(t *testing.T) {
	a, f := queueApp(t)
	a.cloudActive, a.ariaDeviceID = true, "dev"
	list := []types.Track{track("a"), track("b"), track("c")}
	n, err := a.QueueTracks(list)
	if err != nil || n != 3 {
		t.Fatalf("QueueTracks = %d, %v", n, err)
	}
	var want []string
	for _, tr := range list {
		want = append(want, "AddToQueue("+tr.URI+", dev)")
	}
	if got := f.log(); !reflect.DeepEqual(got, want) {
		t.Errorf("calls %v, want %v", got, want)
	}
	if got := len(a.userQueuedAt(&types.Queue{Queue: list})); got != 3 {
		t.Errorf("%d of them count as queued by hand, want 3", got)
	}
	if n, err := a.QueueTracks(nil); n != 0 || err != nil {
		t.Errorf("nothing to add: %d, %v", n, err)
	}
}

// An add that fails ends it: what went before stays queued, and the count
// says how many that was.
func TestQueueTracksStopsAtAFailure(t *testing.T) {
	a, f := queueApp(t)
	a.cloudActive = true
	boom := errors.New("no")
	f.fails("AddToQueue", boom)
	if n, err := a.QueueTracks([]types.Track{track("a"), track("b")}); n != 0 || !errors.Is(err, boom) || f.count("AddToQueue") != 1 {
		t.Errorf("QueueTracks = %d, %v after %d adds; want 0, the error, one add", n, err, f.count("AddToQueue"))
	}
	if got := len(a.userQueuedAt(&types.Queue{Queue: []types.Track{track("a")}})); got != 0 {
		t.Errorf("a failed add counts as queued: %d", got)
	}
}

// A list longer than one add takes is cut to its first hundred.
func TestQueueTracksTakesAHundred(t *testing.T) {
	a, f := queueApp(t)
	a.cloudActive = true
	var list []types.Track
	for i := range queueAllMax + 20 {
		list = append(list, track(string(rune('a'+i%26))+string(rune('a'+i/26))))
	}
	if n, err := a.QueueTracks(list); n != queueAllMax || err != nil || f.count("AddToQueue") != queueAllMax {
		t.Errorf("QueueTracks = %d, %v after %d adds; want %d", n, err, f.count("AddToQueue"), queueAllMax)
	}
}

// With nothing playing the tracks wait, as one add does, and nothing is
// asked of the service: they are already in hand.
func TestQueueTracksParksWithNothingPlaying(t *testing.T) {
	a, f := queueApp(t)
	list := []types.Track{track("a"), track("b")}
	a.pendingQueue = []types.Track{track("first")}
	a.queueRetired = true
	n, err := a.QueueTracks(list)
	if err != nil || n != 2 || f.count("AddToQueue") != 0 {
		t.Fatalf("QueueTracks = %d, %v with %d adds sent", n, err, f.count("AddToQueue"))
	}
	eqNames(t, names(a.pendingQueue), []string{"first", "a", "b"})
	if a.queueRetired {
		t.Error("a finished list still hides the queue after an add")
	}
	if q := a.withCounts(a.withPending(nil)); q.Queued != 2 {
		t.Errorf("%d of the parked tracks count as queued by hand, want the 2 added", q.Queued)
	}
}
