package app

import (
	"testing"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/internal/settings"
)

// The normalisation preference reaches librespot through exactly one argument
// on the FFI start call. Nothing else observes it, so a break between the
// settings file and that argument is silent — the setting appears to save, and
// playback sounds the same as it did (aria.fm-ny3l).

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

// A nil settings store is a supported state — cmd/aria-server logs
// "preferences will not persist" and carries on — and every other settings
// read in app.go is nil-guarded for it.
func TestNormalisationPreferenceWithoutAStore(t *testing.T) {
	a := &App{}
	if got := a.normalisationPreference(); got.Mode != librespot.NormalisationOff {
		t.Fatalf("no settings store: mode %d, want off", got.Mode)
	}
}

// The mapping being right is not the same as it arriving. This drives the REAL
// start path — the reconnect lifecycle, through production code — and reads
// what the player was actually handed.
//
// Deliberately not a test that calls StartWithToken itself: that witnesses the
// argument the test just passed, not the one app.go passes, and would stay
// green if the production call site handed over a zero Normalisation.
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
		if lrs.startCalls > 0 {
			if lrs.lastNorm.Mode != librespot.NormalisationAlbum {
				t.Fatalf("the session started with mode %d, want album (%d) — the preference did not reach the FFI call",
					lrs.lastNorm.Mode, librespot.NormalisationAlbum)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the session was never started, so nothing was proven")
}
