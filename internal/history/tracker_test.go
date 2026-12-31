package history

import (
	"reflect"
	"testing"
)

// collect returns a tracker and the plays it has emitted so far.
func collect() (*Tracker, *[]Play) {
	var got []Play
	return NewTracker(func(p Play) { got = append(got, p) }), &got
}

const (
	refA = "track:a"
	refB = "track:b"
	// t0 is the wall clock of the first observation in most tests.
	t0 = int64(1_700_000_000_000)
)

// snap is a 200 s track observed progressMs into it, atMs after t0.
func snap(ref string, progressMs, atMs int64, playing bool) Snapshot {
	return Snapshot{
		Active: true, Provider: testProvider, TrackRef: ref, TrackName: "T",
		Artists:  []Artist{{Ref: "artist:a", Name: "A"}, {Ref: "artist:b", Name: "B"}},
		AlbumRef: "album:x", AlbumName: "X", DurationMs: 200_000,
		ContextRef: "playlist:p", ContextKind: "playlist",
		ProgressMs: progressMs, IsPlaying: playing, Shuffle: true, AtUnixMs: t0 + atMs,
	}
}

// playThrough observes ref from its start to its end, every 2 s, from atMs.
func playThrough(tr *Tracker, ref string, atMs int64) {
	for i := int64(0); i <= 200_000; i += 2000 {
		tr.Observe(snap(ref, i, atMs+i, true))
	}
}

func TestAFullListenIsTrackdoneAndNotSkipped(t *testing.T) {
	tr, got := collect()
	playThrough(tr, refA, 0)
	tr.Observe(snap(refB, 0, 202_000, true))
	if len(*got) != 1 {
		t.Fatalf("want 1 play, got %d", len(*got))
	}
	p := (*got)[0]
	want := Play{
		Source: SourceApp, Provider: testProvider, PlayedAtMs: t0, MsPlayed: 200_000,
		TrackRef: refA, TrackName: "T",
		Artists:  []Artist{{Ref: "artist:a", Name: "A"}, {Ref: "artist:b", Name: "B"}},
		AlbumRef: "album:x", AlbumName: "X", DurationMs: 200_000,
		ContextRef: "playlist:p", ContextKind: "playlist",
		ReasonStart: ReasonAppLoad, ReasonEnd: ReasonTrackDone,
		Shuffle: Known(true), Skipped: Known(false),
	}
	if !reflect.DeepEqual(p, want) {
		t.Errorf("play\n got: %+v\nwant: %+v", p, want)
	}
}

func TestAnEarlySkipIsFwdbtnAndSkipped(t *testing.T) {
	tr, got := collect()
	tr.Observe(snap(refA, 0, 0, true))
	tr.Observe(snap(refA, 4000, 4000, true))
	tr.Observe(snap(refA, 8000, 8000, true))
	tr.Observe(snap(refB, 0, 10_000, true))
	tr.Flush()
	if len(*got) != 2 {
		t.Fatalf("want 2 plays, got %d", len(*got))
	}
	a, b := (*got)[0], (*got)[1]
	if a.ReasonEnd != ReasonFwdBtn || !a.Skipped.Bool || a.MsPlayed != 8000 {
		t.Errorf("skipped track: end=%q skipped=%v ms=%d", a.ReasonEnd, a.Skipped.Bool, a.MsPlayed)
	}
	if b.ReasonStart != ReasonFwdBtn {
		t.Errorf("the track after a skip starts with %q, want fwdbtn", b.ReasonStart)
	}
}

func TestTheTrackAfterACompletedOneStartsWithTrackdone(t *testing.T) {
	tr, got := collect()
	playThrough(tr, refA, 0)
	tr.Observe(snap(refB, 0, 201_000, true))
	tr.Flush()
	if len(*got) != 2 || (*got)[1].ReasonStart != ReasonTrackDone {
		t.Fatalf("plays = %d, second reason_start = %q", len(*got), (*got)[len(*got)-1].ReasonStart)
	}
}

func TestPausedTimeIsNotCounted(t *testing.T) {
	tr, got := collect()
	tr.Observe(snap(refA, 0, 0, true))
	tr.Observe(snap(refA, 4000, 4000, true))
	tr.Observe(snap(refA, 4000, 6000, false))    // paused somewhere in these 2 s
	tr.Observe(snap(refA, 4000, 106_000, false)) // and for 100 s more
	tr.Observe(snap(refA, 4000, 108_000, true))  // resumed
	tr.Observe(snap(refA, 6000, 110_000, true))
	tr.Flush()
	if ms := (*got)[0].MsPlayed; ms != 6000 {
		t.Errorf("ms_played = %d, want 6000: 4 s before the pause and 2 s after", ms)
	}
}

func TestASleepIsNotListeningTime(t *testing.T) {
	tr, got := collect()
	tr.Observe(snap(refA, 0, 0, true))
	tr.Observe(snap(refA, 5000, 3_600_000, true)) // one observation an hour later
	tr.Flush()
	if ms := (*got)[0].MsPlayed; ms != maxTickMs {
		t.Errorf("ms_played = %d, want the %d cap", ms, maxTickMs)
	}
}

func TestStoppingEndsThePlayAndTheNextOneWasAskedFor(t *testing.T) {
	tr, got := collect()
	tr.Observe(snap(refA, 0, 0, true))
	tr.Observe(snap(refA, 40_000, 40_000, true))
	tr.Observe(Snapshot{AtUnixMs: t0 + 41_000})
	tr.Observe(Snapshot{AtUnixMs: t0 + 43_000}) // still stopped: nothing more to end
	tr.Observe(snap(refB, 0, 60_000, true))
	tr.Flush()
	if len(*got) != 2 {
		t.Fatalf("want 2 plays, got %d", len(*got))
	}
	if (*got)[0].ReasonEnd != ReasonEndPlay || !(*got)[0].Skipped.Bool {
		t.Errorf("stopped play: end=%q skipped=%v", (*got)[0].ReasonEnd, (*got)[0].Skipped.Bool)
	}
	if (*got)[1].ReasonStart != ReasonPlayBtn {
		t.Errorf("play after a stop starts with %q, want playbtn", (*got)[1].ReasonStart)
	}
}

// Stopping within the last seconds of a track is having heard it.
func TestStoppingAtTheEndIsStillAFullListen(t *testing.T) {
	tr, got := collect()
	playThrough(tr, refA, 0)
	tr.Observe(Snapshot{AtUnixMs: t0 + 201_000})
	if p := (*got)[0]; p.ReasonEnd != ReasonTrackDone || p.Skipped.Bool {
		t.Errorf("end=%q skipped=%v, want trackdone and not skipped", p.ReasonEnd, p.Skipped.Bool)
	}
}

func TestTheStartIsWhenTheStreamBeganNotWhenItWasFirstSeen(t *testing.T) {
	tr, got := collect()
	tr.Observe(snap(refA, 30_000, 100_000, true))
	tr.Flush()
	if at := (*got)[0].PlayedAtMs; at != t0+70_000 {
		t.Errorf("played_at = t0%+d ms, want t0+70000", at-t0)
	}
}

// Repeat-one, or playing a finished track again: each time through is a play.
func TestATrackPlayingAgainAfterItsEndIsASecondPlay(t *testing.T) {
	tr, got := collect()
	playThrough(tr, refA, 0)
	playThrough(tr, refA, 202_000)
	tr.Flush()
	if len(*got) != 2 {
		t.Fatalf("want 2 plays of the same track, got %d", len(*got))
	}
	first, second := (*got)[0], (*got)[1]
	if first.ReasonEnd != ReasonTrackDone || second.ReasonStart != ReasonTrackDone {
		t.Errorf("first end=%q, second start=%q", first.ReasonEnd, second.ReasonStart)
	}
	if second.PlayedAtMs != t0+202_000 || second.MsPlayed != 200_000 {
		t.Errorf("second play: at t0%+d, %d ms", second.PlayedAtMs-t0, second.MsPlayed)
	}
}

// Seeking back to the start of a track that has not played through is the
// same play continuing.
func TestSeekingBackToTheStartIsNotASecondPlay(t *testing.T) {
	tr, got := collect()
	for i := int64(0); i <= 60_000; i += 2000 {
		tr.Observe(snap(refA, i, i, true))
	}
	tr.Observe(snap(refA, 0, 62_000, true))
	tr.Observe(snap(refA, 2000, 64_000, true))
	tr.Flush()
	if len(*got) != 1 || (*got)[0].MsPlayed != 64_000 {
		t.Fatalf("plays = %d, ms = %d; want one play of 64000", len(*got), (*got)[0].MsPlayed)
	}
}

func TestMetadataThatArrivesLateIsKept(t *testing.T) {
	tr, got := collect()
	bare := Snapshot{Active: true, Provider: testProvider, TrackRef: refA, IsPlaying: true, AtUnixMs: t0}
	tr.Observe(bare)
	tr.Observe(snap(refA, 2000, 2000, true))
	tr.Flush()
	p := (*got)[0]
	if p.TrackName != "T" || len(p.Artists) != 2 || p.AlbumRef != "album:x" || p.DurationMs != 200_000 || p.ContextRef != "playlist:p" {
		t.Errorf("late metadata lost: %+v", p)
	}
}

// What the tracker emits must be storable as it is.
func TestTrackedPlaysGoStraightIntoTheStore(t *testing.T) {
	s := open(t)
	tr := NewTracker(func(p Play) {
		if ok, err := s.Record(p); err != nil || !ok {
			t.Errorf("Record: inserted=%v err=%v", ok, err)
		}
	})
	playThrough(tr, refA, 0)
	playThrough(tr, refB, 202_000)
	tr.Flush()
	if c, _ := s.Count(); c != 2 {
		t.Errorf("Count = %d, want 2", c)
	}
}

func TestADiscardedPlayIsNeverEmitted(t *testing.T) {
	tr, got := collect()
	tr.Observe(snap(refA, 0, 0, true))
	tr.Observe(snap(refA, 40_000, 40_000, true))
	tr.Discard()
	tr.Flush()
	tr.Observe(snap(refB, 0, 60_000, true))
	tr.Flush()
	if len(*got) != 1 || (*got)[0].TrackRef != refB {
		t.Fatalf("plays = %+v, want only the track after the discard", *got)
	}
}

func TestCurrentIsThePlayInProgress(t *testing.T) {
	tr, got := collect()
	if _, _, ok := tr.Current(); ok {
		t.Fatal("a tracker that has seen nothing has a play in progress")
	}
	tr.Observe(snap(refA, 4000, 0, true))
	tr.Observe(snap(refA, 6000, 2000, true))
	tr.Observe(snap(refA, 8000, 4000, false))
	p, playing, ok := tr.Current()
	if !ok || playing || p.TrackRef != refA || p.MsPlayed != 2000 || p.PlayedAtMs != t0-4000 || p.ReasonEnd != "" {
		t.Fatalf("Current() = %+v playing %v ok %v", p, playing, ok)
	}
	if len(*got) != 0 {
		t.Fatal("Current emitted a play")
	}
	tr.Observe(snap(refA, 8000, 6000, true))
	if _, playing, _ := tr.Current(); !playing {
		t.Fatal("resumed, Current says paused")
	}
	tr.Flush()
	if _, _, ok := tr.Current(); ok {
		t.Fatal("after Flush a play is still in progress")
	}
}
