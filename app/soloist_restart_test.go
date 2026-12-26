package app

import (
	"slices"
	"testing"
	"time"

	"aria.fm/internal/soloist"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// Soloist can start a play at the song's beginning whatever position the play
// names, so it is moved there once it plays.
func TestAPlayFromAPositionIsMovedThereOnSoloist(t *testing.T) {
	r := newSoloRig(t)
	s := r.signedIn("a")
	s.State = soloist.Paused
	r.a.onSoloist(r.solo, s)
	if err := r.a.playWithRetry(webapi.PlayOptions{URIs: []string{trackURI("b")}, PositionMs: 75_000, DeviceID: "solo-device"}); err != nil {
		t.Fatal(err)
	}
	r.solo.take()
	s.State, s.Track, s.Name, s.PositionMs = soloist.Playing, trackURI("b"), "b", 0
	r.a.onSoloist(r.solo, s)
	soon(t, "it is moved to 75000", func() bool { return slices.Contains(r.solo.take(), "seek 75000") })

	// Once: the listener going back to the start stays there.
	s.PositionMs = 1
	r.a.onSoloist(r.solo, s)
	time.Sleep(30 * time.Millisecond)
	if got := r.solo.take(); len(got) != 0 {
		t.Errorf("then told %q", got)
	}
}

func soloTrack(id string) *types.Track {
	tr := historyTrack(id)
	tr.URI = trackURI(id)
	return tr
}

// interrupted is Soloist gone while it played a, 25 s in.
func interrupted(t *testing.T) (*soloRig, soloist.Status) {
	r := newSoloRig(t)
	s := r.signedIn("a")
	s.PositionMs = 25_000
	r.a.onSoloist(r.solo, s)
	ps := &types.PlaybackState{IsPlaying: true, ProgressMs: 23_000, Item: soloTrack("a")}
	ps.Device.ID = "solo-device"
	r.a.mu.Lock()
	r.a.lastState = ps
	r.a.mu.Unlock()
	r.a.soloistStopped()
	return r, s
}

// A new Soloist tells of the song it last saved, some seconds back.
func TestARestartedSoloistsOldPositionIsNotTaken(t *testing.T) {
	r, s := interrupted(t)
	r.a.dropSoloResume()
	s.State, s.PositionMs = soloist.Paused, 20_871
	r.a.onSoloist(r.solo, s)
	r.a.mu.RLock()
	ms, ok := r.a.localPositionForLocked(trackURI("a"), 0)
	r.a.mu.RUnlock()
	if !ok || ms < 25_000 {
		t.Errorf("the position is %d %v, want the 25000 it had reached", ms, ok)
	}
}

func TestMusicGoesOnWhenSoloistIsBack(t *testing.T) {
	r, s := interrupted(t)
	s.State, s.PositionMs = soloist.Paused, 20_871
	r.a.onSoloist(r.solo, s)
	r.a.mu.Lock()
	r.a.ariaDeviceID = "solo-device"
	r.a.mu.Unlock()
	soon(t, "the song is played again", func() bool {
		r.a.mu.RLock()
		defer r.a.mu.RUnlock()
		p := r.a.unplayed
		return p != nil && p.opts.PositionMs >= 25_000 && (slices.Contains(p.opts.URIs, trackURI("a")) || p.opts.Offset != nil && p.opts.Offset.URI == trackURI("a"))
	})
}

func TestAPausedSongStaysPausedWhenSoloistIsBack(t *testing.T) {
	r := newSoloRig(t)
	s := r.signedIn("a")
	s.State = soloist.Paused
	r.a.onSoloist(r.solo, s)
	r.a.mu.Lock()
	r.a.lastState = &types.PlaybackState{Item: soloTrack("a")}
	r.a.mu.Unlock()
	r.a.soloistStopped()
	r.a.onSoloist(r.solo, s)
	r.a.mu.Lock()
	r.a.ariaDeviceID = "solo-device"
	r.a.mu.Unlock()
	time.Sleep(200 * time.Millisecond) // the wait for the id looks every 50 ms
	r.a.mu.RLock()
	defer r.a.mu.RUnlock()
	if r.a.unplayed != nil {
		t.Errorf("played %+v by itself", r.a.unplayed.opts)
	}
}
