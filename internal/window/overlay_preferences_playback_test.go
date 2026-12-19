package window

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// aria.fm-0hrx.17: the Playback tab's Volume level and Mono audio, and its
// copy.

func openPlayback(t *testing.T) (*Shell, *ui.Tester, chan string) {
	t.Helper()
	s, tt, calls := openPrefs(t, 1280, 800)
	handled(s, tt, func() { s.prefs().tab = "playback" })
	settle(tt)
	called(calls)
	return s, tt, calls
}

// The tab's rows read as the approved frame wrote them, in American
// spelling, and say nothing of whose music service it is.
func TestPlaybackTabCopy(t *testing.T) {
	_, tt, _ := openPlayback(t)
	shot(t, tt, "prefs-playback")
	for _, want := range []string{
		"Autoplay similar songs",
		"When an album, playlist or queue runs out, playback goes on with songs like them.",
		"Volume normalization",
		"Evens out the loudness of different songs.",
		"Volume level",
		"Loud for a noisy room, Quiet for a still one. Normal is what most music is mastered for.",
		"Loud", "Normal", "Quiet",
		"Mono audio",
		"Plays the same sound in both ears.",
		"Equalizer",
		"Allow explicit content",
	} {
		if !tt.HasText(want) {
			t.Errorf("Playback lacks %q: %q", want, tt.Texts())
		}
	}
	service := strings.ToLower("Spot" + "ify")
	for _, text := range tt.Texts() {
		low := strings.ToLower(text)
		if strings.Contains(low, "normalis") || strings.Contains(low, service) {
			t.Errorf("on screen: %q", text)
		}
	}
}

// levelInk is how bright the label of a level reads, which dimming lowers.
func levelInk(t *testing.T, tt *ui.Tester, label string) int {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no %q: %q", label, tt.Texts())
	}
	return ink(tt, r)
}

func TestVolumeLevelWaitsOnNormalization(t *testing.T) {
	s, tt, calls := openPlayback(t)
	// Normalization is off in the fixture: the level is dimmed and deaf.
	if s.prefs().settings.Playback.Normalisation != "off" {
		t.Fatal("the fixture's normalization is not off")
	}
	dimmed := levelInk(t, tt, "Quiet")
	tap(t, tt, "Quiet")
	if got := called(calls); len(got) != 0 || s.prefs().settings.Playback.VolumeLevel != "" {
		t.Fatalf("pressed a level with normalization off: called %q, level %q", got, s.prefs().settings.Playback.VolumeLevel)
	}
	if sw, ok := tt.AccessByRole(ui.RoleButton, "Quiet"); ok && !sw.Disabled {
		t.Error("the dimmed level is not disabled to a screen reader")
	}
	clickToggle(t, tt, 1280, "Volume normalization")
	arrive(tt)
	if got := strings.Join(called(calls), " "); got != "set-normalisation:auto" {
		t.Fatalf("switching normalization on called %q", got)
	}
	if lit := levelInk(t, tt, "Quiet"); lit <= dimmed {
		t.Errorf("with normalization on, Quiet reads at %d, no brighter than dimmed (%d)", lit, dimmed)
	}
	// Normal is the choice until another is made.
	if got := volumeLevel(s.prefs().settings.Playback.VolumeLevel); got != "normal" {
		t.Errorf("the level starts at %q", got)
	}
	tap(t, tt, "Normal")
	if got := called(calls); len(got) != 0 {
		t.Errorf("pressing the level already chosen called %q", got)
	}
	for _, tc := range []struct{ label, level string }{{"Loud", "loud"}, {"Quiet", "quiet"}, {"Normal", "normal"}} {
		tap(t, tt, tc.label)
		if got := strings.Join(called(calls), " "); got != "set-volume-level:"+tc.level {
			t.Errorf("%s called %q", tc.label, got)
		}
		if got := s.b.(*fixture).settings.Playback.VolumeLevel; got != tc.level {
			t.Errorf("%s stored %q", tc.label, got)
		}
	}
	shot(t, tt, "prefs-playback-level")
	// A save that fails puts the choice back.
	s.b.(*fixture).failSet = true
	tap(t, tt, "Loud")
	if got := s.prefs().settings.Playback.VolumeLevel; got != "normal" || !tt.HasText("Couldn't save setting: nope") {
		t.Errorf("after a failed save the level is %q: %q", got, tt.Texts())
	}
}

func TestAStoredVolumeLevelNobodyKnowsShowsAsNormal(t *testing.T) {
	for raw, want := range map[string]string{"": "normal", "normal": "normal", "loud": "loud", "quiet": "quiet", "LOUD": "normal", "11": "normal"} {
		if got := volumeLevel(raw); got != want {
			t.Errorf("volumeLevel(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestMonoAudioSwitch(t *testing.T) {
	s, tt, calls := openPlayback(t)
	if s.prefs().settings.Audio.Mono {
		t.Fatal("mono starts on")
	}
	clickToggle(t, tt, 1280, "Mono audio")
	arrive(tt)
	if got := strings.Join(called(calls), " "); got != "set-mono:on" || !s.prefs().settings.Audio.Mono {
		t.Errorf("switching mono on called %q, shows %v", got, s.prefs().settings.Audio.Mono)
	}
	clickToggle(t, tt, 1280, "Mono audio")
	arrive(tt)
	if got := strings.Join(called(calls), " "); got != "set-mono:off" {
		t.Errorf("switching mono off called %q", got)
	}
	s.b.(*fixture).failSet = true
	clickToggle(t, tt, 1280, "Mono audio")
	arrive(tt)
	if s.prefs().settings.Audio.Mono || !tt.HasText("Couldn't save setting: nope") {
		t.Errorf("after a failed save mono shows %v: %q", s.prefs().settings.Audio.Mono, tt.Texts())
	}
}
