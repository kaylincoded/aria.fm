package app

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// aria.fm-bgo2: what plays was asked for every 2 s, 43200 times a day, and a
// Client ID of one's own ran out of its quota after about 21500.

// countedAPI counts what is asked of the player's endpoints.
type countedAPI struct {
	*scriptedPlayback
	asked atomic.Int64
	err   atomic.Pointer[error]
}

func (c *countedAPI) GetPlaybackState(ctx context.Context) (*types.PlaybackState, error) {
	c.asked.Add(1)
	if e := c.err.Load(); e != nil {
		return nil, *e
	}
	return c.scriptedPlayback.GetPlaybackState(ctx)
}

func (c *countedAPI) GetQueue(ctx context.Context) (*types.Queue, error) {
	c.asked.Add(1)
	return c.scriptedPlayback.GetQueue(ctx)
}

func (c *countedAPI) GetDevices(ctx context.Context) ([]types.Device, error) {
	c.asked.Add(1)
	return c.scriptedPlayback.GetDevices(ctx)
}

type paceRig struct {
	*historyRig
	count *countedAPI
	clock atomic.Int64
}

func newPaceRig(t *testing.T) *paceRig {
	t.Helper()
	r := &paceRig{historyRig: newHistoryRig(t)}
	r.count = &countedAPI{scriptedPlayback: r.api}
	r.a.api = r.count
	r.clock.Store(r.now.UnixMilli())
	r.a.nowFn = func() time.Time { return time.UnixMilli(r.clock.Load()) }
	return r
}

func (r *paceRig) run(d time.Duration) {
	for end := r.clock.Load() + d.Milliseconds(); r.clock.Load() < end; {
		r.clock.Add(beatEvery.Milliseconds())
		r.a.beat()
	}
}

func (r *paceRig) says(event int, id string, ms int) {
	raw, _ := json.Marshal(map[string]string{"track": "track:" + id, "name": "Track " + id, "position_ms": strconv.Itoa(ms), "kind": "seeked"})
	r.a.handleLibrespotEvent(event, string(raw))
}

// goesOn is the player going on to a song.
func (r *paceRig) goesOn(id string) {
	for _, event := range []int{librespot.EventPlayerTrackChanged, librespot.EventPlayerPlaying} {
		r.says(event, id, 0)
	}
}

func (r *paceRig) serve(device, id string, ms int, playing bool) {
	ps := &types.PlaybackState{IsPlaying: playing, ProgressMs: ms, Item: historyTrack(id)}
	ps.Device = types.Device{ID: device, Name: device, IsActive: true}
	r.api.set(ps)
}

// starts is a song beginning here, seen by the service at once, and the asking
// after it over.
func (r *paceRig) starts(t *testing.T, id string) {
	t.Helper()
	r.serve("aria-device", id, 0, true)
	r.goesOn(id)
	soon(t, "the bar has "+id, func() bool { return r.shown() != nil && r.shown().Item.URI == "track:"+id })
	time.Sleep(30 * time.Millisecond)
}

func (r *paceRig) shown() *types.PlaybackState {
	r.a.mu.RLock()
	defer r.a.mu.RUnlock()
	if st := r.a.lastState; st != nil && st.Item != nil {
		return st
	}
	return nil
}

func TestADayOfNothingPlayingAsksSeldom(t *testing.T) {
	r := newPaceRig(t)
	r.api.set(nil)
	r.run(24 * time.Hour)
	if n := r.count.asked.Load(); n < 1000 || n > 3000 {
		t.Errorf("asked %d times in a day, want about 2880", n)
	}
}

func TestADayOfAnotherDevicePlayingAsksSeldom(t *testing.T) {
	r := newPaceRig(t)
	for range 24 * 60 {
		r.serve("a-phone", "a", int(r.clock.Load()/1000%200)*1000, true)
		r.run(time.Minute)
	}
	if n := r.count.asked.Load(); n < 4000 || n > 8000 {
		t.Errorf("asked %d times in a day, want about 6000", n)
	}
}

// Ten songs here: once or twice for each, and the safety net between.
func TestSongsHereAreAskedForAsTheyStart(t *testing.T) {
	r := newPaceRig(t)
	for i := range 10 {
		r.starts(t, strconv.Itoa(i))
		r.run(200 * time.Second)
	}
	n := r.count.asked.Load()
	if n < 60 || n > 120 {
		t.Errorf("asked %d times over ten songs, want about 7 to 10 for each", n)
	}
	r.a.playTracker.Flush()
	got := r.plays(t)
	if len(got) != 10 {
		t.Fatalf("%d plays in the log, want 10", len(got))
	}
	for _, p := range got {
		if p.MsPlayed < 190_000 {
			t.Errorf("%s: %d ms played, want nearly 200000", p.TrackName, p.MsPlayed)
		}
	}
}

func TestTheBarFollowsThePlayerBetweenPolls(t *testing.T) {
	r := newPaceRig(t)
	r.starts(t, "a")
	asked := r.count.asked.Load()

	r.run(10 * time.Second)
	if st := r.shown(); st.ProgressMs != 10_000 || !st.IsPlaying {
		t.Errorf("at %d playing %v, want 10000 and playing", st.ProgressMs, st.IsPlaying)
	}
	if err := r.a.Seek(90_000); err != nil {
		t.Fatal(err)
	}
	r.run(4 * time.Second)
	if got := r.shown().ProgressMs; got != 94_000 {
		t.Errorf("4 s after a seek to 90000 at %d", got)
	}
	r.says(librespot.EventPlayerOther, "a", 20_000) // from a phone
	r.run(2 * time.Second)
	if got := r.shown().ProgressMs; got != 22_000 {
		t.Errorf("2 s after a phone's seek to 20000 at %d", got)
	}
	if err := r.a.SetShuffle(true); err != nil {
		t.Fatal(err)
	}
	r.run(4 * time.Second)
	if !r.shown().ShuffleState {
		t.Error("shuffle went back off")
	}
	if n := r.count.asked.Load(); n != asked {
		t.Errorf("asked %d times meanwhile", n-asked)
	}
}

func spentUntil(at time.Time) *error {
	var err error = &webapi.APIError{Status: 429, Reason: "QUOTA_EXCEEDED", RetryAt: at}
	return &err
}

func TestAUsedUpQuotaStopsTheAskingAndNotTheMusic(t *testing.T) {
	r := newPaceRig(t)
	r.starts(t, "a")
	back := time.UnixMilli(r.clock.Load()).Add(12 * time.Hour)
	r.count.err.Store(spentUntil(back))
	r.run(40 * time.Second)
	r.a.evaluateReach()
	if got := r.a.GetReachState(); got.State != ReachQuota || got.QuotaUntilUnixMs != back.UnixMilli() {
		t.Fatalf("reach %+v, want the quota until %d", got, back.UnixMilli())
	}
	asked := r.count.asked.Load()

	// The next song: its own endpoint still answers.
	r.api.returns("GetTrack", historyTrack("b"))
	r.goesOn("b")
	soon(t, "the bar has b", func() bool {
		st := r.shown()
		return st != nil && st.Item.Name == "Track b" && len(st.Item.Artists) == 2
	})
	r.run(20 * time.Second)
	if st := r.shown(); st.ProgressMs != 20_000 || !st.IsPlaying {
		t.Errorf("b at %d playing %v", st.ProgressMs, st.IsPlaying)
	}
	// And one that does not: its name.
	r.api.fails("GetTrack", errors.New("no"))
	r.goesOn("c")
	soon(t, "the bar has c", func() bool { st := r.shown(); return st != nil && st.Item.Name == "Track c" })
	if err := r.a.Pause(); err != nil {
		t.Errorf("pause: %v", err)
	}
	r.run(11 * time.Hour)
	if n := r.count.asked.Load(); n != asked {
		t.Errorf("asked %d times while the quota was used up", n-asked)
	}

	r.count.err.Store(nil)
	r.serve("aria-device", "c", 5_000, true)
	r.run(2 * time.Hour)
	r.a.evaluateReach()
	if got := r.a.GetReachState(); got.State != ReachOK || got.QuotaUntilUnixMs != 0 || r.count.asked.Load() == asked {
		t.Errorf("after it was back: %+v, asked %d", got, r.count.asked.Load()-asked)
	}
}

// Started with the quota used up, this computer is in no list to be found in.
func TestWithoutTheDeviceListThisComputerStillPlays(t *testing.T) {
	r := newPaceRig(t)
	r.a.mu.Lock()
	r.a.ariaDeviceID = ""
	r.a.mu.Unlock()
	r.api.fails("GetDevices", *spentUntil(time.UnixMilli(r.clock.Load()).Add(time.Hour)))
	r.a.resolveAriaDeviceID()
	if r.a.deviceID() == "" || r.count.asked.Load() != 1 {
		t.Fatalf("id %q after asking %d times", r.a.deviceID(), r.count.asked.Load())
	}
	r.api.returns("GetDevices", []types.Device{{ID: "real", Name: connectDeviceName()}})
	delete(r.api.err, "GetDevices")
	r.a.recordPollOutcome(true, *spentUntil(time.UnixMilli(r.clock.Load())))
	r.a.recordPollOutcome(true, nil)
	soon(t, "the real id is found", func() bool { return r.a.deviceID() == "real" })
}

func TestALostServiceIsFoundOutBetweenPolls(t *testing.T) {
	r := newPaceRig(t)
	r.run(4 * time.Second)
	asked := r.count.asked.Load()
	gone := errors.New("no route")
	r.a.probe = func(context.Context) error { return gone }
	lost := context.DeadlineExceeded
	r.count.err.Store(&lost)
	r.run(6 * time.Second)
	soon(t, "it is asked at once", func() bool { return r.count.asked.Load() > asked })

	// Requests that do get through say the probe is wrong here.
	r = newPaceRig(t)
	var probes atomic.Int64
	r.a.probe = func(context.Context) error { probes.Add(1); return gone }
	r.run(6 * time.Second)
	soon(t, "the probe rests", func() bool {
		r.a.mu.RLock()
		defer r.a.mu.RUnlock()
		return r.a.probeAt.Sub(r.a.now()) > 5*time.Minute
	})
	n := probes.Load()
	r.run(5 * time.Minute)
	if probes.Load() != n {
		t.Errorf("%d more probes in the rest", probes.Load()-n)
	}
}

// A connection made again is asked over at once: the next poll would come after
// the silence that counts as an outage. While the quota is used up there is
// nothing to ask, and that silence is none either.
func TestAReconnectIsNoOutage(t *testing.T) {
	for _, quota := range []time.Duration{0, time.Hour} {
		r := newPaceRig(t)
		session := func(st SessionLifecycle) {
			r.a.mu.Lock()
			r.a.sessionState = st
			r.a.mu.Unlock()
		}
		run := func(d time.Duration) {
			for range d / beatEvery {
				r.a.evaluateReach()
				if got := r.a.GetReachState().State; got == ReachLost {
					t.Fatalf("quota for %v: an outage reported", quota)
				}
				r.run(beatEvery)
			}
		}
		session(SessionConnected)
		run(4 * time.Second)
		if quota > 0 {
			r.count.err.Store(spentUntil(time.UnixMilli(r.clock.Load()).Add(quota)))
			run(pollHere)
			r.count.err.Store(nil)
		}
		session(SessionReconnecting)
		r.a.evaluateReach()
		session(SessionConnected)
		asked := r.count.asked.Load()
		run(4 * time.Second)
		if n := r.count.asked.Load() - asked; quota == 0 && n != 1 || quota > 0 && n != 0 {
			t.Errorf("quota for %v: asked %d times after the reconnect", quota, n)
		}
		for range (quota + time.Minute) / reachTick {
			r.clock.Add(reachTick.Milliseconds())
			r.a.evaluateReach()
			if got := r.a.GetReachState().State; got == ReachLost {
				t.Fatalf("quota for %v: an outage reported later", quota)
			}
			if r.clock.Load()/1000%2 == 0 {
				r.a.beat()
			}
		}
	}
}

func TestPollWait(t *testing.T) {
	for _, c := range []struct {
		name string
		in   paceInputs
		want time.Duration
	}{
		{"here or nowhere", paceInputs{}, pollHere},
		{"no answer", paceInputs{failing: true, remotePlays: true}, beatEvery},
		{"coming back", paceInputs{settling: true}, beatEvery},
		{"after a command", paceInputs{quick: true}, pollQuick},
		{"a phone plays", paceInputs{remotePlays: true, left: time.Minute}, pollElsewhere},
		{"its song ends", paceInputs{remotePlays: true, left: 8 * time.Second}, 9 * time.Second},
		{"it should have", paceInputs{remotePlays: true, left: time.Millisecond}, pollSongEnd},
	} {
		if got := pollWait(c.in); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
