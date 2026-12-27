package app

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// aria.fm-bgo2: with the quota used up the service refuses the listener's
// commands too, so nothing new could be started for half a day.

func newDirectRig(t *testing.T) *paceRig {
	t.Helper()
	r := newPaceRig(t)
	r.a.api = directAPI{spotifyAPI: r.count, send: r.a.sendDirect}
	return r
}

func (r *paceRig) sent(t *testing.T) []string {
	t.Helper()
	r.player.mu.Lock()
	defer r.player.mu.Unlock()
	var out []string
	for _, s := range r.player.sent {
		raw, err := json.Marshal(s.command)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, s.device+" "+string(raw))
	}
	return out
}

func TestWithTheQuotaUsedUpASongStillStarts(t *testing.T) {
	r := newDirectRig(t)
	spent := *spentUntil(time.UnixMilli(r.clock.Load()).Add(time.Hour))
	r.api.fails("Play", spent)
	r.count.err.Store(&spent)
	if err := r.a.Play(types.PlayRequest{ContextURI: "album:x", OffsetURI: "track:b", PositionMs: 5000}); err != nil {
		t.Fatalf("play: %v", err)
	}
	want := `aria-device {"context":{"uri":"album:x","url":"context://album:x"},"endpoint":"play","logging_params":{},` +
		`"options":{"seek_to":5000,"skip_to":{"track_uri":"track:b"}},"play_origin":{"feature_identifier":"aria.fm"}}`
	if got := r.sent(t); len(got) != 1 || got[0] != want {
		t.Errorf("sent %q\nwant %q", got, want)
	}
}

func TestTheDirectRouteIsOnlyForAUsedUpQuota(t *testing.T) {
	r := newDirectRig(t)
	if err := r.a.api.Next(t.Context(), "x"); err != nil {
		t.Fatal(err)
	}
	refused := &webapi.APIError{Status: 403}
	r.api.fails("Next", refused)
	if err := r.a.api.Next(t.Context(), "x"); !errors.Is(err, refused) {
		t.Errorf("err %v, want the refusal", err)
	}
	if got := r.sent(t); len(got) != 0 {
		t.Errorf("sent %q", got)
	}
	// One that fails leaves the reason the listener can use.
	r.api.fails("Next", *spentUntil(time.UnixMilli(r.clock.Load()).Add(time.Hour)))
	r.player.sendErr = errors.New("no session")
	if _, spent := webapi.QuotaUntil(r.a.api.Next(t.Context(), "x")); !spent {
		t.Error("the quota is no longer the reason given")
	}
}

func TestEachCommandAsDevicesSayIt(t *testing.T) {
	r := newDirectRig(t)
	spent := *spentUntil(time.UnixMilli(r.clock.Load()).Add(time.Hour))
	for _, m := range []string{"Play", "Pause", "Next", "Previous", "Seek", "SetShuffle", "SetRepeat", "AddToQueue"} {
		r.api.fails(m, spent)
	}
	api, ctx := r.a.api, t.Context()
	for _, c := range []struct {
		call func() error
		want string
	}{
		{func() error { return api.Play(ctx, webapi.PlayOptions{DeviceID: "d"}) }, `{"endpoint":"resume","logging_params":{}}`},
		{func() error {
			return api.Play(ctx, webapi.PlayOptions{DeviceID: "d", URIs: []string{"a", "b"}, Offset: &webapi.PlayOffset{Position: 1}})
		}, `{"context":{"pages":[{"tracks":[{"uri":"a"},{"uri":"b"}]}],"uri":"spotify:web-api","url":""},"endpoint":"play","logging_params":{},` +
			`"options":{"skip_to":{"track_index":1}},"play_origin":{"feature_identifier":"aria.fm"}}`},
		{func() error { return api.Pause(ctx, "d") }, `{"endpoint":"pause","logging_params":{}}`},
		{func() error { return api.Next(ctx, "d") }, `{"endpoint":"skip_next","logging_params":{}}`},
		{func() error { return api.Previous(ctx, "d") }, `{"endpoint":"skip_prev","logging_params":{}}`},
		{func() error { return api.Seek(ctx, 7, "d") }, `{"endpoint":"seek_to","logging_params":{},"position":7,"value":7}`},
		{func() error { return api.SetShuffle(ctx, true, "d") }, `{"endpoint":"set_shuffling_context","logging_params":{},"value":true}`},
		{func() error { return api.SetRepeat(ctx, "track", "d") }, `{"endpoint":"set_options","logging_params":{},"repeating_context":false,"repeating_track":true}`},
		{func() error { return api.AddToQueue(ctx, "a", unlistedDevice) },
			`{"endpoint":"add_to_queue","logging_params":{},"track":{"metadata":{"is_queued":"true"},"provider":"queue","uri":"a"}}`},
	} {
		n := len(r.sent(t))
		if err := c.call(); err != nil {
			t.Errorf("%s: %v", c.want, err)
			continue
		}
		device := "d "
		if n == 8 {
			device = " " // the engine knows its own
		}
		if got := r.sent(t); len(got) != n+1 || got[n] != device+c.want {
			t.Errorf("sent %q\nwant %q", got[n:], device+c.want)
		}
	}
}

// A song added while the quota was used up stayed aside for good.
func TestASongAddedWithTheQuotaUsedUpReachesThePlayer(t *testing.T) {
	r := newDirectRig(t)
	r.a.probe = nil
	r.count.err.Store(spentUntil(time.UnixMilli(r.clock.Load()).Add(time.Hour)))
	r.api.fails("AddToQueue", *r.count.err.Load())
	r.api.returns("GetTrack", historyTrack("a"))
	r.a.pendingQueue = []types.Track{{URI: "track:q"}}
	r.a.recordPollOutcome(true, *r.count.err.Load())
	r.goesOn("a")
	soon(t, "the song set aside is sent", func() bool { return len(r.sent(t)) == 1 })
	if err := r.a.AddToQueue("track:r"); err != nil {
		t.Fatal(err)
	}
	if got := r.sent(t); len(got) != 2 {
		t.Errorf("sent %q, want both songs", got)
	}
}
