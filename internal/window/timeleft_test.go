package window

import (
	"strings"
	"testing"
	"time"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

// barTime is the bar's readout as it is drawn: the elapsed time and its
// stroke, then what the button after it shows (its name comes between the
// two in the tester's texts). "" when the readout is not drawn.
func barTime(tt interface{ Texts() []string }) string {
	texts := tt.Texts()
	for i, text := range texts {
		if !strings.HasSuffix(text, " /") {
			continue
		}
		for _, end := range texts[i+1:] {
			if strings.HasPrefix(end, " ") {
				return text + end
			}
		}
	}
	return ""
}

// readoutEnds reports whether the readout's second half is the time left
// of a track durationMs long (left), or its duration. The test clock moves
// with the frames, so the elapsed half is read and not asserted.
func readoutEnds(readout string, durationMs int, left bool) bool {
	elapsed, end, ok := strings.Cut(readout, " / ")
	at, err := time.ParseDuration(strings.Replace(elapsed, ":", "m", 1) + "s")
	if !ok || err != nil {
		return false
	}
	if left {
		return end == fmtTimeLeft(int(at.Milliseconds()), durationMs)
	}
	return end == fmtTime(durationMs)
}

func TestFmtTimeLeft(t *testing.T) {
	for _, c := range []struct {
		ms, dur int
		want    string
	}{
		{151_000, 220_000, "−1:09"},
		{151_999, 220_000, "−1:09"}, // 2:31 beside it, and 2:31 + 1:09 is 3:40
		{0, 220_000, "−3:40"},
		{220_000, 220_000, "−0:00"},
		{230_000, 220_000, "−0:00"}, // a position past the end
		{0, 3_725_000, "−1:02:05"},
	} {
		if got := fmtTimeLeft(c.ms, c.dur); got != c.want {
			t.Errorf("fmtTimeLeft(%d, %d) = %q, want %q", c.ms, c.dur, got, c.want)
		}
	}
}

// Pressing the duration turns it into the time left, and pressing that
// turns it back (aria.fm-0hrx.18).
func TestPressingTheDurationShowsTheTimeLeft(t *testing.T) {
	_, tt, _ := newTestShell(t, 1280, 800, false)
	if got := barTime(tt); !readoutEnds(got, 220_000, false) {
		t.Fatalf("setup: the readout is %q", got)
	}
	queue, speaker, slider := found(t, tt, "Toggle queue"), found(t, tt, "Mute"), found(t, tt, "Volume")
	tap(t, tt, "Show time left")
	if got := barTime(tt); !readoutEnds(got, 220_000, true) {
		t.Errorf("the readout is %q, want the time left", got)
	}
	// Nothing beside it moves, and the button is still under the pointer.
	if found(t, tt, "Toggle queue") != queue || found(t, tt, "Mute") != speaker || found(t, tt, "Volume") != slider {
		t.Error("showing the time left moved the controls beside the readout")
	}
	tap(t, tt, "Show total time")
	if got := barTime(tt); !readoutEnds(got, 220_000, false) {
		t.Errorf("the readout is %q, want the duration back", got)
	}
}

// The time left counts down with the clock, and outlives the track: it is
// the window's for as long as it is open.
func TestTheTimeLeftCountsDownAndOutlivesTheTrack(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	tap(t, tt, "Show time left")
	was := barTime(tt)
	tt.Advance(3 * time.Second)
	settle(tt)
	if now := barTime(tt); now == was || !readoutEnds(now, 220_000, true) {
		t.Errorf("three seconds on, the readout went from %q to %q", was, now)
	}
	next := fixtureSongs[1]
	edit(s, tt, func() { s.st.apply(&types.PlaybackState{Item: &next, IsPlaying: false, ProgressMs: 1_000}, ttNow(tt)) })
	settle(tt)
	if got, want := barTime(tt), "0:01 / "+fmtTimeLeft(1_000, next.DurationMs); got != want {
		t.Errorf("on the next track the readout is %q, want %q", got, want)
	}
	edit(s, tt, func() { s.st.apply(nil, ttNow(tt)) })
	settle(tt)
	if !s.timeLeft {
		t.Error("the player going idle forgot that the readout counts down")
	}
}

// A position nothing vouches for has no time left to count from: the
// readout is the withheld one, with the duration and no button.
func TestAWithheldPositionShowsNoTimeLeft(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	tap(t, tt, "Show time left")
	edit(s, tt, func() {
		s.conn.reach = app.ReachStatePayload{State: app.ReachLost, LastOKUnixMs: ttNow(tt).UnixMilli() - 12_000}
	})
	settle(tt)
	if !shows(tt, unvouchedTime+" / 3:40") {
		t.Errorf("withheld, the texts are %q", tt.Texts())
	}
	if _, ok := tt.Find("Show total time"); ok {
		t.Error("the withheld readout still offers the duration")
	}
}

// A long track's time left is the widest the readout gets. The controls
// beside it stay where they are and inside the window.
func TestTheWidestReadoutMovesNothing(t *testing.T) {
	s, tt, _ := newTestShell(t, 1024, 800, false)
	long := fixtureSongs[0]
	long.DurationMs = 160 * 60_000
	edit(s, tt, func() {
		s.st.apply(&types.PlaybackState{Item: &long, IsPlaying: false, ProgressMs: 72 * 60_000}, ttNow(tt))
	})
	settle(tt)
	devices, queue, speaker, slider := found(t, tt, "Toggle devices"), found(t, tt, "Toggle queue"), found(t, tt, "Mute"), found(t, tt, "Volume")
	tap(t, tt, "Show time left")
	if got := barTime(tt); got != "1:12:00 / −1:28:00" {
		t.Fatalf("setup: the readout is %q", got)
	}
	if found(t, tt, "Toggle devices") != devices || found(t, tt, "Toggle queue") != queue || found(t, tt, "Mute") != speaker || found(t, tt, "Volume") != slider {
		t.Errorf("the widest readout moved the controls: devices %+v to %+v, queue %+v to %+v", devices, found(t, tt, "Toggle devices"), queue, found(t, tt, "Toggle queue"))
	}
	// The cell is no wider than what it holds needs (aria.fm-0hrx.27), and
	// the widest readout is still inside it.
	if r := found(t, tt, "Show total time"); r.X < 1024-16-barSideLG {
		t.Errorf("the readout at %+v starts outside the bar's right cell, from %d", r, 1024-16-barSideLG)
	}
	if r := found(t, tt, "Show total time"); r.X < found(t, tt, "Next").X+found(t, tt, "Next").W {
		t.Errorf("the readout at %+v runs into the transport", r)
	}
	if slider.X+slider.W > 1024 {
		t.Errorf("the slider at %+v leaves the window", slider)
	}
}

// From md to lg the cluster has no room for the readout, and below md the
// bar has no cluster: the More sheet has the line, and the button with it.
func TestTheReadoutBelowLg(t *testing.T) {
	_, tt, _ := newTestShell(t, 900, 800, false)
	if got := barTime(tt); got != "" {
		t.Errorf("at 900 the bar shows %q", got)
	}
	s, tt, _ := newTestShell(t, 600, 800, false)
	if got := barTime(tt); got != "" {
		t.Errorf("at 600, the sheet closed, the bar shows %q", got)
	}
	tap(t, tt, "More controls")
	if got := barTime(tt); !readoutEnds(got, 220_000, false) {
		t.Fatalf("the More sheet's readout is %q", got)
	}
	tap(t, tt, "Show time left")
	if got := barTime(tt); !readoutEnds(got, 220_000, true) || !s.moreOpen {
		t.Errorf("in the sheet the readout is %q, sheet open %v", got, s.moreOpen)
	}
	shot(t, tt, "more-sheet-time")
}
