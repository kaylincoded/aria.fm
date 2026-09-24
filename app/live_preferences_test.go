package app

import (
	"errors"
	"testing"

	"aria.fm/internal/librespot"
	"aria.fm/internal/settings"
)

// aria.fm-oy56. Normalisation and autoplay were both fixed into librespot at
// session-build time, so the only way to honour either was to stop the session
// and start a new one — which stops playback for a change that says nothing
// about the current track. The patched librespot carries a live setter for
// each, and the restart becomes the fallback rather than the mechanism.
//
// The thing these guard is the fallback staying a fallback. A live path that
// silently stops working would look exactly like the old behaviour, which was
// shipped and therefore looks normal.

func liveApp(t *testing.T) (*App, *fakePlayer) {
	t.Helper()
	a, lrs := playingApp(t)
	st, err := settings.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.settings = st
	return a, lrs
}

func TestNormalisationAppliesWithoutRestarting(t *testing.T) {
	a, lrs := liveApp(t)

	if err := a.SetNormalisation("album"); err != nil {
		t.Fatalf("SetNormalisation: %v", err)
	}
	if lrs.normSetCalls != 1 {
		t.Fatalf("SetNormalisation reached the player %d times, want 1", lrs.normSetCalls)
	}
	if lrs.lastNormSet.Mode != librespot.NormalisationAlbum {
		t.Errorf("player was handed mode %d, want album", lrs.lastNormSet.Mode)
	}
	// The whole point. A stop here is playback ending under the user for a
	// gain change.
	if lrs.stopCalls != 0 {
		t.Errorf("the session was stopped %d times; the live path must not restart anything", lrs.stopCalls)
	}
	if got := a.settings.Get().Playback.Normalisation; got != "album" {
		t.Errorf("persisted %q, want album — live is not instead of saved", got)
	}
}

func TestNormalisationFallsBackToTheRestartWhenUnsupported(t *testing.T) {
	a, lrs := liveApp(t)
	lrs.normSetErr = librespot.ErrSetNormalisationUnsupported

	if err := a.SetNormalisation("auto"); err != nil {
		t.Fatalf("SetNormalisation: %v", err)
	}
	// An older pinned cdylib still has to honour the setting, by the only
	// route it has.
	if lrs.stopCalls != 1 {
		t.Errorf("stopCalls = %d, want 1 — an unsupported setter must still apply the change", lrs.stopCalls)
	}
	if snap := a.resumeSnap(); snap == nil {
		t.Error("the fallback restart took no resume snapshot (aria.fm-hk2b)")
	}
}

// A failure that is NOT "unsupported" must not be swallowed into silence: the
// setting is saved, so the restart is what makes the app agree with it.
func TestNormalisationFallsBackWhenTheLiveCallFails(t *testing.T) {
	a, lrs := liveApp(t)
	lrs.normSetErr = errors.New("ffi: something else went wrong")

	if err := a.SetNormalisation("track"); err != nil {
		t.Fatalf("SetNormalisation: %v", err)
	}
	if lrs.stopCalls != 1 {
		t.Errorf("stopCalls = %d, want 1", lrs.stopCalls)
	}
}

// No session is not a failure. The preference is persisted and the next start
// carries it as an argument, so there is nothing to apply and nothing to
// restart.
func TestNormalisationWithNoSessionNeitherAppliesNorRestarts(t *testing.T) {
	a, lrs := liveApp(t)
	a.mu.Lock()
	a.sessionState = SessionIdle
	a.mu.Unlock()

	if err := a.SetNormalisation("auto"); err != nil {
		t.Fatalf("SetNormalisation: %v", err)
	}
	if lrs.normSetCalls != 0 {
		t.Errorf("reached the player %d times with no session", lrs.normSetCalls)
	}
	if lrs.stopCalls != 0 {
		t.Errorf("stopCalls = %d with no session to stop", lrs.stopCalls)
	}
	if got := a.settings.Get().Playback.Normalisation; got != "auto" {
		t.Errorf("persisted %q, want auto", got)
	}
}

func TestAutoplayAppliesWithoutRestarting(t *testing.T) {
	a, lrs := liveApp(t)

	if err := a.SetAutoplay("off"); err != nil {
		t.Fatalf("SetAutoplay: %v", err)
	}
	if lrs.stopCalls != 0 {
		t.Errorf("the session was stopped %d times; autoplay is live from 0.1.8", lrs.stopCalls)
	}
	if got := a.settings.Get().Playback.Autoplay; got != "off" {
		t.Errorf("persisted %q, want off", got)
	}
}

// Seeding before a session exists must not report success — the caller reads
// that as "applied" and would skip a restart that has nothing to skip.
func TestAutoplayBeforeASessionReportsNotApplied(t *testing.T) {
	a, _ := liveApp(t)
	a.mu.Lock()
	a.sessionState = SessionIdle
	a.mu.Unlock()

	if a.applyAutoplay("on") {
		t.Error("applyAutoplay reported the value live with no session running")
	}
}

// The invalid-input guards are the cheapest thing to break when a function
// grows a new branch in front of its validation.
func TestLivePreferencesStillRejectRubbish(t *testing.T) {
	a, lrs := liveApp(t)
	if err := a.SetNormalisation("lolwhat"); err == nil {
		t.Error("SetNormalisation accepted an unknown mode")
	}
	if err := a.SetAutoplay("maybe"); err == nil {
		t.Error("SetAutoplay accepted an unknown mode")
	}
	if lrs.normSetCalls != 0 || lrs.stopCalls != 0 {
		t.Errorf("a rejected mode still touched the player: norm=%d stop=%d",
			lrs.normSetCalls, lrs.stopCalls)
	}
}

// The preference the player is handed has to be the one that was just saved,
// not the one that was there before. Reading the store before the write is the
// obvious way to get this wrong and it is invisible without checking the value.
func TestNormalisationAppliesTheNewValueNotTheOld(t *testing.T) {
	a, lrs := liveApp(t)
	if err := a.settings.Update(func(s *settings.Settings) {
		s.Playback.Normalisation = "off"
	}); err != nil {
		t.Fatal(err)
	}

	if err := a.SetNormalisation("track"); err != nil {
		t.Fatalf("SetNormalisation: %v", err)
	}
	if lrs.lastNormSet.Mode != librespot.NormalisationTrack {
		t.Errorf("player got mode %d, want track — it was handed the pre-change value",
			lrs.lastNormSet.Mode)
	}
}
