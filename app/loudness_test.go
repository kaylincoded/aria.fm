package app

import (
	"testing"

	"aria.fm/internal/settings"
)

// aria.fm-0hrx.17: the volume level is the pregain normalization is handed,
// and mono audio reaches the output.

func TestVolumeLevelIsThePregainThePlayerIsHanded(t *testing.T) {
	a, player := liveApp(t)
	if err := a.SetNormalisation("auto"); err != nil {
		t.Fatal(err)
	}
	// Normal is the level a file from before the choice plays at: no
	// pregain, as before.
	if got := player.lastNormSet.PregainDB; got != 0 {
		t.Fatalf("with no level chosen the pregain is %v dB, want 0", got)
	}
	// Each level is its documented loudness target less the -14 the
	// player aims at with no pregain.
	for _, tc := range []struct {
		level         string
		target, wantD float64
	}{{"loud", -11, 3}, {"quiet", -19, -5}, {"normal", -14, 0}} {
		before := player.normSetCalls
		if err := a.SetVolumeLevel(tc.level); err != nil {
			t.Fatalf("SetVolumeLevel(%q): %v", tc.level, err)
		}
		if player.normSetCalls != before+1 || player.stopCalls != 0 {
			t.Errorf("%s: reached the player %d times and stopped it %d; want once, live", tc.level, player.normSetCalls-before, player.stopCalls)
		}
		if got := player.lastNormSet.PregainDB; got != tc.wantD || got != tc.target+14 {
			t.Errorf("%s: pregain %v dB, want %v (target %v dB LUFS)", tc.level, got, tc.wantD, tc.target)
		}
		if got := a.settings.Get().Playback.VolumeLevel; got != tc.level {
			t.Errorf("%s: stored %q", tc.level, got)
		}
		if mode := player.lastNormSet.Mode; mode == 0 {
			t.Errorf("%s: the level switched normalization off", tc.level)
		}
	}
	if err := a.SetVolumeLevel("deafening"); err == nil {
		t.Error("an unknown level was taken")
	}
	if got := a.settings.Get().Playback.VolumeLevel; got != "normal" {
		t.Errorf("the refused level changed the stored one to %q", got)
	}
}

// With normalization off there is nothing to apply the level to: it is
// kept for when normalization comes on, and playback is left alone.
func TestVolumeLevelWaitsForNormalization(t *testing.T) {
	a, player := liveApp(t)
	if err := a.SetVolumeLevel("loud"); err != nil {
		t.Fatal(err)
	}
	if player.normSetCalls != 0 || player.stopCalls != 0 {
		t.Errorf("with normalization off the level reached the player %d times and stopped it %d", player.normSetCalls, player.stopCalls)
	}
	if err := a.SetNormalisation("auto"); err != nil {
		t.Fatal(err)
	}
	if got := player.lastNormSet.PregainDB; got != pregainLoud {
		t.Errorf("normalization came on at %v dB, want the stored Loud (%v)", got, pregainLoud)
	}
	// It is a start argument too, so a later session carries it.
	if got := a.normalisationPreference().PregainDB; got != pregainLoud {
		t.Errorf("the next session would start at %v dB", got)
	}
}

func TestAStoredLevelNobodyKnowsIsNormal(t *testing.T) {
	for _, level := range []string{"", "normal", "LOUD", "louder"} {
		if got := pregainFor(level); got != pregainNormal {
			t.Errorf("pregainFor(%q) = %v, want normal", level, got)
		}
	}
	if pregainLoud <= pregainNormal || pregainQuiet >= pregainNormal {
		t.Errorf("Loud (%v) is not above Normal (%v) above Quiet (%v)", pregainLoud, pregainNormal, pregainQuiet)
	}
}

func TestMonoAudioIsStoredAndReachesTheOutput(t *testing.T) {
	a, _ := liveApp(t)
	var live []bool
	a.liveMono = func(on bool) { live = append(live, on) }
	if a.settings.Get().Audio.Mono || settings.Defaults().Audio.Mono {
		t.Fatal("mono is on for a listener who never asked")
	}
	if err := a.SetMonoAudio(true); err != nil {
		t.Fatal(err)
	}
	if err := a.SetMonoAudio(false); err != nil {
		t.Fatal(err)
	}
	if len(live) != 2 || !live[0] || live[1] {
		t.Errorf("the output was told %v, want on then off", live)
	}
	if a.settings.Get().Audio.Mono {
		t.Error("switched off, and stored on")
	}
	// With no output (no audio device) the choice is still kept.
	a.liveMono = nil
	if err := a.SetMonoAudio(true); err != nil || !a.settings.Get().Audio.Mono {
		t.Errorf("with no output: %v, stored %v", err, a.settings.Get().Audio.Mono)
	}
}
