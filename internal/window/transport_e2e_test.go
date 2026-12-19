package window

import (
	"testing"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

// e2e/transport.spec.ts: each control reaches the backend with its own
// method, and the bar follows what the backend says, not the last click.

func TestTransportReachesTheBackend(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	// pause reaches the backend, not just the button
	if err := tt.Click("Pause"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "pause" {
		t.Fatalf("Pause called %q", got)
	}
	settle(tt)
	if _, ok := tt.Find("Resume"); !ok {
		t.Error("no Resume after pausing")
	}
	// resume reaches the backend
	if err := tt.Click("Resume"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "play" {
		t.Fatalf("Resume called %q", got)
	}
	settle(tt)
	// next and previous each call their own method
	if err := tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "next" {
		t.Errorf("Next called %q", got)
	}
	if err := tt.Click("Previous"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "previous" {
		t.Errorf("Previous called %q", got)
	}
	// shuffle and repeat send the state they are switching TO
	if err := tt.Click("Enable shuffle"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "shuffle" || !s.st.shuffle {
		t.Errorf("shuffle: %q, on %v", got, s.st.shuffle)
	}
	settle(tt)
	if _, ok := tt.Find("Disable shuffle"); !ok {
		t.Error("no Disable shuffle once on")
	}
	before := s.st.repeat
	if err := tt.Click("Repeat " + orOff(before)); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "repeat" || s.st.repeat != nextRepeat(before) {
		t.Errorf("repeat: %q, %q → %q", got, before, s.st.repeat)
	}
}

func TestTheBarFollowsTheBackend(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	// a playback:state event overrides what the click optimistically showed
	if err := tt.Click("Pause"); err != nil {
		t.Fatal(err)
	}
	next(t, calls)
	settle(tt)
	ps := &types.PlaybackState{IsPlaying: true, ProgressMs: 60_000, Item: s.st.track}
	edit(s, tt, func() { s.st.apply(ps, ttNow(tt)) })
	settle(tt)
	if _, ok := tt.Find("Pause"); !ok {
		t.Error("the event's playing state didn't override the optimistic pause")
	}
	// the bar renders the track the backend names, not the one it started with
	was := s.st.track.Name
	other := *s.st.track
	other.ID, other.URI, other.Name = "fx-other", "spotify:track:fx-other", "Sweep Track 2"
	edit(s, tt, func() { s.st.apply(&types.PlaybackState{IsPlaying: true, Item: &other}, ttNow(tt)) })
	settle(tt)
	if !tt.HasText("Sweep Track 2") {
		t.Error("the bar doesn't show the track the backend named")
	}
	if tt.HasText(was) && s.st.track.Name == was {
		t.Errorf("the bar still shows %q", was)
	}
}

// Playback that stops out from under the app (the session dropped a second
// after it started): librespot says player:stopped and the backend freezes
// the state as paused (aria.fm-2ve). The bar stops too — it doesn't keep
// gliding as if playing because the stop came inside the window after
// player:playing, where a poll would be ignored.
func TestPlayerStoppedFreezesTheBar(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	e := &emitter{update: func(fn func()) { testUpdates <- fn }, s: s}
	e.Emit(app.WireEvent("player:playing", nil))
	settle(tt)
	frozen := &types.PlaybackState{IsPlaying: false, ProgressMs: 1000, Item: s.st.track}
	e.Emit(app.WireEvent("playback:state", frozen))
	e.Emit(app.WireEvent("player:stopped", nil))
	settle(tt)
	if s.st.playing {
		t.Fatal("the bar still plays after player:stopped")
	}
	if _, ok := tt.Find("Resume"); !ok {
		t.Error("no Resume on the bar")
	}
}
