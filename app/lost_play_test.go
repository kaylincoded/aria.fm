package app

import (
	"testing"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// aria.fm-llxm.2. A play clicked just as the session drops never reaches
// player:playing: the track loads, the session dies, the bar freezes it as
// paused. The reconnect snapshot reads the last poll, which says "not
// playing", so nothing is replayed and the click is lost (MacBook,
// 2026-11-14 17:42:09: one click, then a second to get any music).

const lostPlayCollection = "spotify:user:u:collection"

func lostPlayApp(t *testing.T) (*App, *fakeAPI, *time.Time) {
	t.Helper()
	a, _, _, _ := lifecycleApp(t)
	api := newFakeAPI()
	now := time.Unix(1_700_000_000, 0)
	a.api = api
	a.nowFn = func() time.Time { return now }
	a.mu.Lock()
	a.sessionState = SessionConnected
	a.ariaDeviceID = "dev"
	a.mu.Unlock()
	return a, api, &now
}

// click is the play the listener asked for, through the function every
// play goes through.
func click(t *testing.T, a *App) webapi.PlayOptions {
	t.Helper()
	opts := webapi.PlayOptions{
		ContextURI: lostPlayCollection,
		Offset:     &webapi.PlayOffset{URI: "spotify:track:clicked"},
		DeviceID:   "dev",
	}
	if err := a.playWithRetry(opts); err != nil {
		t.Fatalf("playWithRetry: %v", err)
	}
	return opts
}

// dropSession is the session ending, as the FFI reports it, with the bar
// frozen on what the poll last said.
func dropSession(a *App, last *types.PlaybackState) {
	a.mu.Lock()
	a.lastState = last
	a.mu.Unlock()
	a.handleLibrespotEvent(librespot.EventPlaybackEnded, "{}")
}

func playsAfter(api *fakeAPI, n int) []webapi.PlayOptions {
	api.mu.Lock()
	defer api.mu.Unlock()
	var out []webapi.PlayOptions
	for _, c := range api.calls {
		if c.method == "Play" {
			out = append(out, c.args[0].(webapi.PlayOptions))
		}
	}
	if len(out) <= n {
		return nil
	}
	return out[n:]
}

func TestAPlayTheSessionDroppedIsReplayedAfterTheReconnect(t *testing.T) {
	a, api, now := lostPlayApp(t)
	asked := click(t, a)
	*now = now.Add(time.Second)
	// The bar the freeze left: the clicked track, paused at 0.
	dropSession(a, &types.PlaybackState{IsPlaying: false, Item: &types.Track{URI: "spotify:track:clicked"}})

	a.resumeAfterReconnect()

	replays := playsAfter(api, 1)
	if len(replays) != 1 {
		t.Fatalf("after the reconnect: %d play(s), want the click replayed once; calls %v", len(replays), api.log())
	}
	got := replays[0]
	if got.ContextURI != asked.ContextURI || got.Offset == nil || got.Offset.URI != asked.Offset.URI {
		t.Errorf("replayed %+v (offset %+v), want the click: %s at %s", got, got.Offset, asked.ContextURI, asked.Offset.URI)
	}
}

// A play that did start is the snapshot's business: a drop later in the song
// resumes where it was, not from the top of the click.
func TestAPlayThatStartedResumesFromThePollNotTheClick(t *testing.T) {
	a, api, now := lostPlayApp(t)
	click(t, a)
	a.handleLibrespotEvent(librespot.EventPlayerPlaying, `{"track":"spotify:track:clicked","position_ms":"0"}`)
	*now = now.Add(5 * time.Second)
	dropSession(a, &types.PlaybackState{
		IsPlaying:  true,
		ProgressMs: 5_000,
		Item:       &types.Track{URI: "spotify:track:clicked"},
		Context:    &types.PlaybackContext{URI: lostPlayCollection, Type: "collection"},
	})

	a.resumeAfterReconnect()

	replays := playsAfter(api, 1)
	if len(replays) != 1 {
		t.Fatalf("after the reconnect: %d play(s), want one resume; calls %v", len(replays), api.log())
	}
	if replays[0].PositionMs != 5_000 {
		t.Errorf("resumed at %dms, want 5000: the click replaced the snapshot of a track that was playing", replays[0].PositionMs)
	}
}

// A click long before the drop is not what the listener is waiting for: the
// paused bar has been in front of them since. Nothing plays on its own.
func TestAnOldClickIsNotReplayed(t *testing.T) {
	a, api, now := lostPlayApp(t)
	click(t, a)
	*now = now.Add(10 * time.Minute)
	dropSession(a, &types.PlaybackState{IsPlaying: false, Item: &types.Track{URI: "spotify:track:clicked"}})

	a.resumeAfterReconnect()

	if replays := playsAfter(api, 1); len(replays) != 0 {
		t.Errorf("a click from 10 minutes before the drop was replayed: %+v", replays)
	}
}

// Pausing before the click's track started takes the click back: the
// reconnect must not start what the listener has since stopped.
func TestAPauseAfterTheClickCancelsTheReplay(t *testing.T) {
	a, api, now := lostPlayApp(t)
	click(t, a)
	if err := a.Pause(); err != nil {
		t.Fatalf("Pause: %v", err)
	}
	*now = now.Add(time.Second)
	dropSession(a, &types.PlaybackState{IsPlaying: false, Item: &types.Track{URI: "spotify:track:clicked"}})

	a.resumeAfterReconnect()

	if replays := playsAfter(api, 1); len(replays) != 0 {
		t.Errorf("a click the listener paused was replayed after the reconnect: %+v", replays)
	}
}
