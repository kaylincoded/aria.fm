package app

import (
	"sync"
	"testing"

	"aria.fm/pkg/types"
)

// freezePlayback and blankPlayback decide what the now-playing bar does when
// playback stops out from under the app (aria.fm-3tj5).

type recordingEmitter struct {
	mu     sync.Mutex
	events []emitted
}

type emitted struct {
	name string
	data any
}

func (r *recordingEmitter) Emit(e Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, emitted{e.EventName(), e.Payload()})
}

func (r *recordingEmitter) last(name string) (any, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := len(r.events) - 1; i >= 0; i-- {
		if r.events[i].name == name {
			return r.events[i].data, true
		}
	}
	return nil, false
}

// countOf is how many events named name went out.
func (r *recordingEmitter) countOf(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, e := range r.events {
		if e.name == name {
			n++
		}
	}
	return n
}

func (r *recordingEmitter) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.events)
}

// aria.fm-2ve: playback stopped with a track loaded should keep the bar and
// its metadata, pinned as paused, rather than blanking.
func TestFreezePlaybackKeepsTheTrackAndPausesIt(t *testing.T) {
	em := &recordingEmitter{}
	a := &App{emit: em}
	a.lastState = &types.PlaybackState{
		IsPlaying:  true,
		ProgressMs: 30_000,
		Item:       &types.Track{Name: "Loaded", URI: "spotify:track:x"},
	}

	a.freezePlayback()

	data, ok := em.last("playback:state")
	if !ok {
		t.Fatal("no playback:state emitted")
	}
	ps, ok := data.(*types.PlaybackState)
	if !ok {
		t.Fatalf("payload is %T, want *types.PlaybackState", data)
	}
	if ps.Item == nil || ps.Item.Name != "Loaded" {
		t.Fatal("the track was dropped — the bar would blank, which is the bug")
	}
	if ps.IsPlaying {
		t.Error("frozen state still says playing")
	}
	if ps.ProgressMs != 30_000 {
		t.Errorf("ProgressMs = %d, want the pinned position 30000", ps.ProgressMs)
	}
	if !a.playbackFrozen {
		t.Error("playbackFrozen was not set")
	}
	// A frozen session cannot accept queue adds — they would be dropped.
	if a.cloudActive {
		t.Error("cloudActive stayed true while the session was gone")
	}
}

// Freezing twice must not emit twice: the second call is a no-op, or the UI
// gets a redundant state push on every poll during a stall.
func TestFreezePlaybackIsIdempotent(t *testing.T) {
	em := &recordingEmitter{}
	a := &App{emit: em}
	a.lastState = &types.PlaybackState{Item: &types.Track{Name: "Loaded"}}

	a.freezePlayback()
	after := em.count()
	a.freezePlayback()

	if em.count() != after {
		t.Fatalf("a second freeze emitted again (%d -> %d)", after, em.count())
	}
}

// Nothing loaded means nothing to freeze.
func TestFreezePlaybackDoesNothingWithNoTrack(t *testing.T) {
	em := &recordingEmitter{}
	a := &App{emit: em, lastState: nil}
	a.freezePlayback()
	if em.count() != 0 {
		t.Fatalf("emitted %d event(s) with nothing loaded", em.count())
	}
}

// Playback moved to another device: the bar SHOULD clear, and the emitted
// state must be empty rather than stale.
func TestBlankPlaybackClearsEverything(t *testing.T) {
	em := &recordingEmitter{}
	a := &App{emit: em}
	a.lastState = &types.PlaybackState{Item: &types.Track{Name: "Elsewhere"}}
	a.lastTrackURI = "spotify:track:x"
	a.playbackFrozen = true

	a.blankPlayback()

	data, ok := em.last("playback:state")
	if !ok {
		t.Fatal("no playback:state emitted")
	}
	ps := data.(*types.PlaybackState)
	if ps.Item != nil {
		t.Error("emitted a track while blanking")
	}
	if a.lastState != nil || a.lastTrackURI != "" || a.playbackFrozen {
		t.Error("internal state was not cleared")
	}
	if a.cloudActive {
		t.Error("cloudActive stayed true after playback moved to another device")
	}
}

// Already blank is a no-op — otherwise every poll with a remote device
// re-emits an empty state.
func TestBlankPlaybackIsIdempotent(t *testing.T) {
	em := &recordingEmitter{}
	a := &App{emit: em}
	a.blankPlayback()
	if em.count() != 0 {
		t.Fatalf("emitted %d event(s) when already blank", em.count())
	}
}
