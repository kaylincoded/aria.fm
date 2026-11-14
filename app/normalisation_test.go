package app

import (
	"testing"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/internal/settings"
)

// The normalization preference reaches librespot only through one argument on
// the FFI start call, so a break is silent (aria.fm-ny3l).

func TestNormalisationPreferenceMapping(t *testing.T) {
	for _, tc := range []struct {
		setting string
		want    librespot.NormalisationMode
		why     string
	}{
		{"", librespot.NormalisationOff, "unset is the pre-0.1.7 behaviour; an upgrade must not change what anyone hears"},
		{"off", librespot.NormalisationOff, ""},
		{"auto", librespot.NormalisationAuto, ""},
		{"album", librespot.NormalisationAlbum, ""},
		{"track", librespot.NormalisationTrack, ""},
		{"lolwhat", librespot.NormalisationOff, "an unknown value is off, not auto: a file written by a newer build must not change how this one sounds"},
	} {
		st, err := settings.NewStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Update(func(s *settings.Settings) { s.Playback.Normalisation = tc.setting }); err != nil {
			t.Fatal(err)
		}
		a := &App{settings: st}
		got := a.normalisationPreference()
		if got.Mode != tc.want {
			t.Errorf("normalisation %q: mode %d, want %d  %s", tc.setting, got.Mode, tc.want, tc.why)
		}
		if got.PregainDB != librespot.NormalisationPregainDefault {
			t.Errorf("normalisation %q: pregain %v, want the Spotify-equivalent default", tc.setting, got.PregainDB)
		}
		if got.ThresholdDBFS != librespot.NormalisationThresholdDefault {
			t.Errorf("normalisation %q: threshold %v, want librespot's own default", tc.setting, got.ThresholdDBFS)
		}
	}
}

// A nil settings store is a supported state.
func TestNormalisationPreferenceWithoutAStore(t *testing.T) {
	a := &App{}
	if got := a.normalisationPreference(); got.Mode != librespot.NormalisationOff {
		t.Fatalf("no settings store: mode %d, want off", got.Mode)
	}
}

// Drives the real start path and reads what the player was handed, so it
// fails if the production call site passes a zero Normalisation.
func TestNormalisationReachesTheStartCall(t *testing.T) {
	a, clk, _, lrs := lifecycleApp(t)
	st, err := settings.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Update(func(s *settings.Settings) { s.Playback.Normalisation = "album" }); err != nil {
		t.Fatal(err)
	}
	a.settings = st
	a.sessionAuth = &fakeAuth{signedIn: true, token: "a-token"}
	a.accountVerified = true // skip the /v1/me pre-flight, which needs the API

	a.scheduleReconnect()
	clk.awaitWaits(t, 1)
	clk.releaseAll()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if lrs.started() > 0 {
			lrs.mu.Lock()
			got := lrs.lastNorm.Mode
			lrs.mu.Unlock()
			if got != librespot.NormalisationAlbum {
				t.Fatalf("the session started with mode %d, want album (%d) — the preference did not reach the FFI call",
					got, librespot.NormalisationAlbum)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the session was never started, so nothing was proven")
}
