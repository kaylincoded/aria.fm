package app

import (
	"testing"

	"aria.fm/internal/librespot"
)

// aria.fm-dpa4.8. While a load is on, App asks the player whether Spotify
// holds audio keys back and says so (playback:keys-held); the load's end
// says they are no longer held, and ends the asking.
func TestALoadSaysWhenSpotifyHoldsKeysBack(t *testing.T) {
	a, clk, em, lrs := lifecycleApp(t)
	lrs.keysHeld.Store(true)
	a.handleLibrespotEvent(librespot.EventPlayerOther, `{"kind":"loading","track":"spotify:track:x","position_ms":"0"}`)
	waitFor(t, func() bool { return em.countOf("playback:keys-held") == 1 })
	if d, _ := em.last("playback:keys-held"); d != true {
		t.Fatalf("keys held: said %v, want true", d)
	}

	a.handleLibrespotEvent(librespot.EventPlayerPlaying, `{"track":"spotify:track:x","position_ms":"0"}`)
	clk.releaseAll()
	waitFor(t, func() bool { return em.countOf("playback:keys-held") == 2 })
	if d, _ := em.last("playback:keys-held"); d != false {
		t.Fatalf("after the song plays: said %v, want false", d)
	}
	a.mu.Lock()
	watching := a.keysWatch
	a.mu.Unlock()
	if watching {
		t.Error("the asking goes on after the load ended")
	}
}

// Keys never held: nothing is said.
func TestALoadWithKeysGivenSaysNothing(t *testing.T) {
	a, clk, em, _ := lifecycleApp(t)
	a.handleLibrespotEvent(librespot.EventPlayerOther, `{"kind":"loading","track":"spotify:track:x","position_ms":"0"}`)
	waitFor(t, func() bool { return len(clk.recorded()) >= 1 })
	a.handleLibrespotEvent(librespot.EventPlayerPlaying, `{"track":"spotify:track:x","position_ms":"0"}`)
	clk.releaseAll()
	waitFor(t, func() bool { a.mu.Lock(); defer a.mu.Unlock(); return !a.keysWatch })
	if n := em.countOf("playback:keys-held"); n != 0 {
		t.Errorf("keys never held, yet said %d times", n)
	}
}
