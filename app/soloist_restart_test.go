package app

import (
	"slices"
	"strings"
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

// It has the song, in its list, by itself: a play that names the list again
// started a playlist over when the song was one added after it.
func TestMusicGoesOnWhenSoloistIsBack(t *testing.T) {
	r, s := interrupted(t)
	s.State, s.PositionMs = soloist.Paused, 20_871
	r.solo.take()
	r.a.onSoloist(r.solo, s)
	var told []string
	soon(t, "the song goes on", func() bool {
		told = append(told, r.solo.take()...)
		return slices.Contains(told, "play")
	})
	i := slices.IndexFunc(told, func(s string) bool { return strings.HasPrefix(s, "seek 25") })
	if i < 0 || i > slices.Index(told, "play") {
		t.Errorf("told %q, want a seek to where it was and then play", told)
	}
	s.State = soloist.Playing
	r.a.onSoloist(r.solo, s)
	time.Sleep(100 * time.Millisecond)
	r.a.mu.RLock()
	defer r.a.mu.RUnlock()
	if r.a.unplayed != nil {
		t.Errorf("and it was asked for as well: %+v", r.a.unplayed.opts)
	}
}

func TestASongSoloistNoLongerHasIsPlayedAgain(t *testing.T) {
	r, s := interrupted(t)
	s.State, s.Track, s.PositionMs = soloist.Idle, "", 0
	r.a.onSoloist(r.solo, s)
	r.a.mu.Lock()
	r.a.ariaDeviceID = "solo-device"
	r.a.mu.Unlock()
	for end := time.Now().Add(soloLoads + 2*time.Second); ; time.Sleep(20 * time.Millisecond) {
		r.a.mu.RLock()
		p := r.a.unplayed
		r.a.mu.RUnlock()
		if p != nil {
			if p.track() != trackURI("a") || p.opts.PositionMs < 25_000 {
				t.Errorf("played %+v", p.opts)
			}
			return
		}
		if time.Now().After(end) {
			t.Fatal("never played")
		}
	}
}

// Two settings changed at once stop it twice, the second time before the
// song had gone on.
func TestASoloistStoppedAgainAtOnceStillGoesOn(t *testing.T) {
	r, s := interrupted(t)
	s.State = soloist.Paused
	early := s
	early.Track = ""
	r.a.onSoloist(r.solo, early)
	r.a.soloistStopped()
	soon(t, "the song is kept", func() bool {
		r.a.mu.RLock()
		defer r.a.mu.RUnlock()
		return r.a.soloResume != nil
	})
	r.solo.take()
	r.a.onSoloist(r.solo, s)
	soon(t, "it goes on", func() bool { return slices.Contains(r.solo.take(), "play") })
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

// aria.fm-o92y: the song's list began with another song, and the one asked
// for, played by itself after it, still goes to where it was.
func TestAnotherSongFirstDoesNotLoseThePosition(t *testing.T) {
	r := newSoloRig(t)
	s := r.signedIn("a")
	if err := r.a.playWithRetry(webapi.PlayOptions{URIs: []string{trackURI("b")}, PositionMs: 33_000, DeviceID: "solo-device"}); err != nil {
		t.Fatal(err)
	}
	r.solo.take()
	s.Track, s.PositionMs = trackURI("first"), 100
	r.a.onSoloist(r.solo, s)
	s.Track, s.PositionMs = trackURI("b"), 0
	r.a.onSoloist(r.solo, s)
	soon(t, "it is moved to 33000", func() bool { return slices.Contains(r.solo.take(), "seek 33000") })
}

func TestAPositionLeftOverIsNotTakenLater(t *testing.T) {
	r := newSoloRig(t)
	s := r.signedIn("a")
	if err := r.a.playWithRetry(webapi.PlayOptions{URIs: []string{trackURI("b")}, PositionMs: 33_000, DeviceID: "solo-device"}); err != nil {
		t.Fatal(err)
	}
	r.clock.Add((soloSeekFor + time.Second).Milliseconds())
	r.solo.take()
	s.Track, s.PositionMs = trackURI("b"), 0
	r.a.onSoloist(r.solo, s)
	time.Sleep(30 * time.Millisecond)
	if got := r.solo.take(); slices.Contains(got, "seek 33000") {
		t.Errorf("told %q long after the play", got)
	}
}

// aria.fm-o92y: until the new Soloist is known the service tells of a device
// nobody here knows, then of one with no song. The bar went away for either,
// and an open queue closed itself.
func TestTheBarStaysWhileSoloistComesBack(t *testing.T) {
	r, _ := interrupted(t)
	shown := func() bool {
		r.a.mu.RLock()
		defer r.a.mu.RUnlock()
		return r.a.lastState != nil && r.a.lastState.Item != nil
	}
	poll := func(id, here string, item *types.Track) {
		ps := &types.PlaybackState{IsPlaying: true, Item: item}
		ps.Device.ID = id
		r.api.set(ps)
		r.a.mu.Lock()
		r.a.ariaDeviceID = here
		r.a.mu.Unlock()
		r.a.pollPlayback()
	}
	poll("solo-device", "", soloTrack("a"))
	if !shown() {
		t.Fatal("blank while this device's id was not known")
	}
	poll("solo-device", "solo-device", nil)
	if !shown() {
		t.Fatal("blank while the song was loading")
	}
	poll("a-phone", "solo-device", soloTrack("a"))
	if got := r.a.remoteID(); got != "a-phone" { // its remote, at once
		t.Errorf("the music is on a phone and the remote is for %q", got)
	}

	r, _ = interrupted(t)
	r.clock.Add((soloSettles + time.Second).Milliseconds())
	poll("a-phone", "", soloTrack("a"))
	if shown() {
		t.Error("held on long after Soloist stopped")
	}
}
