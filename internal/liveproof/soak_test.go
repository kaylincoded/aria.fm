package liveproof

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

// Ported from soak-analyze.test.mjs: every check gets a test that breaks a
// clean synthetic run in the way that check exists to catch, and asserts
// it goes red. The green baseline is a full 65-minute run, because several
// checks are about duration and coverage and would be vacuous on a toy.

const (
	sT0    = int64(1789800000000)
	minute = int64(60000)
)

var soakTracks = []string{"Cutting Thru The Country", "Cheerleader", "Coyote", "Kiss Me Hard", "Wild Front"}

const trackMs = int64(3.5 * 60000)

func soakTrackAt(t int64) string   { return soakTracks[((t-sT0)/trackMs)%int64(len(soakTracks))] }
func soakProgressAt(t int64) int64 { return (t - sT0) % trackMs }

func bp(b bool) *bool   { return &b }
func ip(n int64) *int64 { return &n }
func playing(t int64, name string, progress int64, is bool) Frame {
	return Frame{T: t, Event: "playback:state", D: FrameData{IsPlaying: bp(is), ProgressMs: ip(progress),
		Item: &Item{Name: name, URI: "track:" + strings.ReplaceAll(name, " ", "")}}}
}

func goodRun(minutes int64) SoakRun {
	start, end := sT0, sT0+minutes*minute
	b := SoakRun{StartedAt: start, EndedAt: end, Phases: []Phase{{Name: "soak", From: start, To: end}}, RequiredMinutes: 60}
	for t := start; t <= end; t += 2000 {
		b.Frames = append(b.Frames, playing(t, soakTrackAt(t), soakProgressAt(t), true))
	}
	// One end-of-track at each natural boundary, as a build that swallows
	// nothing sends.
	for t := start + trackMs; t < end; t += trackMs {
		b.Frames = append(b.Frames, Frame{T: t, Event: "player:end-of-track"})
	}
	for t := start; t <= end; t += 500 {
		b.Samples = append(b.Samples, Sample{T: t, UI: UI{Frame: t - t%1000, Title: soakTrackAt(t), Play: "Pause"}})
	}
	for t := start; t <= end; t += 100 {
		b.RMS = append(b.RMS, RMS{T: t, DB: -26 + math.Sin(float64(t)/5000)*3})
	}
	return b
}

// mapRMS silences (or otherwise changes) the windows in [from, to).
func silence(b *SoakRun, from, to int64) {
	for i, r := range b.RMS {
		if r.T >= from && r.T < to {
			b.RMS[i].DB = math.Inf(-1)
		}
	}
}

func setPlaying(b *SoakRun, from, to int64, is bool) {
	for i, f := range b.Frames {
		if f.Event == "playback:state" && f.T >= from && f.T < to {
			b.Frames[i].D.IsPlaying = bp(is)
		}
	}
}

func dropFrames(b *SoakRun, event string, from, to int64) {
	var out []Frame
	for _, f := range b.Frames {
		if !(f.Event == event && f.T > from && f.T < to) {
			out = append(out, f)
		}
	}
	b.Frames = out
}

func TestSoakGreen(t *testing.T) {
	v := AnalyzeSoak(goodRun(65))
	for _, c := range v.Checks {
		if c.Status != Pass && c.ID != "C6-recovery" {
			t.Errorf("a clean run must be clean: %s %s: %s", c.ID, c.Status, c.Detail)
		}
	}
	if v.Verdict != Pass || v.AssertedMinutes < 60 {
		t.Errorf("verdict %s asserted %.2f", v.Verdict, v.AssertedMinutes)
	}
	// A clean soak does not prove recovery.
	if v.Check("C6-recovery").Status != NotExercised {
		t.Errorf("C6 %s", v.Check("C6-recovery").Status)
	}
	if v.TrackChanges < 15 || v.EndOfTrackCount < 15 {
		t.Errorf("ledger: %d changes, %d end-of-track", v.TrackChanges, v.EndOfTrackCount)
	}
}

func TestSoakRed(t *testing.T) {
	type expect map[string]string
	cases := []struct {
		name    string
		mutate  func(b *SoakRun)
		want    expect
		verdict string
		detail  map[string]string
	}{
		{"I0: a recorder that dies at minute three cannot read as a quiet app", func(b *SoakRun) {
			var keep []RMS
			for _, r := range b.RMS {
				if r.T < sT0+3*minute {
					keep = append(keep, r)
				}
			}
			b.RMS = keep
		}, expect{"I0-audio": Fail, "C2-silent-while-playing": Inconclusive}, Fail, nil},
		{"I0: a mid-run hole in the PCM record is UNKNOWN, not silence", func(b *SoakRun) {
			var keep []RMS
			for _, r := range b.RMS {
				if !(r.T > sT0+20*minute && r.T < sT0+25*minute) {
					keep = append(keep, r)
				}
			}
			b.RMS = keep
		}, expect{"I0-audio": Fail, "C2-silent-while-playing": Inconclusive}, Fail, map[string]string{"I0-audio": "UNKNOWN, not silent"}},
		{"I1: no ui lines at all means the rig log was never wired up", func(b *SoakRun) { b.Samples = nil },
			expect{"I1-rig-log": Fail}, Fail, map[string]string{"I1-rig-log": "not wired up"}},
		{"I1: a sampler that stops mid-run is a gap, not a quiet hour", func(b *SoakRun) {
			var keep []Sample
			for _, s := range b.Samples {
				if !(s.T > sT0+30*minute && s.T < sT0+31*minute) {
					keep = append(keep, s)
				}
			}
			b.Samples = keep
		}, expect{"I1-rig-log": Fail}, Fail, nil},
		{"I2: a window that stops drawing while it plays is a hung UI", func(b *SoakRun) {
			for i, s := range b.Samples {
				if s.T > sT0+30*minute && s.T < sT0+32*minute {
					b.Samples[i].Frame = sT0 + 30*minute
				}
			}
		}, expect{"I2-frames": Fail, "C2-silent-while-playing": Inconclusive}, Fail, map[string]string{"I2-frames": "the UI hung"}},
		{"C1: fifty-nine minutes does not satisfy sixty", nil, expect{"C1-duration": Fail}, Fail, nil},
		{"C1: an hour of wall clock with the backend paused half of it is not an hour of playback", func(b *SoakRun) {
			setPlaying(b, sT0+10*minute+1, sT0+50*minute, false)
		}, expect{"C1-duration": Fail}, Fail, nil},
		{"C2: THE BUG — silent at minute forty while still claiming to play", func(b *SoakRun) {
			silence(b, sT0+40*minute, math.MaxInt64)
		}, expect{"C2-silent-while-playing": Fail, "C5-end-state": Fail}, Fail, nil},
		{"C3: a frozen progress counter with is_playing true is a stall", func(b *SoakRun) {
			from := sT0 + 20*minute
			for i, f := range b.Frames {
				if f.Event == "playback:state" && f.T >= from && f.T < from+60000 {
					b.Frames[i].D.ProgressMs = ip(12345)
					b.Frames[i].D.Item = &Item{Name: "Coyote", URI: "track:Coyote"}
				}
			}
		}, expect{"C3-progress": Fail}, Fail, nil},
		{"C3b: a backend that stops describing itself is a gap, not a pass", func(b *SoakRun) {
			dropFrames(b, "playback:state", sT0+15*minute, sT0+17*minute)
		}, expect{"C3b-state-liveness": Fail}, Fail, nil},
		{"C4: a bar frozen on a track the backend has moved off", func(b *SoakRun) {
			from := sT0 + 25*minute
			for i, s := range b.Samples {
				if s.T >= from && s.T < from+60000 {
					b.Samples[i].Title = "Some Other Song"
				}
			}
		}, expect{"C4-ui-truth": Fail}, Fail, nil},
		{"C4: a bar showing the play glyph while the backend plays", func(b *SoakRun) {
			from := sT0 + 25*minute
			for i, s := range b.Samples {
				if s.T >= from && s.T < from+60000 {
					b.Samples[i].Play = "Resume"
				}
			}
		}, expect{"C4-ui-truth": Fail}, Fail, nil},
		{"C5: a run that ends paused has not shown audio was still emitted", func(b *SoakRun) {
			from := b.EndedAt - 20000
			setPlaying(b, from, math.MaxInt64, false)
			for i, s := range b.Samples {
				if s.T >= from {
					b.Samples[i].Play = "Resume"
				}
			}
			silence(b, from, math.MaxInt64)
		}, expect{"C5-end-state": Fail}, Fail, nil},
		{"C2b: playback pausing itself mid-soak is an unrequested halt, which C2 is blind to", func(b *SoakRun) {
			from := sT0 + 45*minute
			setPlaying(b, from, math.MaxInt64, false)
			for i, s := range b.Samples {
				if s.T >= from {
					b.Samples[i].Play = "Resume"
				}
			}
			silence(b, from, math.MaxInt64)
		}, expect{"C2-silent-while-playing": Pass, "C2b-unrequested-halt": Fail, "C6-recovery": Fail}, Fail, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := goodRun(65)
			if tc.mutate == nil {
				b = goodRun(59)
			} else {
				tc.mutate(&b)
			}
			v := AnalyzeSoak(b)
			for id, want := range tc.want {
				if got := v.Check(id).Status; got != want {
					t.Errorf("%s = %s, want %s (%s)", id, got, want, v.Check(id).Detail)
				}
			}
			if v.Verdict != tc.verdict {
				t.Errorf("verdict %s, want %s", v.Verdict, tc.verdict)
			}
			for id, sub := range tc.detail {
				if !strings.Contains(v.Check(id).Detail, sub) {
					t.Errorf("%s detail %q lacks %q", id, v.Check(id).Detail, sub)
				}
			}
		})
	}
}

func TestSoakTheBugRunsToTheEnd(t *testing.T) {
	b := goodRun(65)
	silence(&b, sT0+40*minute, math.MaxInt64)
	inc := AnalyzeSoak(b).Check("C2-silent-while-playing").Incidents
	if len(inc) != 1 || inc[0].To-inc[0].From < 20*minute {
		t.Errorf("incidents %+v", inc)
	}
}

func TestSoakAThreeSecondDropoutCountsAndAHalfSecondGapDoesNot(t *testing.T) {
	gap := sT0 + 30*minute
	short := goodRun(65)
	silence(&short, gap, gap+500)
	if st := AnalyzeSoak(short).Check("C2-silent-while-playing").Status; st != Pass {
		t.Errorf("a 500ms fade between tracks is %s", st)
	}
	real := goodRun(65)
	silence(&real, gap, gap+4000)
	if st := AnalyzeSoak(real).Check("C2-silent-while-playing").Status; st != Fail {
		t.Errorf("four seconds of digital silence mid-track is %s", st)
	}
}

// The transition split: a stop that BEGINS at a track boundary and never
// ends is aria.fm-2ve's canonical shape, and must still fail.
func TestSoakTransitionSplit(t *testing.T) {
	eot := sT0 + 11*trackMs // a boundary the fixture emits

	b := goodRun(65)
	silence(&b, eot-5000+1, eot+1) // the event lands at the END of the gap
	c := AnalyzeSoak(b).Check("C2-silent-while-playing")
	if c.Status != Pass || len(c.Transitions) != 1 || len(c.Incidents) != 0 || !strings.Contains(c.Detail, "sat on a track boundary") {
		t.Errorf("a 5s gap ended by end-of-track: %s %+v", c.Status, c)
	}

	// The control: the same gap with nothing at its end still fails.
	b = goodRun(65)
	mid := eot + 60000
	silence(&b, mid, mid+5000)
	if c = AnalyzeSoak(b).Check("C2-silent-while-playing"); c.Status != Fail || len(c.Transitions) != 0 {
		t.Errorf("the same gap mid-track: %s", c.Status)
	}

	// A stop that begins at the boundary and never ends is not excused.
	b = goodRun(65)
	silence(&b, eot-300, math.MaxInt64)
	v := AnalyzeSoak(b)
	if c = v.Check("C2-silent-while-playing"); c.Status != Fail || len(c.Transitions) != 0 {
		t.Errorf("a gap longer than the grace became a transition: %s %d", c.Status, len(c.Transitions))
	}
	if v.Check("C6-recovery").Status != Fail || v.Check("C5-end-state").Status != Fail {
		t.Errorf("C6 %s C5 %s", v.Check("C6-recovery").Status, v.Check("C5-end-state").Status)
	}

	// Inside the grace, the event has to END the silence: one at its start
	// is the track that ended before the next one never came.
	b = goodRun(65)
	silence(&b, eot, eot+6000)
	if c = AnalyzeSoak(b).Check("C2-silent-while-playing"); c.Status != Fail || len(c.Transitions) != 0 {
		t.Errorf("a 6s gap that only begins at a boundary: %s, %d transitions", c.Status, len(c.Transitions))
	}

	// The grace bound is a duration, not just a position.
	b = goodRun(65)
	over := int64(TransitionGraceMs + 1000)
	silence(&b, eot-over+1, eot+1)
	if st := AnalyzeSoak(b).Check("C2-silent-while-playing").Status; st != Fail {
		t.Errorf("a gap just over the grace on a boundary: %s", st)
	}
}

// The other half of aria.fm-0fdd's reasoning about stale state
// (aria.fm-tebo): a bar echoing a backend that went quiet is not scored as
// agreement, and the unvouched seconds are not counted.
func TestSoakAQuietBackendIsNotAgreement(t *testing.T) {
	b := goodRun(65)
	from := sT0 + 35*minute
	dropFrames(&b, "playback:state", from, from+152000)
	v := AnalyzeSoak(b)
	if v.Check("C3b-state-liveness").Status != Fail {
		t.Error("liveness passed")
	}
	if clean := AnalyzeSoak(goodRun(65)).AssertedMinutes; clean-v.AssertedMinutes <= 2.3 {
		t.Errorf("stale span still counted: clean %.2f vs %.2f", clean, v.AssertedMinutes)
	}
}

func TestSoakARunWhoseLastFrameIsStaleEndsOnAnUnvouchableReading(t *testing.T) {
	b := goodRun(65)
	dropFrames(&b, "playback:state", b.EndedAt-120000, math.MaxInt64)
	c := AnalyzeSoak(b).Check("C5-end-state")
	if c.Status == Pass || !strings.Contains(c.Detail, "STALE or absent") {
		t.Errorf("%s %s", c.Status, c.Detail)
	}
}

// A ten-minute outage window contains natural end-of-track events;
// counting them as "the stop surfaced" would score a silent swallow as
// recovery.
func TestSoakEndOfTrackDoesNotRescueASwallowedStop(t *testing.T) {
	b := goodRun(65)
	from := sT0 + 11*trackMs
	silence(&b, from, from+10*minute)
	c := AnalyzeSoak(b).Check("C6-recovery")
	if len(c.Details) == 0 || c.Details[0].EndOfTrackNearby == 0 {
		t.Fatalf("the fixture must contain the distractor: %+v", c.Details)
	}
	if len(c.Details[0].SurfacedEvents) != 0 || c.Status != Fail || !strings.Contains(c.Detail, "NO stop event at all — the swallow, observed") {
		t.Errorf("%s %s", c.Status, c.Detail)
	}
}

func TestSoakAStopThatSurfacedReadsAsRecovery(t *testing.T) {
	b := goodRun(65)
	from := sT0 + 40*minute
	silence(&b, from, from+20000)
	b.Frames = append(b.Frames, Frame{T: from + 100, Event: "player:stopped"})
	c := AnalyzeSoak(b).Check("C6-recovery")
	if c.Status != Pass || c.Details[0].SurfacedEvents[0] != "player:stopped" || !c.Details[0].AudioReturnedWithin60s {
		t.Errorf("%s %+v", c.Status, c.Details)
	}
}

func TestUnrequestedHaltsSeesABlankedSnapshot(t *testing.T) {
	h := UnrequestedHalts([]Frame{playing(0, "A", 1, true), playing(1000, "A", 1000, true),
		{T: 2000, Event: "playback:state", D: FrameData{IsPlaying: bp(false)}}}, Span{0, 10000})
	if len(h) != 1 || h[0].Kind != "blanked" {
		t.Errorf("%+v", h)
	}
}

func TestSpanAlgebra(t *testing.T) {
	eq := func(name string, got, want []Span) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	eq("merge", MergeSpans([]Span{{0, 10}, {5, 20}, {40, 50}}), []Span{{0, 20}, {40, 50}})
	eq("merge empty", MergeSpans([]Span{{5, 5}}), nil)
	eq("intersect", IntersectSpans([]Span{{0, 100}}, []Span{{50, 150}}), []Span{{50, 100}})
	eq("subtract", SubtractSpans([]Span{{0, 100}}, []Span{{40, 60}}), []Span{{0, 40}, {60, 100}})
	if SpanMs([]Span{{0, 100}, {90, 200}}) != 200 {
		t.Error("SpanMs")
	}
}

func TestSilentSpansTreatInfAndQuietAlikeAndNaNAsNotAudible(t *testing.T) {
	rms := []RMS{{0, -20}, {100, math.Inf(-1)}, {200, -95}, {300, math.NaN()}, {400, -20}}
	if got := SilentSpans(rms, 100); !reflect.DeepEqual(got, []Span{{100, 400}}) {
		t.Errorf("%v", got)
	}
}

func TestBackendPlayingSpansStopVouchingAtTheFreshnessWindow(t *testing.T) {
	if got := BackendPlayingSpans([]Frame{playing(1000, "A", 0, true)}, StaleAfterMs); !reflect.DeepEqual(got, []Span{{1000, 7000}}) {
		t.Errorf("%v", got)
	}
}

func TestAudioCoverageReportsTheHoleRatherThanBridgingIt(t *testing.T) {
	rms := []RMS{{0, -20}, {100, -20}, {10000, -20}}
	if got := AudioCoverage(rms, 100, AudioGapMs); !reflect.DeepEqual(got, []Span{{0, 200}, {10000, 10100}}) {
		t.Errorf("%v", got)
	}
}
