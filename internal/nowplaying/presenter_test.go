package nowplaying

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"
)

// fakeCenter records what the system would be told.
type fakeCenter struct {
	mu    sync.Mutex
	calls []string
	last  Info
}

func (c *fakeCenter) Set(info Info) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last = info
	c.calls = append(c.calls, fmt.Sprintf("set %q %s@%s art=%d", info.Title, statusName(info.Status), info.Position, len(info.Artwork)))
}

func (c *fakeCenter) SetPlayback(s Status, pos time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, fmt.Sprintf("playback %s@%s", statusName(s), pos))
}

func (c *fakeCenter) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, "clear")
}

// take returns the calls since the last take.
func (c *fakeCenter) take() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.calls
	c.calls = nil
	return out
}

func statusName(s Status) string {
	return map[Status]string{StatusStopped: "stopped", StatusPlaying: "playing", StatusPaused: "paused"}[s]
}

// rig is a presenter on a fake center, a clock the test moves and covers
// that arrive when the test says.
type rig struct {
	t      *testing.T
	p      *Presenter
	center *fakeCenter
	clock  time.Time
	// covers answers a fetch: the channel for a URL is read once.
	mu      sync.Mutex
	covers  map[string]chan []byte
	fetches []string
	done    chan struct{}
}

func newRig(t *testing.T) *rig {
	r := &rig{t: t, center: &fakeCenter{}, clock: time.Unix(1_800_000_000, 0), covers: map[string]chan []byte{}, done: make(chan struct{}, 16)}
	r.p = New(r.center, func(_ context.Context, url string) ([]byte, error) {
		r.mu.Lock()
		r.fetches = append(r.fetches, url)
		ch := r.cover(url)
		r.mu.Unlock()
		data := <-ch
		if data == nil {
			return nil, errors.New("503")
		}
		return data, nil
	})
	r.p.now = func() time.Time { return r.clock }
	r.p.artLoaded = func() { r.done <- struct{}{} }
	return r
}

// cover is the channel a fetch of url waits on. r.mu is held.
func (r *rig) cover(url string) chan []byte {
	ch, ok := r.covers[url]
	if !ok {
		ch = make(chan []byte, 1)
		r.covers[url] = ch
	}
	return ch
}

// arrive lets the fetch of url finish with data and waits until the
// presenter has dealt with it.
func (r *rig) arrive(url string, data []byte) {
	r.t.Helper()
	r.mu.Lock()
	ch := r.cover(url)
	r.mu.Unlock()
	ch <- data
	select {
	case <-r.done:
	case <-time.After(5 * time.Second):
		r.t.Fatalf("the fetch of %s never finished", url)
	}
}

// expect holds the center's calls since the last look to want. Every call
// is made before Update or arrive returns, so there is nothing to wait for.
func (r *rig) expect(want ...string) {
	r.t.Helper()
	got := r.center.take()
	if len(want) == 0 {
		want = nil
	}
	if !reflect.DeepEqual(got, want) {
		r.t.Fatalf("the system was told\n  %q\nwant\n  %q", got, want)
	}
}

func playing(title, art string, posSec int) State {
	return State{Status: StatusPlaying, Title: title, Artist: "Dayseeker", Album: "Dark Sun", ArtURL: art,
		DurationMicros: 220_000_000, PositionMicros: int64(posSec) * 1_000_000}
}

// A track shows once, and again when its cover arrives; the polls that
// follow tell the system nothing, because it advances the position itself.
func TestATrackIsSetOnceAndAgainWithItsCover(t *testing.T) {
	r := newRig(t)
	r.p.Update(playing("Pale Moonlight", "https://i.example/a.jpg", 10))
	r.expect(`set "Pale Moonlight" playing@10s art=0`)
	if got := r.center.last; got.Artist != "Dayseeker" || got.Album != "Dark Sun" || got.Duration != 220*time.Second {
		t.Errorf("info = %+v", got)
	}

	r.clock = r.clock.Add(2 * time.Second)
	r.arrive("https://i.example/a.jpg", []byte("JPEG"))
	// With the cover, at where playback is by now, not where it was.
	r.expect(`set "Pale Moonlight" playing@12s art=4`)

	for i := 1; i <= 5; i++ {
		r.clock = r.clock.Add(2 * time.Second)
		r.p.Update(playing("Pale Moonlight", "https://i.example/a.jpg", 12+2*i))
	}
	r.expect()
}

// Pause and resume are told at once, at the place the clock says playback
// reached: the snapshot a local pause carries is the last poll's, up to
// two seconds behind, and the entry must not step backwards.
func TestPauseAndResumeKeepThePlace(t *testing.T) {
	r := newRig(t)
	r.p.Update(playing("Pale Moonlight", "", 30))
	r.center.take()

	r.clock = r.clock.Add(1200 * time.Millisecond)
	paused := playing("Pale Moonlight", "", 30) // the stale snapshot
	paused.Status = StatusPaused
	r.p.Update(paused)
	r.expect("playback paused@31.2s")

	// Paused, the clock does not move it.
	r.clock = r.clock.Add(time.Minute)
	r.p.Update(paused)
	r.expect()

	r.p.Update(playing("Pale Moonlight", "", 31))
	r.expect("playback playing@31.2s")
}

// A seek is a jump the system can't know about.
func TestASeekIsTold(t *testing.T) {
	r := newRig(t)
	r.p.Update(playing("Pale Moonlight", "", 30))
	r.center.take()
	r.clock = r.clock.Add(time.Second)
	r.p.Update(playing("Pale Moonlight", "", 95))
	r.expect("playback playing@1m35s")
	// Back to the start: the same track again, on repeat.
	r.clock = r.clock.Add(time.Second)
	r.p.Update(playing("Pale Moonlight", "", 0))
	r.expect("playback playing@0s")
	// Drift inside the poll's own staleness is not a seek.
	r.clock = r.clock.Add(2 * time.Second)
	r.p.Update(playing("Pale Moonlight", "", 1))
	r.expect()
}

// The next track replaces the entry. A cover that arrives late for the
// track that has gone is dropped, and tracks of one album share a cover
// that is fetched once.
func TestTrackChangeAndCovers(t *testing.T) {
	r := newRig(t)
	r.p.Update(playing("One", "https://i.example/a.jpg", 0))
	r.p.Update(playing("Two", "https://i.example/b.jpg", 0))
	r.expect(`set "One" playing@0s art=0`, `set "Two" playing@0s art=0`)

	r.arrive("https://i.example/a.jpg", []byte("AAAA"))
	r.expect() // One is gone; its cover is not Two's
	r.arrive("https://i.example/b.jpg", []byte("BB"))
	r.expect(`set "Two" playing@0s art=2`)

	// Same album, same cover: shown with it at once, no second download.
	r.p.Update(playing("Three", "https://i.example/b.jpg", 0))
	r.expect(`set "Three" playing@0s art=2`)
	r.mu.Lock()
	fetches := append([]string(nil), r.fetches...)
	r.mu.Unlock()
	sort.Strings(fetches) // the two downloads start in either order
	if want := []string{"https://i.example/a.jpg", "https://i.example/b.jpg"}; !reflect.DeepEqual(fetches, want) {
		t.Errorf("fetched %q, want %q", fetches, want)
	}
}

// A cover that can't be fetched leaves the entry as it is.
func TestACoverThatFailsLeavesTheEntry(t *testing.T) {
	r := newRig(t)
	r.p.Update(playing("One", "https://i.example/a.jpg", 0))
	r.center.take()
	r.arrive("https://i.example/a.jpg", nil)
	r.expect()
}

// Nothing loaded here (stopped, signed out, playing on another device)
// takes the entry away, once; a track coming back shows it again.
func TestNothingPlayingClearsTheEntry(t *testing.T) {
	r := newRig(t)
	r.p.Update(State{Status: StatusStopped}) // nothing shown yet: nothing to clear
	r.expect()
	r.p.Update(playing("One", "", 5))
	r.p.Update(State{Status: StatusPaused}) // another device took over: no item
	r.p.Update(State{Status: StatusStopped})
	r.expect(`set "One" playing@5s art=0`, "clear")
	r.p.Update(playing("One", "", 5))
	r.expect(`set "One" playing@5s art=0`)
}

// A loaded track that isn't playing is paused to the system, whatever the
// snapshot calls it: "stopped" there means the entry is going away.
func TestALoadedTrackIsNeverStopped(t *testing.T) {
	r := newRig(t)
	st := playing("One", "", 5)
	st.Status = StatusStopped
	r.p.Update(st)
	r.expect(`set "One" paused@5s art=0`)
}

// Close clears the entry and ends it: later snapshots and late covers do
// nothing.
func TestCloseClearsAndEnds(t *testing.T) {
	r := newRig(t)
	r.p.Update(playing("One", "https://i.example/a.jpg", 0))
	r.center.take()
	if err := r.p.Close(); err != nil {
		t.Fatal(err)
	}
	r.expect("clear")
	r.p.Update(playing("Two", "", 0))
	r.arrive("https://i.example/a.jpg", []byte("AAAA"))
	_ = r.p.Close()
	r.expect()
}

// Snapshots arrive from the poll loop and from player events at once.
func TestConcurrentUpdates(t *testing.T) {
	c := &fakeCenter{}
	p := New(c, func(context.Context, string) ([]byte, error) { return []byte("x"), nil })
	var wg sync.WaitGroup
	for g := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 100 {
				p.Update(playing(fmt.Sprintf("t%d", (g+i)%3), fmt.Sprintf("https://i.example/%d.jpg", i%2), i))
			}
		}()
	}
	wg.Wait()
	_ = p.Close()
}
