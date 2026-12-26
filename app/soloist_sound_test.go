package app

import (
	"testing"

	"aria.fm/internal/settings"
)

func TestSoloistIsStartedAgainForAnotherLoudnessOnly(t *testing.T) {
	r := newSoloRig(t)
	st, err := settings.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.a.settings = st
	stopped := make(chan struct{}, 9)
	run := func() {
		r.a.mu.Lock()
		r.a.soloLoud, r.a.soloAgain = r.a.soloLoudness(), func() { stopped <- struct{}{} }
		r.a.mu.Unlock()
	}
	run()
	for _, c := range []struct {
		do    func() error
		want  string
		again bool
	}{
		{func() error { return r.a.SetVolumeLevel("loud") }, "off", false}, // normalization is off
		{func() error { return r.a.SetNormalisation("auto") }, "loud", true},
		{func() error { return r.a.SetNormalisation("album") }, "loud", false},
		{func() error { return r.a.SetVolumeLevel("normal") }, "normal", true},
		{func() error { return r.a.SetVolumeLevel("quiet") }, "quiet", true},
		{func() error { return r.a.SetNormalisation("off") }, "off", true},
	} {
		if err := c.do(); err != nil {
			t.Fatal(err)
		}
		if got := r.a.soloLoudness(); got != c.want {
			t.Errorf("loudness %q, want %q", got, c.want)
		}
		r.a.mu.RLock()
		again := r.a.soloAgain == nil
		r.a.mu.RUnlock()
		if again != c.again {
			t.Errorf("for %q started again: %v, want %v", c.want, again, c.again)
		}
		if again {
			<-stopped
			run()
		}
	}
}

func TestTheSettingsAreWhatSoloistsAudioIsGiven(t *testing.T) {
	r := newSoloRig(t)
	st, err := settings.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.a.settings = st
	if err := r.a.SetEQ(false, "custom", []float64{5}); err != nil {
		t.Fatal(err)
	}
	if s := r.a.soloSound(); len(s.Gains) != 0 || s.Mono {
		t.Errorf("with the equalizer off: %+v", s)
	}
	_ = r.a.SetEQ(true, "custom", []float64{5})
	_ = r.a.SetMonoAudio(true)
	if s := r.a.soloSound(); len(s.Gains) == 0 || s.Gains[0] != 5 || !s.Mono {
		t.Errorf("with both on: %+v", s)
	}
}
