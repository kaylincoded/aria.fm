package audio

import (
	"testing"
	"time"
)

// The first time the device runs dry is said at once; the times after it,
// within dryEvery, are said together in the next line, with the longest
// wait among them. A wait as long as nothing playing is not a skip.
func TestDryLogSaysAStretchOfSkipsOnce(t *testing.T) {
	var d dryLog
	t0 := time.Unix(1_700_000_000, 0)
	if due, n, w := d.note(t0, 30*time.Millisecond); !due || n != 1 || w != 30*time.Millisecond {
		t.Fatalf("first: due=%v times=%d longest=%v", due, n, w)
	}
	for i, waited := range []time.Duration{150 * time.Millisecond, 40 * time.Millisecond} {
		if due, _, _ := d.note(t0.Add(time.Duration(i+1)*time.Second), waited); due {
			t.Fatalf("skip %d within %v was said on its own", i+2, dryEvery)
		}
	}
	if due, _, _ := d.note(t0.Add(3*time.Second), time.Minute); due {
		t.Fatal("a minute's wait, nothing playing, was said as a skip")
	}
	due, n, w := d.note(t0.Add(dryEvery+time.Second), 20*time.Millisecond)
	if !due || n != 3 || w != 150*time.Millisecond {
		t.Errorf("after %v: due=%v times=%d longest=%v, want true, 3, 150ms", dryEvery, due, n, w)
	}
}
