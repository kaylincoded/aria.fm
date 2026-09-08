package playlog

import "testing"

// collect drives the tracker and returns the plays it emits.
func collect() (*Tracker, *[]Play) {
	var got []Play
	tr := New(func(p Play) { got = append(got, p) })
	return tr, &got
}

const (
	uriA = "spotify:track:aaaaaaaaaaaaaaaaaaaaaa"
	uriB = "spotify:track:bbbbbbbbbbbbbbbbbbbbbb"
)

func snap(uri string, progressMs, atMs int64, playing bool) Snapshot {
	return Snapshot{
		Active: uri != "", TrackURI: uri, TrackName: "T", ArtistName: "Ar",
		AlbumName: "Al", DurationMs: 200_000, ProgressMs: progressMs,
		IsPlaying: playing, AtUnixMs: atMs,
	}
}

func TestFullListenIsTrackdoneNotSkipped(t *testing.T) {
	tr, got := collect()
	// Play a 200s track from 0 to end over wall time, then a different track.
	for i := int64(0); i <= 200; i += 2 {
		tr.Observe(snap(uriA, i*1000, i*1000, true))
	}
	tr.Observe(snap(uriB, 0, 202_000, true)) // track change finalizes A
	if len(*got) != 1 {
		t.Fatalf("want 1 play, got %d", len(*got))
	}
	p := (*got)[0]
	if p.ReasonEnd != ReasonTrackDone {
		t.Errorf("reason_end = %q, want trackdone", p.ReasonEnd)
	}
	if p.Skipped {
		t.Error("full listen marked skipped")
	}
	if p.ReasonStart != ReasonAppLoad {
		t.Errorf("first track reason_start = %q, want appload", p.ReasonStart)
	}
	if p.MsPlayed < 190_000 {
		t.Errorf("ms_played = %d, want ~200000", p.MsPlayed)
	}
}

func TestEarlySkipIsFwdbtnAndSkipped(t *testing.T) {
	tr, got := collect()
	// Play 10s of A then jump to B.
	tr.Observe(snap(uriA, 0, 0, true))
	tr.Observe(snap(uriA, 4000, 4000, true))
	tr.Observe(snap(uriA, 8000, 8000, true))
	tr.Observe(snap(uriB, 0, 10_000, true))
	if len(*got) != 1 {
		t.Fatalf("want 1 play, got %d", len(*got))
	}
	p := (*got)[0]
	if p.ReasonEnd != ReasonFwdBtn {
		t.Errorf("reason_end = %q, want fwdbtn", p.ReasonEnd)
	}
	if !p.Skipped {
		t.Error("early skip not marked skipped")
	}
}

func TestNextStartReasonAfterTrackdone(t *testing.T) {
	tr, got := collect()
	for i := int64(0); i <= 200; i += 4 {
		tr.Observe(snap(uriA, i*1000, i*1000, true))
	}
	tr.Observe(snap(uriB, 0, 201_000, true)) // A trackdone
	tr.Observe(snap(uriB, 200_000, 401_000, true))
	tr.Flush() // B finalizes
	if len(*got) != 2 {
		t.Fatalf("want 2 plays, got %d", len(*got))
	}
	if (*got)[1].ReasonStart != ReasonTrackDone {
		t.Errorf("track after a completed one: reason_start = %q, want trackdone", (*got)[1].ReasonStart)
	}
}

func TestPausedTimeNotCounted(t *testing.T) {
	tr, got := collect()
	tr.Observe(snap(uriA, 0, 0, true))
	tr.Observe(snap(uriA, 10_000, 10_000, true)) // +10s playing
	// Paused for 100s (progress frozen, not playing).
	tr.Observe(snap(uriA, 10_000, 60_000, false))
	tr.Observe(snap(uriA, 10_000, 110_000, false))
	tr.Flush()
	if len(*got) != 1 {
		t.Fatalf("want 1 play, got %d", len(*got))
	}
	if ms := (*got)[0].MsPlayed; ms > 15_000 {
		t.Errorf("ms_played = %d, paused time should not count (want ~10000)", ms)
	}
}

func TestSuspendGapIsCapped(t *testing.T) {
	tr, got := collect()
	tr.Observe(snap(uriA, 0, 0, true))
	// A single huge gap (laptop slept) while "playing": must be capped.
	tr.Observe(snap(uriA, 5000, 3_600_000, true))
	tr.Flush()
	if ms := (*got)[0].MsPlayed; ms > maxTickMs {
		t.Errorf("ms_played = %d, suspend gap not capped to %d", ms, maxTickMs)
	}
}

func TestBlankFinalizesAsEndplay(t *testing.T) {
	tr, got := collect()
	tr.Observe(snap(uriA, 0, 0, true))
	tr.Observe(snap(uriA, 40_000, 40_000, true))
	tr.Observe(Snapshot{Active: false, AtUnixMs: 41_000}) // stop
	if len(*got) != 1 {
		t.Fatalf("want 1 play, got %d", len(*got))
	}
	if (*got)[0].ReasonEnd != ReasonEndPlay {
		t.Errorf("reason_end = %q, want endplay", (*got)[0].ReasonEnd)
	}
}

func TestPlayedAtAnchorsToTrackStart(t *testing.T) {
	tr, got := collect()
	// First observation is already 30s into the track at wall time 100000ms.
	tr.Observe(snap(uriA, 30_000, 100_000, true))
	tr.Flush()
	// played_at should back out the 30s: (100000-30000)/1000 = 70s.
	if pa := (*got)[0].PlayedAtUnix; pa != 70 {
		t.Errorf("played_at = %d, want 70 (track start, not observation time)", pa)
	}
}
