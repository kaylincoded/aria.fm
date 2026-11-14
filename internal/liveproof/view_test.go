package liveproof

import (
	"strings"
	"testing"
)

// Ported from outage-view.test.mjs. One rule (aria.fm-tebo): a value older
// than the freshness window is not reported as current, under any name a
// caller could misread.

func pbFrame(t int64, playing bool, progress int64) Frame {
	return Frame{T: t, Event: "playback:state", D: FrameData{IsPlaying: &playing, ProgressMs: &progress}}
}

func TestViewPlayback(t *testing.T) {
	const now = 1_000_000
	// Real timestamps from a recorded outage: two frames, then a 152,006 ms
	// silence. Audio was playing, and nothing told the observer so.
	realOutage := []Frame{pbFrame(1789342677659, true, 388), pbFrame(1789342679526, true, 2386)}
	const realNext = 1789342831532

	cases := []struct {
		name                 string
		frames               []Frame
		at                   int64
		known, stale         bool
		playing              Opt
		lastKnown            Opt
		render, renderAbsent string
	}{
		{"the recorded 152s silence is never reported as playing", realOutage, realNext - 1000,
			false, true, None, Some(1), "UNKNOWN", "playing=true"},
		{"a fresh frame is reported normally", []Frame{pbFrame(now-1500, true, 42)}, now,
			true, false, Some(1), Some(1), "playing=true (1.5s ago)", ""},
		{"a fresh frame saying paused is paused, not withheld", []Frame{pbFrame(now-500, false, 0)}, now,
			true, false, Some(0), Some(0), "playing=false", ""},
		{"exactly at the window is still fresh", []Frame{pbFrame(now-StaleAfterMs, true, 0)}, now,
			true, false, Some(1), Some(1), "playing=true", ""},
		{"one millisecond past it is stale", []Frame{pbFrame(now-StaleAfterMs-1, true, 0)}, now,
			false, true, None, Some(1), "UNKNOWN", ""},
		{"the newest frame wins regardless of order", []Frame{pbFrame(now-500, false, 0), pbFrame(now-90_000, true, 0)}, now,
			true, false, Some(0), Some(0), "playing=false", ""},
		{"other topics do not stand in for playback:state", []Frame{
			{T: now - 100, Event: "reach:state", D: FrameData{State: "ok"}},
			{T: now - 200, Event: "queue:state"},
			pbFrame(now-120_000, true, 0)}, now,
			false, true, None, Some(1), "UNKNOWN", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := ViewPlayback(tc.frames, tc.at, StaleAfterMs)
			if v.Known != tc.known || v.Stale != tc.stale || v.IsPlaying != tc.playing || v.LastKnownIsPlaying != tc.lastKnown {
				t.Errorf("got %+v", v)
			}
			line := RenderPlayback(v)
			if !strings.Contains(line, tc.render) {
				t.Errorf("render %q, want %q in it", line, tc.render)
			}
			if tc.renderAbsent != "" && strings.Contains(line, tc.renderAbsent) {
				t.Errorf("the line still claimed playback: %q", line)
			}
		})
	}
	if v := ViewPlayback(realOutage, realNext-1000, StaleAfterMs); v.AgeMs.V <= 150_000 {
		t.Errorf("ageMs %d", v.AgeMs.V)
	}
}

// "Never heard anything" and "heard something long ago" are different
// failures: the first means the log or the run is wrong, the second that
// the backend went quiet.
func TestNeverHeardIsNotStale(t *testing.T) {
	none := ViewPlayback(nil, 1_000_000, StaleAfterMs)
	if none.IsPlaying.OK || none.Stale || none.AgeMs.OK || none.LastKnownIsPlaying.OK || !strings.Contains(none.Why, "never received") {
		t.Errorf("none: %+v", none)
	}
	stale := ViewPlayback([]Frame{pbFrame(1_000_000-60_000, true, 0)}, 1_000_000, StaleAfterMs)
	if !stale.Stale || RenderPlayback(stale) == RenderPlayback(none) {
		t.Errorf("stale and never-heard render alike: %q", RenderPlayback(stale))
	}
	if !strings.Contains(RenderPlayback(none), "never received") {
		t.Errorf("%q", RenderPlayback(none))
	}
}

// The 0.8.x socket stayed up through an outage and carried only
// heartbeats. Natively the window's sampler is what shows the app was up:
// a span of samples and no events is "told nothing"; a span of neither is
// nothing observed.
func TestToldNothing(t *testing.T) {
	const base = 1_000_000
	lg := &Log{Frames: []Frame{pbFrame(base, true, 0)}}
	for i := int64(1); i <= 25; i++ {
		lg.Samples = append(lg.Samples, Sample{T: base + 5000*i})
	}
	if !ToldNothing(lg, base+1, base+130_000) {
		t.Error("a window of samples and no events is told-nothing")
	}
	if ToldNothing(lg, base, base+130_000) {
		t.Error("a window with an event in it is not")
	}
	if ToldNothing(lg, base-50_000, base-1) {
		t.Error("an empty window is nothing observed, not told-nothing")
	}
	if got := TopicCounts(lg.Frames, base, base); got["playback:state"] != 1 || len(got) != 1 {
		t.Errorf("counts %v", got)
	}
}
