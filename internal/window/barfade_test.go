package window

import (
	"testing"
	"time"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

// NowPlayingBar holds lastPlayback beside lastTrack while the player layer
// fades out, so the button keeps its pause glyph and shuffle and repeat
// their accent until they are gone: `shownPlayback = playback?.item ?
// playback : lastPlayback.current` (aria.fm-i24e.19.47).
func TestBarFadesOutWearingItsState(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	edit(s, tt, func() {
		s.st.apply(&types.PlaybackState{Item: &fixtureSongs[3], IsPlaying: true, ProgressMs: 100_000, ShuffleState: true, RepeatState: "track"}, ttNow(tt))
	})
	settleMotion(tt)
	shot(t, tt, "fade-0-playing")
	pbEmitter(s).Emit(app.WireEvent("playback:state", &types.PlaybackState{}))
	landUpdate(<-testUpdates)
	tt.Frame()
	tt.Advance(40 * time.Millisecond)
	shot(t, tt, "fade-1-40ms-out")
	_, pause := tt.Find("Pause")
	_, resume := tt.Find("Resume")
	_, shuf := tt.Find("Disable shuffle")
	_, rep := tt.Find("Repeat track")
	if !pause || !shuf || !rep {
		t.Errorf("40ms into the fade the leaving bar dropped its state: Pause %v (Resume %v), shuffle on %v, repeat track %v", pause, resume, shuf, rep)
	}
	// What it wears is the bar's, not the player's: nothing is playing.
	if s.st.playing || s.st.shuffle || s.st.repeat != "" {
		t.Errorf("the blank state left the player playing %v, shuffle %v, repeat %q", s.st.playing, s.st.shuffle, s.st.repeat)
	}
}

// The next thing loaded wears its own state, not what the last one left.
func TestBarTakesTheNextPlaybacksState(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	e := pbEmitter(s)
	e.Emit(app.WireEvent("playback:state", &types.PlaybackState{Item: &fixtureSongs[3], IsPlaying: true, ShuffleState: true, RepeatState: "track"}))
	settle(tt)
	e.Emit(app.WireEvent("playback:state", &types.PlaybackState{}))
	settle(tt)
	settleMotion(tt)
	e.Emit(app.WireEvent("playback:state", &types.PlaybackState{Item: &fixtureSongs[0], IsPlaying: false, RepeatState: "off"}))
	settle(tt)
	settleMotion(tt)
	for _, want := range []string{"Resume", "Enable shuffle", "Repeat off"} {
		if _, ok := tt.Find(want); !ok {
			t.Errorf("the newly loaded bar has no %q", want)
		}
	}
}
