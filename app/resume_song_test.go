package app

import (
	"encoding/json"
	"testing"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/pkg/types"
)

func starts(a *App, uri, name string) {
	raw, _ := json.Marshal(map[string]string{"track": uri, "name": name, "position_ms": "0"})
	a.handleLibrespotEvent(librespot.EventPlayerTrackChanged, string(raw))
	a.handleLibrespotEvent(librespot.EventPlayerPlaying, string(raw))
}

// aria.fm-o92y: autoplay's song after a list is said to be in that list.
func TestAResumedSongItsListDoesNotHoldIsPlayedByItself(t *testing.T) {
	const asked = "svc:track:added"
	for _, c := range []struct {
		name, kind, started, called string
		saved                       []bool
		lists                       int
		alone                       bool
	}{
		{name: "a playlist starts from its top", kind: "playlist", started: "svc:track:first", called: "First", lists: 1, alone: true},
		{name: "a playlist that holds it", kind: "playlist", started: asked, called: "Added", lists: 1},
		{name: "the same song by another id", kind: "playlist", started: "svc:track:abroad", called: "Added", lists: 1},
		{name: "liked songs without it", kind: "collection", saved: []bool{false}, started: asked, called: "Added", alone: true},
		{name: "liked songs with it", kind: "collection", saved: []bool{true}, started: asked, called: "Added", lists: 1},
		{name: "liked songs that could not be asked", kind: "collection", started: "svc:track:first", called: "First", lists: 1, alone: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, api, now := lostPlayApp(t)
			if c.saved != nil {
				api.returns("CheckSavedTracks", c.saved)
			}
			*now = now.Add(time.Second)
			dropSession(a, &types.PlaybackState{
				IsPlaying: true, ProgressMs: 42_000, Item: &types.Track{URI: asked, Name: "Added"},
				Context: &types.PlaybackContext{URI: "svc:list", Type: c.kind},
			})
			player := a.librespot.(*fakePlayer)
			sent := func() (lists int, alone []trackLoad) { return len(playsAfter(api, 0)), player.trackLoads() }
			want := 0
			if c.alone {
				want = 1
			}
			check := func(resume func()) {
				t.Helper()
				lists, before := sent()
				resume()
				starts(a, c.started, c.called)
				soon(t, "the plays go out", func() bool {
					l, n := sent()
					return l-lists >= c.lists && len(n)-len(before) >= want
				})
				starts(a, "svc:track:next", "Next") // the listener skips
				time.Sleep(50 * time.Millisecond)
				l, n := sent()
				if l-lists != c.lists || len(n)-len(before) != want {
					t.Fatalf("%d plays of the list and %d of the song, want %d and %d", l-lists, len(n)-len(before), c.lists, want)
				}
				if want == 1 {
					if got := n[len(n)-1]; len(got.uris) != 1 || got.uris[0] != asked || got.positionMs != 42_000 {
						t.Errorf("by itself: %+v", got)
					}
				}
			}
			check(a.resumeAfterReconnect)

			// Play on a bar frozen by a stop goes the same way.
			a.mu.Lock()
			a.lastState = &types.PlaybackState{
				ProgressMs: 42_000, Item: &types.Track{URI: asked, Name: "Added"},
				Context: &types.PlaybackContext{URI: "svc:list", Type: c.kind},
			}
			a.playbackFrozen, a.localPos = true, localPosition{}
			a.mu.Unlock()
			check(func() {
				if err := a.Resume(); err != nil {
					t.Error(err)
				}
			})
		})
	}
}
