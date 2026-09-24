package app

import (
	"errors"
	"testing"

	"aria.fm/pkg/types"
)

// aria.fm-hk2b. Every user-initiated session restart — Preferences ▸ Playback
// normalisation and autoplay, the cache-cap Apply, Clear cache — stops the
// FFI and comes back through fastRestart, which skips scheduleReconnect. A
// resumeSnapshot was only ever captured inside scheduleReconnect, so
// resumeAfterReconnect found nothing to do and the music simply ended. The
// user saw a toggle that silently stopped playback.
//
// These drive requestSessionRestart, which is the one place all four call
// sites converge.

// playingApp is a live session with a track on it: the state a user is in when
// they open Preferences and flip something.
func playingApp(t *testing.T) (*App, *fakePlayer) {
	t.Helper()
	a, _, _, lrs := lifecycleApp(t)
	a.mu.Lock()
	a.sessionState = SessionConnected
	a.lastState = &types.PlaybackState{
		IsPlaying:  true,
		ProgressMs: 91_000,
		Item:       &types.Track{URI: "spotify:track:live", Name: "live"},
		Context:    &types.PlaybackContext{URI: "spotify:album:ctx", Type: "album"},
	}
	a.mu.Unlock()
	return a, lrs
}

func (a *App) resumeSnap() *resumeSnapshot {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.resumeOnReconnect
}

func TestApplyRestartSnapshotsPlaybackSoItCanResume(t *testing.T) {
	a, lrs := playingApp(t)

	if err := a.requestSessionRestart(false); err != nil {
		t.Fatalf("requestSessionRestart: %v", err)
	}
	if lrs.stopCalls != 1 {
		t.Fatalf("librespot.Stop called %d times, want 1", lrs.stopCalls)
	}

	snap := a.resumeSnap()
	if snap == nil {
		t.Fatal("no resume snapshot: this is the bug — the session is being torn " +
			"down deliberately and nothing recorded what was playing, so the " +
			"restart lands silent and the user has to press Play")
	}
	if snap.trackURI != "spotify:track:live" {
		t.Errorf("trackURI = %q, want the track that was playing", snap.trackURI)
	}
	if snap.positionMs != 91_000 {
		t.Errorf("positionMs = %d, want 91000 — resuming at zero replays the track", snap.positionMs)
	}
	if !snap.wasPlaying {
		t.Error("wasPlaying = false while the state said playing; resumeAfterReconnect drops those")
	}
	if snap.context == nil || snap.context.URI != "spotify:album:ctx" {
		t.Errorf("context = %+v, want the album — without it next/previous stop walking the list", snap.context)
	}
}

// Paused is not playing. The snapshot is still taken (resumeAfterReconnect
// owns that decision), but it must not claim playback was running, or a user
// who pauses, changes a setting, and walks away comes back to music.
func TestApplyRestartDoesNotInventPlayback(t *testing.T) {
	a, _ := playingApp(t)
	a.mu.Lock()
	a.lastState.IsPlaying = false
	a.mu.Unlock()

	if err := a.requestSessionRestart(false); err != nil {
		t.Fatalf("requestSessionRestart: %v", err)
	}
	if snap := a.resumeSnap(); snap != nil && snap.wasPlaying {
		t.Error("a restart from paused recorded wasPlaying — it would start playing on its own")
	}
}

// The teardown that never happened must not leave a snapshot armed. Stop
// failed, so no fastRestart is coming; the next reconnect could be an hour
// later, and it would resume a track from an hour ago at an hour-old position.
func TestApplyRestartDropsTheSnapshotWhenStopFails(t *testing.T) {
	a, lrs := playingApp(t)
	lrs.stopErr = errors.New("ffi: stop refused")

	if err := a.requestSessionRestart(false); err == nil {
		t.Fatal("requestSessionRestart reported success while Stop failed")
	}
	if snap := a.resumeSnap(); snap != nil {
		t.Errorf("snapshot left armed after a failed teardown: %+v", snap)
	}
	a.mu.RLock()
	pending := a.pendingApplyRestart
	a.mu.RUnlock()
	if pending {
		t.Error("pendingApplyRestart left armed after a failed teardown")
	}
}

// An in-flight reconnect's snapshot was taken at the drop. A restart requested
// afterwards reads lastState, which the outage has already frozen — the older
// snapshot is the truer one and must win.
func TestApplyRestartKeepsAnEarlierSnapshot(t *testing.T) {
	a, _ := playingApp(t)
	earlier := &resumeSnapshot{trackURI: "spotify:track:earlier", positionMs: 5_000, wasPlaying: true}
	a.mu.Lock()
	a.resumeOnReconnect = earlier
	a.mu.Unlock()

	if err := a.requestSessionRestart(false); err != nil {
		t.Fatalf("requestSessionRestart: %v", err)
	}
	if got := a.resumeSnap(); got != earlier {
		t.Errorf("snapshot overwritten: got %+v, want the one taken at the drop", got)
	}
}

// Nothing playing is not something to resume, and must not produce an empty
// snapshot that resumeAfterReconnect then has to guard against.
func TestApplyRestartWithNothingPlayingCapturesNothing(t *testing.T) {
	a, _, _, _ := lifecycleApp(t)
	a.mu.Lock()
	a.sessionState = SessionConnected
	a.mu.Unlock()

	if err := a.requestSessionRestart(false); err != nil {
		t.Fatalf("requestSessionRestart: %v", err)
	}
	if snap := a.resumeSnap(); snap != nil {
		t.Errorf("snapshot taken with no playback state: %+v", snap)
	}
}
