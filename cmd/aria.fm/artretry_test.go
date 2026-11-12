package main

import (
	"slices"
	"testing"
	"time"

	"aria.fm/pkg/types"
)

// A cover that fails to load is retried as FadeImg.tsx does
// (aria.fm-i24e.19.29): after 400ms, 1.2s and 3s, and from the start by
// the next mount. It used to be blank for the session.

// In tests the backoff waits on nothing unless a test hands the artwork a
// timer of its own: a wall-clock retry from one test would land in the
// next one's updates.
func init() { artAfter = func(time.Duration, func()) {} }

// backoff is the artwork's timer in a test's hands: the waits asked for,
// and the calls to make when the test says their time is up.
type backoff struct {
	waits []time.Duration
	due   []func()
}

func (b *backoff) after(d time.Duration, fn func()) {
	b.waits = append(b.waits, d)
	b.due = append(b.due, fn)
}

// fire runs the oldest wait out; it reports whether there was one.
func (b *backoff) fire() bool {
	if len(b.due) == 0 {
		return false
	}
	fn := b.due[0]
	b.due = b.due[1:]
	fn()
	return true
}

// landed runs the artwork's updates until none has come for a moment.
func landed(updates chan func()) {
	for {
		select {
		case fn := <-updates:
			fn()
		case <-time.After(100 * time.Millisecond):
			return
		}
	}
}

// The schedule, for a cover, a frost and a palette alike: four attempts
// in all, the waits FadeImg's RETRY_MS, and then the block is final.
func TestFailedArtIsRetriedOnFadeImgsBackoff(t *testing.T) {
	for _, kind := range []string{"cover", "frost", "palette"} {
		t.Run(kind, func(t *testing.T) {
			updates := make(chan func(), 64)
			a := newArtwork(func(fn func()) { updates <- fn })
			src := serveCovers(a, 32)
			timer := &backoff{}
			a.after = timer.after
			const url = "cover://blip"
			ask := func() bool {
				switch kind {
				case "frost":
					return a.frost(url) != nil
				case "palette":
					a.palette(url)
					_, failed := a.failed["palette:"+url]
					return !failed && len(timer.due) == 0 && src.fetches(url) > 0
				}
				return a.get(url) != nil
			}
			src.down.Store(true)
			ask()
			landed(updates)
			for timer.fire() {
				landed(updates)
				ask() // what draws it asks on every frame
			}
			if got := src.fetches(url); got != 4 {
				t.Errorf("%d attempts, want the first and three retries", got)
			}
			want := []time.Duration{400 * time.Millisecond, 1200 * time.Millisecond, 3 * time.Second}
			if !slices.Equal(timer.waits, want) {
				t.Errorf("waited %v, want %v", timer.waits, want)
			}
			// The budget is spent: back or not, this mount asks no more.
			src.down.Store(false)
			for range 20 {
				ask()
			}
			landed(updates)
			if got := src.fetches(url); got != 4 {
				t.Errorf("asked %d times after the budget was spent", got-4)
			}
		})
	}
}

// The usual case: the cache is back by the first retry, and the cover
// shows without anything being reopened.
func TestFailedCoverShowsOnceTheRetryLands(t *testing.T) {
	updates := make(chan func(), 64)
	a := newArtwork(func(fn func()) { updates <- fn })
	src := serveCovers(a, 32)
	timer := &backoff{}
	a.after = timer.after
	const url = "cover://blip"
	src.down.Store(true)
	a.get(url)
	a.frost(url)
	landed(updates)
	if a.get(url) != nil || len(timer.due) != 2 {
		t.Fatalf("after the failure: cover=%v, %d retries waiting", a.get(url) != nil, len(timer.due))
	}
	src.down.Store(false)
	for timer.fire() {
		landed(updates)
	}
	if a.get(url) == nil || a.frost(url) == nil {
		t.Errorf("after the retry: cover=%v frost=%v", a.get(url) != nil, a.frost(url) != nil)
	}
	if got := src.fetches(url); got != 4 {
		t.Errorf("%d fetches for a cover and its frost, want two each", got)
	}
	if len(a.failed) != 0 {
		t.Errorf("%d failures still booked", len(a.failed))
	}
}

// blipAlbum is al-1 with a cover of its own, which only the test's image
// cache can serve.
func blipAlbum(b *flaky) {
	b.album = func(id string) (*types.Album, error) {
		a, err := b.fixture.GetAlbum(id)
		if err != nil {
			return nil, err
		}
		cp := *a
		cp.Images = []types.Image{{URL: "cover://blip", Width: 640, Height: 640}}
		return &cp, nil
	}
}

// On a page: a cover that failed and spent its budget stays a block while
// the page is up, and the page opened again starts over and shows it.
func TestFailedCoverStartsOverOnTheNextMount(t *testing.T) {
	s, tt, _ := newFlakyShell(t, 1280, 800, true, blipAlbum)
	src := serveCovers(s.art, 32)
	timer := &backoff{}
	s.art.after = timer.after
	src.down.Store(true)
	s.navigate(route{kind: "album", id: "al-1"})
	settle(tt)
	for timer.fire() {
		settle(tt)
	}
	frames(tt, 10)
	if got := src.fetches("cover://blip"); got != 4 {
		t.Fatalf("%d attempts with the page left open, want 4", got)
	}
	src.down.Store(false)
	frames(tt, 10)
	if s.art.get("cover://blip") != nil || src.fetches("cover://blip") != 4 {
		t.Fatalf("the spent cover was asked for again by the same mount (%d attempts)", src.fetches("cover://blip"))
	}
	s.nav.back()
	settle(tt)
	s.navigate(route{kind: "album", id: "al-1"})
	settle(tt)
	if got := src.fetches("cover://blip"); got != 5 {
		t.Errorf("%d attempts after the page was opened again, want 5", got)
	}
	if !coverShown(s, "cover://blip") {
		t.Error("the cover is still missing after the page was opened again")
	}
	shot(t, tt, "artretry-cover-after-remount")
}

// A retry whose page has gone isn't made, as an unmounted FadeImg's timer
// is cleared; the page opened again asks at once.
func TestFailedCoverIsNotRetriedOnceItsPageIsGone(t *testing.T) {
	s, tt, _ := newFlakyShell(t, 1280, 800, true, blipAlbum)
	src := serveCovers(s.art, 32)
	timer := &backoff{}
	s.art.after = timer.after
	src.down.Store(true)
	s.navigate(route{kind: "album", id: "al-1"})
	settle(tt)
	// The cover's retry is waiting (the hero's frost may be too).
	if got := src.fetches("cover://blip"); got != 1 || s.art.failed["cover://blip"] == nil || len(timer.due) == 0 {
		t.Fatalf("%d attempts, failure booked=%v, %d retries waiting; want one attempt and its retry waiting",
			src.fetches("cover://blip"), s.art.failed["cover://blip"] != nil, len(timer.due))
	}
	s.nav.back()
	settle(tt)
	frames(tt, 3)
	src.down.Store(false)
	for timer.fire() {
		settle(tt)
	}
	if got := src.fetches("cover://blip"); got != 1 {
		t.Fatalf("a retry was made for a page that had gone (%d attempts)", got)
	}
	s.navigate(route{kind: "album", id: "al-1"})
	settle(tt)
	if got := src.fetches("cover://blip"); got != 2 || !coverShown(s, "cover://blip") {
		t.Errorf("opened again: %d attempts, cover shown=%v; want 2 and shown", got, coverShown(s, "cover://blip"))
	}
}

// coverShown reports whether url is decoded, without asking for it.
func coverShown(s *shell, url string) bool { return s.art.m[url] != nil }
