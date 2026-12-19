package window

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// useGlobalShortcuts: `if (e.repeat) break;` — one toggle per press of
// Space, however long it is held (aria.fm-i24e.19.17).

// A held key as GTK delivers it: key-press events with no release between
// them, which is what KeyDown sends.
func TestHeldSpaceTogglesOnce(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	drain(calls)
	was := s.st.playing
	flips, last := 0, was
	for i := 0; i < 6; i++ {
		tt.KeyPress(0, ui.KeySpace)
		tt.Frame()
		if s.st.playing != last {
			flips++
			last = s.st.playing
		}
	}
	tt.KeyRelease(0, ui.KeySpace)
	settle(tt)
	got := pbQuiet(calls)
	if flips != 1 {
		t.Errorf("a held Space toggled playback %d times, want 1 (calls %q)", flips, got)
	}
	if len(got) != 1 || got[0] != "pause" {
		t.Errorf("a held Space called %q, want one pause", got)
	}
}

// The same at a keyboard's own pace: the first repeat after the repeat
// delay, then one every repeat interval, for two seconds.
func TestHeldSpaceAtAKeyboardsRepeatRate(t *testing.T) {
	for _, kb := range []struct {
		name            string
		delay, interval time.Duration
	}{
		{"600ms then 25 a second", 600 * time.Millisecond, 40 * time.Millisecond},
		{"250ms then 40 a second", 250 * time.Millisecond, 25 * time.Millisecond},
		{"375ms then 11 a second", 375 * time.Millisecond, 90 * time.Millisecond},
	} {
		s, tt, calls := newTestShell(t, 1280, 800, false)
		drain(calls)
		flips, last := 0, s.st.playing
		count := func() {
			if s.st.playing != last {
				flips++
				last = s.st.playing
			}
		}
		// Each press is a step of 16ms in 1.0's tester, and advance the
		// rest of the gap, so the presses come at the keyboard's pace.
		const step = 16 * time.Millisecond
		tt.KeyPress(0, ui.KeySpace)
		count()
		advance(tt, kb.delay-step)
		count()
		for at := kb.delay; at < 2*time.Second; at += kb.interval {
			tt.KeyPress(0, ui.KeySpace)
			count()
			advance(tt, kb.interval-step)
			count()
		}
		tt.KeyRelease(0, ui.KeySpace)
		tt.Advance(time.Second)
		settle(tt)
		count()
		got := pbQuiet(calls)
		if flips != 1 || len(got) != 1 || got[0] != "pause" {
			t.Errorf("%s: Space held for 2s toggled playback %d times and called %q; want once, one pause", kb.name, flips, got)
		}
	}
}

// Two presses are two toggles: the second, coming soon enough after the
// first that it could be a held key's first repeat, waits out the repeat
// interval and then lands.
func TestSpacePressedTwiceTogglesTwice(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	drain(calls)
	tt.Key(0, ui.KeySpace)
	settle(tt)
	if s.st.playing {
		t.Fatal("Space didn't pause")
	}
	tt.Advance(400 * time.Millisecond)
	tt.Key(0, ui.KeySpace)
	tt.Advance(spaceRepeatGap + 10*time.Millisecond)
	settle(tt)
	if !s.st.playing {
		t.Errorf("a second press 400ms after the first didn't resume")
	}
	if got := pbQuiet(calls); len(got) != 2 || got[0] != "pause" || got[1] != "play" {
		t.Errorf("two presses called %q, want pause then play", got)
	}
	// Long after, a press is nobody's repeat and toggles at once.
	tt.Advance(spaceRepeatDelay + time.Second)
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if s.st.playing {
		t.Errorf("a press long after the last one waited")
	}
}

// The rule itself, press by press.
func TestSpaceLatch(t *testing.T) {
	t0 := time.Unix(1000, 0)
	at := func(ms int) time.Time { return t0.Add(time.Duration(ms) * time.Millisecond) }
	var l spaceLatch
	if !l.press(at(0)) {
		t.Fatal("the first press didn't toggle")
	}
	// A held key: the first repeat is held back, the second says what it
	// was, and neither it nor the rest toggle.
	if l.press(at(500)) {
		t.Error("a press 500ms after another toggled at once")
	}
	if l.wait(at(500)) != spaceRepeatGap {
		t.Errorf("the held-back press waits %v, want %v", l.wait(at(500)), spaceRepeatGap)
	}
	if l.press(at(533)) || l.press(at(566)) {
		t.Error("a repeat toggled")
	}
	if l.due(at(700)) || l.wait(at(700)) != 0 {
		t.Error("the first repeat toggled after the repeats that followed it")
	}
	// Let go and pressed again: held back, then it toggles, once.
	if l.press(at(1500)) {
		t.Error("a press 934ms after a repeat toggled at once")
	}
	if l.due(at(1500 + 100)) {
		t.Error("the held-back press toggled before its wait was over")
	}
	if !l.due(at(1500 + 120)) {
		t.Error("the held-back press never toggled")
	}
	if l.due(at(1500 + 130)) {
		t.Error("the held-back press toggled twice")
	}
	if !l.press(at(1620 + 2001)) {
		t.Error("a press after the longest repeat delay waited")
	}
}
