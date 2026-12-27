package app

import (
	"slices"
	"testing"
	"time"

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

func TestSoloistIsTurnedDownWhileItsAudioIsPlayedForIt(t *testing.T) {
	r := newSoloRig(t)
	s := r.signedIn("a")
	later := func() { r.clock.Add(time.Minute.Milliseconds()) }
	later()

	sent := func(what, want string) {
		t.Helper()
		soon(t, what, func() bool { return slices.Contains(r.solo.take(), want) })
	}
	is := func(what string, want int) {
		t.Helper()
		if v := r.a.GetLocalVolume(); v != want {
			t.Errorf("%s: the listener's volume is %d, want %d", what, v, want)
		}
	}
	says := func(v int) { s.Volume = v; r.a.onSoloist(r.solo, s) }

	r.a.noteSoloQuiet(true)
	sent("it is turned down", "volume 12")
	says(12)
	is("turned down", 40)

	later()
	says(65)
	is("set on a phone", 65)
	sent("it is turned down again", "volume 12")
	says(12)
	is("after that", 65)

	// Below that it goes along, and what it says of a volume it was given on
	// the way is not a phone's.
	set := func(v int) {
		if err := r.a.SetVolume(v); err != nil {
			t.Fatal(err)
		}
	}
	set(5)
	sent("it goes along", "volume 5")
	set(0)
	sent("it is silent", "volume 0")
	says(5)
	is("told late of the way there", 0)
	says(0)
	set(65)
	sent("it is back", "volume 12")
	says(12)
	is("back", 65)

	later()
	r.a.noteSoloQuiet(false)
	sent("it is turned up again", "volume 65")
	says(65)
	says(12)
	is("told late that it was down", 65)
	sent("it is not left there", "volume 65")
}
