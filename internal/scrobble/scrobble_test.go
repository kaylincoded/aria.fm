package scrobble

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestThresholdBoundaries(t *testing.T) {
	cases := []struct {
		name       string
		durationMs int64
		playedMs   int64
		counts     bool
	}{
		{"a 29 s track never counts, played whole", 29_000, 29_000, false},
		{"exactly 30 s is not longer than 30 s", 30_000, 30_000, false},
		{"31 s counts at half", 31_000, 15_500, true},
		{"31 s, a millisecond short of half", 31_000, 15_499, false},
		{"a 3 min track counts at 90 s", 180_000, 90_000, true},
		{"a 3 min track, a second short", 180_000, 89_000, false},
		{"a 10 min track counts at the 4 min cap", 600_000, 240_000, true},
		{"a 10 min track, under the cap", 600_000, 239_999, false},
		{"exactly 8 min: half and the cap agree", 480_000, 240_000, true},
		{"unknown duration holds to the 4 minutes", 0, 240_000, true},
		{"unknown duration, under 4 minutes", 0, 200_000, false},
	}
	for _, c := range cases {
		if got := Counts(c.durationMs, c.playedMs); got != c.counts {
			t.Errorf("%s: Counts(%d, %d) = %v, want %v", c.name, c.durationMs, c.playedMs, got, c.counts)
		}
	}
}

func TestWatcherAnnouncesOnceAndScrobblesOnce(t *testing.T) {
	var w Watcher
	l := Listen{Key: KeyOf("t:1", 1000), DurationMs: 200_000}
	if a, s := w.Observe(l, 0, false); a || s {
		t.Fatalf("paused at the start: announce %v scrobble %v", a, s)
	}
	if a, s := w.Observe(l, 2_000, true); !a || s {
		t.Fatalf("first seen playing: announce %v scrobble %v", a, s)
	}
	if a, s := w.Observe(l, 50_000, true); a || s {
		t.Fatalf("still under half: announce %v scrobble %v", a, s)
	}
	if a, s := w.Observe(l, 100_000, true); a || !s {
		t.Fatalf("at half: announce %v scrobble %v", a, s)
	}
	if a, s := w.Observe(l, 150_000, true); a || s {
		t.Fatalf("past half again: announce %v scrobble %v", a, s)
	}
	if w.Finished(l, 200_000) {
		t.Fatal("a stream already scrobbled was scrobbled again when it ended")
	}
	// A new stream of the same track is a new listen.
	again := Listen{Key: KeyOf("t:1", 300_000), DurationMs: 200_000}
	if a, _ := w.Observe(again, 1_000, true); !a {
		t.Fatal("the same track starting over was not announced")
	}
}

func TestWatcherSkippedEarlyIsNotScrobbled(t *testing.T) {
	var w Watcher
	l := Listen{Key: KeyOf("t:1", 1000), DurationMs: 200_000}
	w.Observe(l, 10_000, true)
	if w.Finished(l, 12_000) {
		t.Fatal("a skip after 12 s of a 200 s track was scrobbled")
	}
}

func TestWatcherFinishedCountsTheLastSeconds(t *testing.T) {
	var w Watcher
	l := Listen{Key: KeyOf("t:1", 1000), DurationMs: 100_000}
	w.Observe(l, 48_000, true) // the last poll before the track changed
	if !w.Finished(l, 51_000) {
		t.Fatal("the play ended past half, but only the end saw it, and it was not scrobbled")
	}
}

func TestOutboxSurvivesRestartInOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lastfm.json")
	b, err := OpenOutbox(path)
	if err != nil {
		t.Fatal(err)
	}
	for i, k := range []string{"a", "b", "c"} {
		if err := b.Add(Listen{Key: k, Track: k, StartedAtMs: int64(i)}); err != nil {
			t.Fatal(err)
		}
	}
	_ = b.Add(Listen{Key: "b"}) // queued once
	_ = b.Refuse(2, "Not a track Last.fm knows.")

	again, err := OpenOutbox(path)
	if err != nil {
		t.Fatal(err)
	}
	got := again.Peek(10)
	if len(got) != 3 || got[0].Key != "a" || got[1].Key != "b" || got[2].Key != "c" {
		t.Fatalf("after a restart the outbox holds %+v, want a, b, c in order", got)
	}
	if n, why := again.Refused(); n != 2 || why != "Not a track Last.fm knows." {
		t.Fatalf("refusals after a restart: %d %q", n, why)
	}
	_ = again.Drop("a")
	if got := again.Peek(10); len(got) != 2 || got[0].Key != "b" {
		t.Fatalf("after dropping a: %+v", got)
	}
}

func TestOutboxUnreadableFileIsKeptAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lb.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := OpenOutbox(path)
	if err == nil {
		t.Fatal("an unreadable outbox opened without a word")
	}
	if b == nil || b.Len() != 0 {
		t.Fatal("an unreadable outbox should still give an empty one to go on with")
	}
	if _, err := os.Stat(path + ".unreadable"); err != nil {
		t.Fatalf("the unreadable file was not kept aside: %v", err)
	}
}

// fakeService answers Submit from a script of errors, recording batches.
type fakeService struct {
	mu      sync.Mutex
	batch   int
	oldest  time.Duration
	script  []error
	refuse  map[string]string
	batches [][]string
	now     []string
	nowErr  error
}

func (f *fakeService) Name() string { return "Fake" }
func (f *fakeService) NowPlaying(l Listen) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = append(f.now, l.Key)
	return f.nowErr
}
func (f *fakeService) Batch() int            { return f.batch }
func (f *fakeService) Oldest() time.Duration { return f.oldest }
func (f *fakeService) Submit(ls []Listen) ([]Refusal, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var err error
	if len(f.script) > 0 {
		err, f.script = f.script[0], f.script[1:]
	}
	ks := keys(ls)
	f.batches = append(f.batches, ks)
	if err != nil {
		return nil, err
	}
	var refused []Refusal
	for _, k := range ks {
		if why, ok := f.refuse[k]; ok {
			refused = append(refused, Refusal{Key: k, Reason: why})
		}
	}
	return refused, nil
}

// runUntilIdle runs the sender's drain loop by hand, recording waits.
func runUntilIdle(t *testing.T, s *Sender) []time.Duration {
	t.Helper()
	var waits []time.Duration
	for range 50 {
		w := s.drain()
		if w == 0 {
			return waits
		}
		waits = append(waits, w)
	}
	t.Fatal("the sender never went idle")
	return nil
}

func listens(keys ...string) []Listen {
	out := make([]Listen, len(keys))
	for i, k := range keys {
		out[i] = Listen{Key: k, StartedAtMs: time.Now().UnixMilli()}
	}
	return out
}

func TestSenderDrainsInOrderInBatches(t *testing.T) {
	svc := &fakeService{batch: 2}
	box, _ := OpenOutbox("")
	s := NewSender(svc, box)
	_ = box.Add(listens("a", "b", "c", "d", "e")...)
	runUntilIdle(t, s)
	want := [][]string{{"a", "b"}, {"c", "d"}, {"e"}}
	if len(svc.batches) != len(want) {
		t.Fatalf("batches %v, want %v", svc.batches, want)
	}
	for i := range want {
		for j := range want[i] {
			if svc.batches[i][j] != want[i][j] {
				t.Fatalf("batches %v, want %v", svc.batches, want)
			}
		}
	}
	if st := s.Status(); st.Waiting != 0 || st.LastSentAt.IsZero() {
		t.Fatalf("status after draining: %+v", st)
	}
}

func TestSenderBacksOffAndKeepsTheQueue(t *testing.T) {
	offline := errors.New("dial tcp: no route to host")
	svc := &fakeService{batch: 50, script: []error{offline, offline, &RetryError{Err: errors.New("rate limited"), After: time.Minute}}}
	box, _ := OpenOutbox("")
	s := NewSender(svc, box)
	_ = box.Add(listens("a", "b")...)

	if w := s.drain(); w != firstBackoff {
		t.Fatalf("first failure waits %v, want %v", w, firstBackoff)
	}
	st := s.Status()
	if !st.Retrying || st.Waiting != 2 || st.LastError == "" {
		t.Fatalf("while offline: %+v", st)
	}
	if w := s.drain(); w != 2*firstBackoff {
		t.Fatalf("second failure waits %v, want %v", w, 2*firstBackoff)
	}
	if w := s.drain(); w != time.Minute {
		t.Fatalf("a rate limit asking a minute waits %v", w)
	}
	if w := s.drain(); w != 0 {
		t.Fatalf("back online, the drain should finish; it waits %v", w)
	}
	st = s.Status()
	if st.Retrying || st.Waiting != 0 || st.LastError != "" {
		t.Fatalf("after recovering: %+v", st)
	}
	// Every try sent the same first listens: nothing was lost or reordered.
	for _, b := range svc.batches {
		if len(b) != 2 || b[0] != "a" || b[1] != "b" {
			t.Fatalf("batches %v", svc.batches)
		}
	}
}

func TestSenderBackoffIsCapped(t *testing.T) {
	var script []error
	for range 20 {
		script = append(script, errors.New("offline"))
	}
	svc := &fakeService{batch: 50, script: script}
	box, _ := OpenOutbox("")
	s := NewSender(svc, box)
	_ = box.Add(listens("a")...)
	var last time.Duration
	for range 20 {
		last = s.drain()
	}
	if last != maxBackoff {
		t.Fatalf("after 20 failures the wait is %v, want the cap %v", last, maxBackoff)
	}
}

func TestSenderStopsOnRefusedSignIn(t *testing.T) {
	svc := &fakeService{batch: 50, script: []error{ErrAuth}}
	box, _ := OpenOutbox("")
	s := NewSender(svc, box)
	_ = box.Add(listens("a")...)
	if w := s.drain(); w != 0 {
		t.Fatalf("a refused sign-in should not retry by itself; waits %v", w)
	}
	st := s.Status()
	if !st.NeedsAuth || st.Waiting != 1 || st.LastError != "Connect again to keep sending your plays." {
		t.Fatalf("after a 401: %+v", st)
	}
	s.drain()
	if len(svc.batches) != 1 {
		t.Fatalf("it kept sending with a refused sign-in: %v", svc.batches)
	}
	s.Authorized()
	runUntilIdle(t, s)
	if st := s.Status(); st.NeedsAuth || st.Waiting != 0 {
		t.Fatalf("after connecting again: %+v", st)
	}
}

func TestSenderCountsRefusalsAndMovesOn(t *testing.T) {
	svc := &fakeService{batch: 50, refuse: map[string]string{"b": "Track ignored"}}
	box, _ := OpenOutbox("")
	s := NewSender(svc, box)
	_ = box.Add(listens("a", "b", "c")...)
	runUntilIdle(t, s)
	st := s.Status()
	if st.Waiting != 0 || st.Refused != 1 || st.LastRefusal != "Track ignored" {
		t.Fatalf("after a partly refused batch: %+v", st)
	}

	svc.script = []error{&RefusedError{Reason: "Invalid listen"}}
	_ = box.Add(listens("d")...)
	runUntilIdle(t, s)
	st = s.Status()
	if st.Waiting != 0 || st.Refused != 2 || st.LastRefusal != "Invalid listen" {
		t.Fatalf("after a refused batch: %+v", st)
	}
}

func TestSenderDropsListensTooOldVisibly(t *testing.T) {
	svc := &fakeService{batch: 50, oldest: 14 * 24 * time.Hour}
	box, _ := OpenOutbox("")
	s := NewSender(svc, box)
	now := time.Now()
	_ = box.Add(Listen{Key: "old", StartedAtMs: now.Add(-15 * 24 * time.Hour).UnixMilli()},
		Listen{Key: "new", StartedAtMs: now.Add(-time.Hour).UnixMilli()})
	runUntilIdle(t, s)
	if len(svc.batches) != 1 || len(svc.batches[0]) != 1 || svc.batches[0][0] != "new" {
		t.Fatalf("batches %v", svc.batches)
	}
	if st := s.Status(); st.Refused != 1 || st.LastRefusal != "Fake only takes plays from the last 14 days." {
		t.Fatalf("status %+v", st)
	}
}

func TestSenderPausedQueuesButDoesNotSend(t *testing.T) {
	svc := &fakeService{batch: 50}
	box, _ := OpenOutbox("")
	s := NewSender(svc, box)
	s.SetPaused(true)
	_ = s.Queue(listens("a")...)
	s.drain()
	if len(svc.batches) != 0 || s.Status().Waiting != 1 {
		t.Fatalf("paused, it sent %v", svc.batches)
	}
	s.Announce(Listen{Key: "x"})
	s.SetPaused(false)
	runUntilIdle(t, s)
	if len(svc.batches) != 1 {
		t.Fatalf("resumed, batches %v", svc.batches)
	}
}

func TestSenderRunWakesOnQueue(t *testing.T) {
	svc := &fakeService{batch: 50}
	box, _ := OpenOutbox("")
	s := NewSender(svc, box)
	sent := make(chan struct{}, 4)
	s.OnChange = func() {
		if s.Status().LastSentAt.IsZero() {
			return
		}
		select {
		case sent <- struct{}{}:
		default:
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Run(ctx)
	_ = s.Queue(listens("a")...)
	select {
	case <-sent:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not send a queued listen")
	}
}

func TestArtistJoinsCredits(t *testing.T) {
	if got := (Listen{Artists: []string{"A", "B", "C"}}).Artist(); got != "A, B, C" {
		t.Fatalf("Artist() = %q", got)
	}
}
