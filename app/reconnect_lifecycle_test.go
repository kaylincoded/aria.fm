package app

import (
	"context"
	"sync"
	"testing"
	"time"
)

// Contract C-3: does the session lifecycle DRIVE the backoff schedule
// correctly? Attempt counting, advertised countdowns, giving up after the last
// step, and stale retries are lifecycle bugs reconnectDelay's unit test cannot
// see. These run the real scheduleReconnect with an injected clock
// (aria.fm-ymmw).

// steppingClock hands out a fresh channel per wait and lets the test release
// them one at a time, so the schedule advances on the test's terms.
type steppingClock struct {
	mu    sync.Mutex
	waits []time.Duration
	chans []chan time.Time
}

func (c *steppingClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := make(chan time.Time, 1)
	c.waits = append(c.waits, d)
	c.chans = append(c.chans, ch)
	return ch
}

func (c *steppingClock) recorded() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.waits...)
}

// releaseAll fires every timer handed out so far.
func (c *steppingClock) releaseAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, ch := range c.chans {
		select {
		case ch <- time.Now():
		default:
		}
	}
}

// awaitWaits polls until n timers have been handed out; scheduleReconnect
// registers them from its retry goroutine.
func (c *steppingClock) awaitWaits(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if c.waitCount() >= n {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("only %d wait(s) registered, want %d: %v", c.waitCount(), n, c.recorded())
}

func (c *steppingClock) waitCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.waits)
}

// sessionEvents pulls the session:state payloads out of a recording emitter.
func sessionEvents(em *recordingEmitter) []SessionStatePayload {
	em.mu.Lock()
	defer em.mu.Unlock()
	var out []SessionStatePayload
	for _, e := range em.events {
		if e.name == "session:state" {
			if p, ok := e.data.(SessionStatePayload); ok {
				out = append(out, p)
			}
		}
	}
	return out
}

func lifecycleApp(t *testing.T) (*App, *steppingClock, *recordingEmitter, *fakePlayer) {
	t.Helper()
	clk := &steppingClock{}
	em := &recordingEmitter{}
	lrs := &fakePlayer{}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	a := &App{
		ctx:       ctx,
		cancel:    cancel,
		auth:      &fakeAuth{signedIn: true},
		librespot: lrs,
		emit:      em,
		clk:       clk,
	}
	return a, clk, em, lrs
}

// The whole schedule, driven through the real function: four reconnecting
// states counting 1..4 with the documented delays, then disconnected.
func TestLifecycleWalksTheWholeBackoffSchedule(t *testing.T) {
	a, clk, em, _ := lifecycleApp(t)

	// Five drops: four should schedule a retry, the fifth should give up.
	// Each is awaited so the retry goroutine has reached the clock before the
	// next drop advances the attempt counter.
	for i := 0; i < 4; i++ {
		a.scheduleReconnect()
		clk.awaitWaits(t, i+1)
	}
	a.scheduleReconnect() // past the last step
	time.Sleep(50 * time.Millisecond)

	wantDelays := []time.Duration{
		2 * time.Second,
		5 * time.Second,
		15 * time.Second,
		60 * time.Second,
	}
	if got := clk.recorded(); len(got) != len(wantDelays) {
		t.Fatalf("waited %v, want exactly %v — the fifth drop must not schedule a retry", got, wantDelays)
	} else {
		for i, want := range wantDelays {
			if got[i] != want {
				t.Errorf("wait %d was %s, want %s", i, got[i], want)
			}
		}
	}

	states := sessionEvents(em)
	if len(states) != 5 {
		t.Fatalf("emitted %d session:state events, want 5 (4 reconnecting + 1 disconnected)", len(states))
	}

	for i := 0; i < 4; i++ {
		if states[i].State != SessionReconnecting {
			t.Errorf("event %d state = %v, want reconnecting", i, states[i].State)
		}
		// The banner counts from 1, and must track the attempt actually made.
		if states[i].Attempt != i+1 {
			t.Errorf("event %d attempt = %d, want %d", i, states[i].Attempt, i+1)
		}
		// C-3 compares the observed intervals against what was advertised.
		if states[i].NextRetryInMs != wantDelays[i].Milliseconds() {
			t.Errorf("event %d advertised %dms, but the schedule waits %s",
				i, states[i].NextRetryInMs, wantDelays[i])
		}
	}

	last := states[4]
	if last.State != SessionDisconnected {
		t.Fatalf("final state = %v, want disconnected — the app must stop retrying, not loop on 60s", last.State)
	}
	if last.NextRetryInMs != 0 {
		t.Errorf("disconnected still advertises a retry in %dms", last.NextRetryInMs)
	}
}

// Reconnecting for real: when a retry fires, the session is actually
// restarted. A schedule that counts down and never calls StartWithToken
// would satisfy every timing assertion and reconnect nothing.
func TestLifecycleActuallyRestartsTheSessionWhenATimerFires(t *testing.T) {
	a, clk, _, lrs := lifecycleApp(t)
	a.sessionAuth = &fakeAuth{signedIn: true, token: "a-token"}
	a.accountVerified = true // skip the /v1/me pre-flight, which needs the API

	a.scheduleReconnect()
	clk.awaitWaits(t, 1)

	clk.releaseAll()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if lrs.started() > 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the retry timer fired but the session was never restarted")
}

// resetReconnect is what a successful connect calls. The next drop must start
// the schedule over at 2s rather than continuing from where it left off —
// otherwise a flaky connection degrades to 60s waits and stays there.
func TestLifecycleRestartsTheScheduleAfterASuccessfulConnect(t *testing.T) {
	a, clk, _, _ := lifecycleApp(t)

	a.scheduleReconnect()
	clk.awaitWaits(t, 1)
	a.scheduleReconnect() // now at the 5s step
	clk.awaitWaits(t, 2)
	a.resetReconnect()
	a.scheduleReconnect()
	clk.awaitWaits(t, 3)

	got := clk.recorded()
	if len(got) != 3 {
		t.Fatalf("recorded %v, want three waits", got)
	}
	if got[2] != 2*time.Second {
		t.Fatalf("after a reset the next wait was %s, want 2s — the schedule did not restart", got[2])
	}
}

// Signing out mid-backoff must stop the schedule. A retry firing after sign
// out would start a session with credentials the user just revoked.
func TestLifecycleStopsSchedulingWhenSignedOut(t *testing.T) {
	a, clk, _, _ := lifecycleApp(t)

	a.scheduleReconnect()
	clk.awaitWaits(t, 1)
	a.auth = &fakeAuth{signedIn: false}
	a.scheduleReconnect()
	time.Sleep(50 * time.Millisecond)

	if got := clk.recorded(); len(got) != 1 {
		t.Fatalf("recorded %v, want one wait — the second drop came after sign out", got)
	}
}

// A retry from an earlier disconnect must not fire into a newer session.
// reconnectGen is the guard; without it a stale goroutine restarts a session
// that is already healthy.
func TestLifecycleDropsAStaleRetry(t *testing.T) {
	a, clk, _, lrs := lifecycleApp(t)
	a.sessionAuth = &fakeAuth{signedIn: true, token: "a-token"}
	a.accountVerified = true

	a.scheduleReconnect()
	clk.awaitWaits(t, 1)
	// A successful connect lands while the timer is still pending.
	a.resetReconnect()

	clk.releaseAll()
	time.Sleep(150 * time.Millisecond)

	if got := lrs.started(); got != 0 {
		t.Fatalf("a stale retry restarted the session %d time(s)", got)
	}
}

// The service took a Free account's sign-in and ended the session at once,
// every time, and each connection started the schedule over: it never stopped
// (aria.fm-gwa7).
func TestLifecycleGivesUpOnSessionsThatEndAtOnce(t *testing.T) {
	a, clk, em, _ := lifecycleApp(t)
	now := time.Unix(1_800_000_000, 0)
	a.nowFn = func() time.Time { return now }
	drop := func(after time.Duration) {
		a.noteConnected()
		a.accountVerified = true
		now = now.Add(after)
		a.scheduleReconnect()
	}
	for i := range 4 {
		drop(time.Second)
		clk.awaitWaits(t, i+1)
		if a.accountVerified {
			t.Error("what is known of the account is not asked again")
		}
	}
	drop(time.Second)
	if st := sessionEvents(em); st[len(st)-1].State != SessionDisconnected {
		t.Fatalf("after five short sessions: %v", st[len(st)-1].State)
	}

	// One that lasted starts it over, and the account needs no second look.
	drop(steadyAfter)
	clk.awaitWaits(t, 5)
	if got := clk.recorded(); got[4] != 2*time.Second || !a.accountVerified {
		t.Errorf("waited %v, verified %v", got, a.accountVerified)
	}
}
