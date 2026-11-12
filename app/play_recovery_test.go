package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// fakePlayAPI scripts the Play responses playWithRecovery sees and records
// every call so the tests can pin exact call counts — the property under
// test is "at most one replay, never a third", not just the final error.
type fakePlayAPI struct {
	playErrs  []error // response for the nth Play; past the end → success
	plays     []webapi.PlayOptions
	transfers []string
	state     *types.PlaybackState
	stateErr  error
	probes    int
}

func (f *fakePlayAPI) Play(_ context.Context, opts webapi.PlayOptions) error {
	n := len(f.plays)
	f.plays = append(f.plays, opts)
	if n < len(f.playErrs) {
		return f.playErrs[n]
	}
	return nil
}

func (f *fakePlayAPI) TransferPlayback(_ context.Context, deviceID string, _ bool) error {
	f.transfers = append(f.transfers, deviceID)
	return nil
}

func (f *fakePlayAPI) GetPlaybackState(context.Context) (*types.PlaybackState, error) {
	f.probes++
	return f.state, f.stateErr
}

// awaiter is a canned awaitDevice: returns id and counts invocations.
func awaiter(id string) (func(context.Context) string, *int) {
	calls := 0
	return func(context.Context) string {
		calls++
		return id
	}, &calls
}

var (
	deviceNotFound = webapi.ErrDeviceNotFound
	noActiveDevice = webapi.ErrNoActiveDevice
	content404     = &webapi.APIError{Status: 404, Message: "Not found."}
)

func TestPlayWithRecovery_DeviceNotFoundReplaysOnceAgainstRefreshedID(t *testing.T) {
	api := &fakePlayAPI{playErrs: []error{deviceNotFound}}
	await, calls := awaiter("fresh-id")
	err := playWithRecovery(context.Background(), api,
		webapi.PlayOptions{URIs: []string{"spotify:track:a"}, DeviceID: "stale-id"}, await)
	if err != nil {
		t.Fatalf("err = %v, want nil after replay", err)
	}
	if *calls != 1 {
		t.Fatalf("awaitDevice called %d times, want 1", *calls)
	}
	if len(api.plays) != 2 {
		t.Fatalf("Play called %d times, want 2 (original + one replay)", len(api.plays))
	}
	if api.plays[1].DeviceID != "fresh-id" {
		t.Errorf("replay targeted %q, want the re-resolved id", api.plays[1].DeviceID)
	}
	if api.plays[1].URIs[0] != "spotify:track:a" {
		t.Errorf("replay changed the request body: %+v", api.plays[1])
	}
	if len(api.transfers) != 0 {
		t.Errorf("device-not-found path must not transfer; got %v", api.transfers)
	}
}

func TestPlayWithRecovery_GivesUpWhenDeviceStaysUnregistered(t *testing.T) {
	api := &fakePlayAPI{playErrs: []error{deviceNotFound}}
	await, _ := awaiter("")
	err := playWithRecovery(context.Background(), api,
		webapi.PlayOptions{URIs: []string{"spotify:track:a"}, DeviceID: "id"}, await)
	if !errors.Is(err, webapi.ErrDeviceNotFound) {
		t.Fatalf("err = %v, want the original ErrDeviceNotFound", err)
	}
	if len(api.plays) != 1 {
		t.Fatalf("Play called %d times, want 1 — no replay against a device that never came back", len(api.plays))
	}
	if api.probes != 0 {
		t.Errorf("probed player state %d times with no device to probe", api.probes)
	}
}

// Spotify can 404 the delivery yet the play takes hold once the device
// re-registers. Replaying would restart the track.
func TestPlayWithRecovery_DoesNotReplayWhenFirstPlayLanded(t *testing.T) {
	api := &fakePlayAPI{
		playErrs: []error{deviceNotFound},
		state: &types.PlaybackState{
			Device:    types.Device{ID: "id"},
			IsPlaying: true,
			Item:      &types.Track{URI: "spotify:track:a"},
		},
	}
	await, _ := awaiter("id")
	err := playWithRecovery(context.Background(), api,
		webapi.PlayOptions{URIs: []string{"spotify:track:a"}, DeviceID: "id"}, await)
	if err != nil {
		t.Fatalf("err = %v, want nil — the request is already playing", err)
	}
	if len(api.plays) != 1 {
		t.Fatalf("Play called %d times, want 1: replaying a landed play restarts the track", len(api.plays))
	}
	if api.probes != 1 {
		t.Errorf("probed %d times, want 1", api.probes)
	}
}

// A probe that fails, or shows something else playing, must not block
// the replay — replaying is the safe side.
func TestPlayWithRecovery_ReplaysWhenProbeIsInconclusive(t *testing.T) {
	cases := []struct {
		name  string
		state *types.PlaybackState
		err   error
	}{
		{"probe errors", nil, errors.New("boom")},
		{"nothing playing", nil, nil},
		{"other track", &types.PlaybackState{Device: types.Device{ID: "id"}, IsPlaying: true, Item: &types.Track{URI: "spotify:track:other"}}, nil},
		{"paused", &types.PlaybackState{Device: types.Device{ID: "id"}, IsPlaying: false, Item: &types.Track{URI: "spotify:track:a"}}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			api := &fakePlayAPI{playErrs: []error{deviceNotFound}, state: c.state, stateErr: c.err}
			await, _ := awaiter("id")
			err := playWithRecovery(context.Background(), api,
				webapi.PlayOptions{URIs: []string{"spotify:track:a"}, DeviceID: "id"}, await)
			if err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
			if len(api.plays) != 2 {
				t.Fatalf("Play called %d times, want 2", len(api.plays))
			}
		})
	}
}

func TestPlayWithRecovery_ReplayFailureIsFinal(t *testing.T) {
	api := &fakePlayAPI{playErrs: []error{deviceNotFound, deviceNotFound}}
	await, calls := awaiter("id")
	err := playWithRecovery(context.Background(), api,
		webapi.PlayOptions{URIs: []string{"spotify:track:a"}, DeviceID: "id"}, await)
	if !errors.Is(err, webapi.ErrDeviceNotFound) {
		t.Fatalf("err = %v, want the replay's ErrDeviceNotFound", err)
	}
	if len(api.plays) != 2 || *calls != 1 {
		t.Fatalf("plays=%d awaits=%d, want 2/1 — recovery must not loop", len(api.plays), *calls)
	}
}

// The two recovery paths must not chain: a replay that comes back with the
// *other* sentinel is surfaced, not recovered again.
func TestPlayWithRecovery_PathsDoNotChain(t *testing.T) {
	t.Run("no-active-device then device-not-found", func(t *testing.T) {
		api := &fakePlayAPI{playErrs: []error{noActiveDevice, deviceNotFound}}
		await, calls := awaiter("id")
		err := playWithRecovery(context.Background(), api, webapi.PlayOptions{DeviceID: "id"}, await)
		if !errors.Is(err, webapi.ErrDeviceNotFound) {
			t.Fatalf("err = %v, want ErrDeviceNotFound surfaced", err)
		}
		if len(api.transfers) != 1 || len(api.plays) != 2 || *calls != 0 {
			t.Fatalf("transfers=%d plays=%d awaits=%d, want 1/2/0", len(api.transfers), len(api.plays), *calls)
		}
	})
	t.Run("device-not-found then no-active-device", func(t *testing.T) {
		api := &fakePlayAPI{playErrs: []error{deviceNotFound, noActiveDevice}}
		await, _ := awaiter("id")
		err := playWithRecovery(context.Background(), api, webapi.PlayOptions{DeviceID: "id"}, await)
		if !errors.Is(err, webapi.ErrNoActiveDevice) {
			t.Fatalf("err = %v, want ErrNoActiveDevice surfaced", err)
		}
		if len(api.transfers) != 0 || len(api.plays) != 2 {
			t.Fatalf("transfers=%d plays=%d, want 0/2", len(api.transfers), len(api.plays))
		}
	})
}

// A content 404 arrives as a plain *APIError and is not a device problem;
// it must surface immediately with no wait and no replay.
func TestPlayWithRecovery_ContentErrorsAreNotRetried(t *testing.T) {
	api := &fakePlayAPI{playErrs: []error{content404}}
	await, calls := awaiter("id")
	err := playWithRecovery(context.Background(), api,
		webapi.PlayOptions{ContextURI: "spotify:album:gone", DeviceID: "id"}, await)
	var apiErr *webapi.APIError
	if !errors.As(err, &apiErr) || apiErr != content404 {
		t.Fatalf("err = %v, want the *APIError back untouched", err)
	}
	if len(api.plays) != 1 || *calls != 0 || len(api.transfers) != 0 {
		t.Fatalf("plays=%d awaits=%d transfers=%d, want 1/0/0", len(api.plays), *calls, len(api.transfers))
	}
}

func TestPlayWithRecovery_RequiresDeviceID(t *testing.T) {
	api := &fakePlayAPI{}
	await, calls := awaiter("id")
	err := playWithRecovery(context.Background(), api, webapi.PlayOptions{}, await)
	if !errors.Is(err, webapi.ErrNoActiveDevice) {
		t.Fatalf("err = %v, want ErrNoActiveDevice", err)
	}
	if len(api.plays) != 0 || *calls != 0 {
		t.Fatalf("plays=%d awaits=%d, want 0/0", len(api.plays), *calls)
	}
}

func TestPlayLanded(t *testing.T) {
	playing := func(item, ctxURI string) *types.PlaybackState {
		ps := &types.PlaybackState{
			Device:    types.Device{ID: "id"},
			IsPlaying: true,
			Item:      &types.Track{URI: item},
		}
		if ctxURI != "" {
			ps.Context = &types.PlaybackContext{Type: "album", URI: ctxURI}
		}
		return ps
	}
	cases := []struct {
		name string
		opts webapi.PlayOptions
		ps   *types.PlaybackState
		want bool
	}{
		{"nil state", webapi.PlayOptions{DeviceID: "id"}, nil, false},
		{"other device", webapi.PlayOptions{DeviceID: "id"},
			&types.PlaybackState{Device: types.Device{ID: "phone"}, IsPlaying: true, Item: &types.Track{URI: "x"}}, false},
		{"bare resume, playing", webapi.PlayOptions{DeviceID: "id"}, playing("spotify:track:x", ""), true},
		{"bare resume, paused", webapi.PlayOptions{DeviceID: "id"},
			&types.PlaybackState{Device: types.Device{ID: "id"}, Item: &types.Track{URI: "x"}}, false},
		{"uris first matches", webapi.PlayOptions{DeviceID: "id", URIs: []string{"spotify:track:a", "spotify:track:b"}},
			playing("spotify:track:a", ""), true},
		{"uris first differs", webapi.PlayOptions{DeviceID: "id", URIs: []string{"spotify:track:a"}},
			playing("spotify:track:b", ""), false},
		{"context + uri offset match", webapi.PlayOptions{DeviceID: "id", ContextURI: "spotify:album:1",
			Offset: &webapi.PlayOffset{URI: "spotify:track:a"}}, playing("spotify:track:a", "spotify:album:1"), true},
		{"context matches, offset track differs", webapi.PlayOptions{DeviceID: "id", ContextURI: "spotify:album:1",
			Offset: &webapi.PlayOffset{URI: "spotify:track:a"}}, playing("spotify:track:b", "spotify:album:1"), false},
		{"context differs", webapi.PlayOptions{DeviceID: "id", ContextURI: "spotify:album:1",
			Offset: &webapi.PlayOffset{URI: "spotify:track:a"}}, playing("spotify:track:a", "spotify:album:2"), false},
		// Can't be told from pre-existing playback of the same context —
		// must fall to the replay side.
		{"context, no offset", webapi.PlayOptions{DeviceID: "id", ContextURI: "spotify:album:1"},
			playing("spotify:track:a", "spotify:album:1"), false},
		{"context, positional offset", webapi.PlayOptions{DeviceID: "id", ContextURI: "spotify:album:1",
			Offset: &webapi.PlayOffset{Position: 3}}, playing("spotify:track:a", "spotify:album:1"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := playLanded(c.opts, c.ps); got != c.want {
				t.Errorf("playLanded = %v, want %v", got, c.want)
			}
		})
	}
}

// transportFake scripts one device-scoped call's responses and records
// every device id it was invoked with.
type transportFake struct {
	errs  []error // response for the nth call; past the end → success
	calls []string
	stateProber
}

func (f *transportFake) call(_ context.Context, deviceID string) error {
	n := len(f.calls)
	f.calls = append(f.calls, deviceID)
	if n < len(f.errs) {
		return f.errs[n]
	}
	return nil
}

func TestIdempotentWithRecovery(t *testing.T) {
	t.Run("replays once against the refreshed id", func(t *testing.T) {
		f := &transportFake{errs: []error{deviceNotFound}}
		await, calls := awaiter("fresh")
		if err := idempotentWithRecovery(context.Background(), "stale", await, f.call); err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
		if len(f.calls) != 2 || f.calls[1] != "fresh" || *calls != 1 {
			t.Fatalf("calls=%v awaits=%d, want [stale fresh]/1", f.calls, *calls)
		}
	})
	t.Run("gives up when the device stays gone", func(t *testing.T) {
		f := &transportFake{errs: []error{deviceNotFound}}
		await, _ := awaiter("")
		if err := idempotentWithRecovery(context.Background(), "id", await, f.call); !errors.Is(err, webapi.ErrDeviceNotFound) {
			t.Fatalf("err = %v, want ErrDeviceNotFound", err)
		}
		if len(f.calls) != 1 {
			t.Fatalf("calls=%v, want exactly one", f.calls)
		}
	})
	t.Run("replay failure is final", func(t *testing.T) {
		f := &transportFake{errs: []error{deviceNotFound, deviceNotFound}}
		await, calls := awaiter("id")
		if err := idempotentWithRecovery(context.Background(), "id", await, f.call); !errors.Is(err, webapi.ErrDeviceNotFound) {
			t.Fatalf("err = %v, want ErrDeviceNotFound", err)
		}
		if len(f.calls) != 2 || *calls != 1 {
			t.Fatalf("calls=%v awaits=%d, want 2/1 — no loop", f.calls, *calls)
		}
	})
	t.Run("other errors pass through", func(t *testing.T) {
		restricted := &webapi.APIError{Status: 403, Message: "Restriction violated"}
		f := &transportFake{errs: []error{restricted}}
		await, calls := awaiter("id")
		err := idempotentWithRecovery(context.Background(), "id", await, f.call)
		var apiErr *webapi.APIError
		if !errors.As(err, &apiErr) || apiErr != restricted {
			t.Fatalf("err = %v, want the *APIError back", err)
		}
		if len(f.calls) != 1 || *calls != 0 {
			t.Fatalf("calls=%v awaits=%d, want 1/0", f.calls, *calls)
		}
	})
}

// stateFake is the probe skipWithRecovery reads after the device is back.
type stateFake struct {
	ps  *types.PlaybackState
	err error
}

func (s stateFake) GetPlaybackState(context.Context) (*types.PlaybackState, error) {
	return s.ps, s.err
}

func onDevice(item string) *types.PlaybackState {
	return &types.PlaybackState{Device: types.Device{ID: "id"}, IsPlaying: true, Item: &types.Track{URI: item}}
}

// A skip that landed must not be replayed (double skip); one that was
// dropped is replayed once for Next and never for Previous; anything the
// probe can't read is surfaced, not guessed.
func TestSkipWithRecovery(t *testing.T) {
	cases := []struct {
		name      string
		before    string
		sameItem  replayDecision
		probe     stateFake
		wantCalls int
		wantErr   bool
	}{
		{"landed: item moved", "spotify:track:a", replayNow, stateFake{ps: onDevice("spotify:track:b")}, 1, false},
		{"next dropped: same item → replay", "spotify:track:a", replayNow, stateFake{ps: onDevice("spotify:track:a")}, 2, false},
		{"previous: same item → never replay", "spotify:track:a", replayUnsure, stateFake{ps: onDevice("spotify:track:a")}, 1, true},
		{"previous: item moved → landed", "spotify:track:a", replayUnsure, stateFake{ps: onDevice("spotify:track:b")}, 1, false},
		{"no snapshot", "", replayNow, stateFake{ps: onDevice("spotify:track:b")}, 1, true},
		{"probe error", "spotify:track:a", replayNow, stateFake{err: errors.New("boom")}, 1, true},
		{"nothing playing", "spotify:track:a", replayNow, stateFake{}, 1, true},
		{"other device active", "spotify:track:a", replayNow,
			stateFake{ps: &types.PlaybackState{Device: types.Device{ID: "phone"}, IsPlaying: true, Item: &types.Track{URI: "spotify:track:b"}}}, 1, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &transportFake{errs: []error{deviceNotFound}}
			await, _ := awaiter("id")
			err := skipWithRecovery(context.Background(), c.probe, "id", c.before,
				func() replayDecision { return c.sameItem }, await, f.call)
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, c.wantErr)
			}
			if c.wantErr && !errors.Is(err, webapi.ErrDeviceNotFound) {
				t.Fatalf("err = %v, want the original ErrDeviceNotFound surfaced", err)
			}
			if len(f.calls) != c.wantCalls {
				t.Fatalf("calls=%v, want %d", f.calls, c.wantCalls)
			}
		})
	}
}

// listerFake scripts /devices: one response per GetDevices call, the last
// repeating. Mutex-guarded so concurrent pollers can share one.
type listerFake struct {
	mu        sync.Mutex
	responses [][]types.Device
	calls     int
}

func (l *listerFake) GetDevices(context.Context) ([]types.Device, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	i := min(l.calls, len(l.responses)-1)
	l.calls++
	return l.responses[i], nil
}

func (l *listerFake) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.calls
}

func ariaListed(id string) []types.Device {
	return []types.Device{{ID: "phone-id", Name: "Phone"}, {ID: id, Name: connectDeviceName()}}
}

var onlyPhone = []types.Device{{ID: "phone-id", Name: "Phone"}}

func TestPollAriaDevice(t *testing.T) {
	const tick = time.Millisecond

	t.Run("found on the first poll", func(t *testing.T) {
		a := &App{}
		l := &listerFake{responses: [][]types.Device{ariaListed("aria-1")}}
		if got := a.pollAriaDevice(context.Background(), l, 5, tick, nil); got != "aria-1" {
			t.Fatalf("got %q, want aria-1", got)
		}
		if a.deviceID() != "aria-1" || l.count() != 1 {
			t.Fatalf("cache=%q polls=%d, want aria-1/1", a.deviceID(), l.count())
		}
	})
	t.Run("found on a later poll", func(t *testing.T) {
		a := &App{}
		l := &listerFake{responses: [][]types.Device{onlyPhone, onlyPhone, ariaListed("aria-1")}}
		if got := a.pollAriaDevice(context.Background(), l, 5, tick, nil); got != "aria-1" {
			t.Fatalf("got %q, want aria-1", got)
		}
		if l.count() != 3 {
			t.Fatalf("polls=%d, want 3", l.count())
		}
	})
	t.Run("never found: bounded, cache untouched", func(t *testing.T) {
		a := &App{ariaDeviceID: "cached"}
		l := &listerFake{responses: [][]types.Device{onlyPhone}}
		if got := a.pollAriaDevice(context.Background(), l, 4, tick, nil); got != "" {
			t.Fatalf("got %q, want \"\"", got)
		}
		if l.count() != 4 || a.deviceID() != "cached" {
			t.Fatalf("polls=%d cache=%q, want 4/cached — a miss must not clear the cache", l.count(), a.deviceID())
		}
	})
	t.Run("ctx cancelled mid-poll returns promptly", func(t *testing.T) {
		a := &App{}
		l := &listerFake{responses: [][]types.Device{onlyPhone}}
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			time.Sleep(20 * time.Millisecond)
			cancel()
		}()
		start := time.Now()
		// 100 × 50ms = 5s of budget; the cancel must cut it to ~20ms.
		got := a.pollAriaDevice(ctx, l, 100, 50*time.Millisecond, nil)
		if elapsed := time.Since(start); got != "" || elapsed > time.Second {
			t.Fatalf("got %q after %s, want \"\" well inside 1s", got, elapsed)
		}
	})
	t.Run("hopeless stops before the first sleep", func(t *testing.T) {
		a := &App{}
		l := &listerFake{responses: [][]types.Device{ariaListed("aria-1")}}
		start := time.Now()
		got := a.pollAriaDevice(context.Background(), l, 100, 50*time.Millisecond, func() bool { return true })
		if elapsed := time.Since(start); got != "" || l.count() != 0 || elapsed > 40*time.Millisecond {
			t.Fatalf("got %q polls=%d after %s, want no poll and no sleep", got, l.count(), elapsed)
		}
	})
	t.Run("hopeless flipping mid-poll stops early", func(t *testing.T) {
		a := &App{}
		l := &listerFake{responses: [][]types.Device{onlyPhone}}
		got := a.pollAriaDevice(context.Background(), l, 100, tick, func() bool { return l.count() >= 2 })
		if got != "" || l.count() != 2 {
			t.Fatalf("got %q polls=%d, want \"\"/2", got, l.count())
		}
	})
	// resolveAriaDeviceID and awaitAriaDevice can overlap during a
	// reconnect; every poller writes the cache under a.mu while readers
	// hit deviceID(). Run under -race to prove it (go test -race -timeout
	// 5m ./app; task test:race for the whole tree).
	t.Run("concurrent pollers converge", func(t *testing.T) {
		a := &App{}
		l := &listerFake{responses: [][]types.Device{onlyPhone, ariaListed("aria-1")}}
		const pollers = 8
		var wg sync.WaitGroup
		results := make([]string, pollers)
		for i := range pollers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				results[i] = a.pollAriaDevice(context.Background(), l, 10, tick, nil)
			}()
		}
		stop := make(chan struct{})
		go func() {
			for {
				select {
				case <-stop:
					return
				default:
					_ = a.deviceID()
				}
			}
		}()
		wg.Wait()
		close(stop)
		for i, r := range results {
			if r != "aria-1" {
				t.Errorf("poller %d got %q, want aria-1", i, r)
			}
		}
		if a.deviceID() != "aria-1" {
			t.Errorf("cache = %q, want aria-1", a.deviceID())
		}
	})
}
