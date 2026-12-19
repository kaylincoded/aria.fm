package window

import (
	"testing"
	"time"

	"aria.fm/pkg/types"
)

// The Web API's GET /me/player answers with the shuffle and repeat it had
// before a PUT for a second or two after it. The bar used to take every
// poll's word, so a click flipped back on the next poll and the listener
// clicked again from the stale state: turning shuffle off took about three
// clicks (aria.fm-1772). The choice stands until a poll agrees with it, or
// until modeAuthority has passed.

func pollWith(shuffle bool, repeat string) *types.PlaybackState {
	return &types.PlaybackState{Item: &fixtureSongs[0], IsPlaying: true, ShuffleState: shuffle, RepeatState: repeat}
}

func TestAShuffleClickOutlastsTheStalePolls(t *testing.T) {
	t0 := time.Unix(1_700_000_000, 0)
	var st nowPlaying
	st.apply(pollWith(true, "off"), t0)
	st.chooseShuffle(false, t0.Add(100*time.Millisecond))

	st.apply(pollWith(true, "off"), t0.Add(2*time.Second)) // the poll still says on
	if st.shuffle {
		t.Fatal("a poll from before the click turned shuffle back on")
	}
	st.apply(pollWith(false, "off"), t0.Add(4*time.Second)) // the poll caught up
	if st.shuffle {
		t.Fatal("shuffle on after the poll agreed it is off")
	}
	// Agreed: the hold is over, so a change made elsewhere (a phone) shows.
	st.apply(pollWith(true, "off"), t0.Add(6*time.Second))
	if !st.shuffle {
		t.Error("after the poll agreed, a later change from another device was ignored")
	}
}

func TestAShuffleClickNeverTakenGivesWayAfterTheWindow(t *testing.T) {
	t0 := time.Unix(1_700_000_000, 0)
	var st nowPlaying
	st.apply(pollWith(true, "off"), t0)
	st.chooseShuffle(false, t0)
	st.apply(pollWith(true, "off"), t0.Add(modeAuthority+time.Millisecond))
	if !st.shuffle {
		t.Error("the bar kept a choice the service never took, past the window")
	}
}

func TestARepeatClickOutlastsTheStalePolls(t *testing.T) {
	t0 := time.Unix(1_700_000_000, 0)
	var st nowPlaying
	st.apply(pollWith(false, "off"), t0)
	st.chooseRepeat("context", t0)
	st.apply(pollWith(false, "off"), t0.Add(2*time.Second))
	if st.repeat != "context" {
		t.Fatalf("a poll from before the click put repeat back to %q", st.repeat)
	}
	st.apply(pollWith(false, "context"), t0.Add(3*time.Second))
	st.apply(pollWith(false, "track"), t0.Add(4*time.Second))
	if st.repeat != "track" {
		t.Errorf("after the poll agreed, a later change elsewhere was ignored: %q", st.repeat)
	}
}

// Through the bar: three clicks leave shuffle where three clicks should,
// with a stale poll after each.
func TestShuffleClicksWithStalePollsBetween(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	settle(tt)
	start := s.st.shuffle
	for i := 0; i < 3; i++ {
		before := s.st.shuffle
		label := "Enable shuffle"
		if before {
			label = "Disable shuffle"
		}
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		// The poll hasn't caught up.
		s.update(func() { s.st.apply(pollWith(before, "off"), time.Now()) })
		settle(tt)
		if s.st.shuffle == before {
			t.Fatalf("click %d: a stale poll put shuffle back to %v", i+1, before)
		}
	}
	if s.st.shuffle == start {
		t.Error("three clicks left shuffle where it started")
	}
}
