package app

import (
	"testing"
	"time"

	"aria.fm/pkg/types"
)

// The engine's connection coming and going is nothing to what Soloist
// plays: picked up again, the song jumped back to where it was at the drop.
func TestTheEnginesReconnectLeavesSoloistPlaying(t *testing.T) {
	r := newSoloRig(t)
	r.signedIn("a")
	ps := &types.PlaybackState{IsPlaying: true, ProgressMs: 83_580, Item: soloTrack("a")}
	ps.Device.ID = "solo-device"
	r.a.mu.Lock()
	r.a.lastState = ps
	captured := r.a.captureResumeLocked()
	r.a.mu.Unlock()
	if captured {
		t.Error("the engine's drop kept Soloist's song to play again")
	}
	// Kept before Soloist came in, it is not for it either.
	r.a.mu.Lock()
	r.a.resumeOnReconnect = &resumeSnapshot{trackURI: trackURI("a"), positionMs: 83_580, wasPlaying: true}
	r.a.mu.Unlock()
	r.a.resumeAfterReconnect()
	time.Sleep(20 * time.Millisecond)
	r.a.mu.RLock()
	defer r.a.mu.RUnlock()
	if r.a.unplayed != nil {
		t.Errorf("Soloist was told to play %+v", r.a.unplayed.opts)
	}
}
