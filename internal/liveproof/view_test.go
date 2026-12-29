package liveproof

import (
	"testing"
)

// Ported from outage-view.test.mjs. One rule (aria.fm-tebo): a value older
// than the freshness window is not reported as current, under any name a
// caller could misread.

func pbFrame(t int64, playing bool, progress int64) Frame {
	return Frame{T: t, Event: "playback:state", D: FrameData{IsPlaying: &playing, ProgressMs: &progress}}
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
