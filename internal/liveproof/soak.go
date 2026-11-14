package liveproof

import (
	"fmt"
	"math"
	"strings"
)

// The soak (aria.fm-0fdd): an hour of playback left alone, and whether
// what aria.fm-2ve describes — playback silently stopping, the player
// library swallowing Stopped, Unavailable or EndOfTrack — happened.
// Ported from soak-analyze.mjs.
//
// Pure functions over a recorded run, so every check can be shown failing.
// A soak that never wired up a check looks identical to a clean one, so
// each check names the data it needs and refuses pass without it. A dead
// recorder and a silent app produce identical evidence: audio coverage
// comes first, spans the recorder missed are unknown, and a check that
// needs them is inconclusive, never pass.

const (
	// SilenceIncidentMs is how long the audio may be silent while the
	// backend claims to play before it is an incident: far below
	// aria.fm-2ve's endless stop, above a dropout too short to hear.
	SilenceIncidentMs = 3000
	// TransitionGraceMs is the longest silence that can still be a track
	// transition: a 62-minute soak measured 0.6s to 5.0s; this is twice
	// the longest.
	TransitionGraceMs = 10000
	// TransitionEventToleranceMs is how close to a silence's END its
	// terminating event must land. player:end-of-track fires when the
	// silence ends; aria.fm-2ve is a silence with no event at its end.
	TransitionEventToleranceMs = 1500
	// ProgressStallMs is how long progress_ms may stand still on one track
	// while the backend says it plays.
	ProgressStallMs = 15000
	// UISettleMs is how long the bar may disagree with the backend: a
	// track change reaches the screen in well under it.
	UISettleMs = 5000
	// StopSurfacesWithinMs is how close to a halt a stop event must land
	// to have announced it.
	StopSurfacesWithinMs = 10000
	// SampleGapMs is the longest the rig log may go without a ui line, and
	// the window without drawing a frame while it plays, before the
	// instrument is dead rather than the app quiet.
	SampleGapMs = 10000
)

// NamedEvents are the three events aria.fm-2ve says get swallowed;
// StopEvents the two that would announce a stop. end-of-track fires at
// every natural boundary, so counting it would let a silent outage score
// as reported.
var (
	NamedEvents = []string{"player:stopped", "player:unavailable", "player:end-of-track"}
	StopEvents  = map[string]bool{"player:stopped": true, "player:unavailable": true}
)

// The statuses a check can end in. NotExercised is not a pass.
const (
	Pass         = "pass"
	Fail         = "fail"
	Inconclusive = "inconclusive"
	NotExercised = "not-exercised"
)

// Check is one judgement.
type Check struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Spans  []Span `json:"spans,omitempty"`
	// Incidents and Transitions split C2's silences.
	Incidents   []Span          `json:"incidents,omitempty"`
	Transitions []Span          `json:"transitions,omitempty"`
	Mismatches  []UIMismatch    `json:"mismatches,omitempty"`
	Halts       []Halt          `json:"halts,omitempty"`
	Details     []IncidentProof `json:"details,omitempty"`
}

// SoakRun is a recorded soak.
type SoakRun struct {
	Frames             []Frame
	Samples            []Sample
	RMS                []RMS
	StartedAt, EndedAt int64
	Phases             []Phase
	RequiredMinutes    float64
}

// BackendPlayingSpans are where a FRESH playback:state said is_playing:
// each frame vouches for at most staleAfterMs after itself.
func BackendPlayingSpans(frames []Frame, staleAfterMs int64) []Span {
	st := playbackFrames(frames)
	var out []Span
	for i, f := range st {
		if f.D.IsPlaying == nil || !*f.D.IsPlaying {
			continue
		}
		to := f.T + staleAfterMs
		if i+1 < len(st) {
			to = min(to, st[i+1].T)
		}
		out = append(out, Span{f.T, to})
	}
	return MergeSpans(out)
}

func playbackFrames(frames []Frame) []Frame {
	var st []Frame
	for _, f := range byT(frames, func(f Frame) int64 { return f.T }) {
		if f.Event == "playback:state" {
			st = append(st, f)
		}
	}
	return st
}

// gaps are the stretches of [from, to] longer than maxGapMs with no time
// in ts.
func gaps(ts []int64, from, to, maxGapMs int64) []Span {
	var out []Span
	prev := from
	for _, t := range ts {
		if t < from || t > to {
			continue
		}
		if t-prev > maxGapMs {
			out = append(out, Span{prev, t})
		}
		prev = t
	}
	if to-prev > maxGapMs {
		out = append(out, Span{prev, to})
	}
	return out
}

// TopicGaps are the gaps between consecutive events of a topic.
func TopicGaps(frames []Frame, event string, from, to, maxGapMs int64) []Span {
	var ts []int64
	for _, f := range byT(frames, func(f Frame) int64 { return f.T }) {
		if f.Event == event {
			ts = append(ts, f.T)
		}
	}
	return gaps(ts, from, to, maxGapMs)
}

// SampleGaps are the gaps in the rig log's ui lines: the sampler, and so
// the app, went quiet.
func SampleGaps(samples []Sample, from, to, maxGapMs int64) []Span {
	var ts []int64
	for _, s := range byT(samples, func(s Sample) int64 { return s.T }) {
		ts = append(ts, s.T)
	}
	return gaps(ts, from, to, maxGapMs)
}

// FrameStalls are where the window stopped drawing while the backend said
// it played: the bar's clock asks for a frame every second, so a sample
// whose frame is older than maxGapMs means the UI hung.
func FrameStalls(samples []Sample, playing []Span, maxGapMs int64) []Span {
	var out []Span
	for _, s := range samples {
		if s.T-s.Frame > maxGapMs && len(IntersectSpans([]Span{{s.Frame, s.T}}, playing)) > 0 {
			out = append(out, Span{s.Frame, s.T})
		}
	}
	return MergeSpans(out)
}

// Stall is a span where is_playing held, the track did not change, and
// progress did not advance.
type Stall struct {
	Span
	URI        string `json:"uri"`
	ProgressMs int64  `json:"progress_ms"`
}

func itemKey(d FrameData) string {
	if d.Item == nil {
		return ""
	}
	if d.Item.URI != "" {
		return d.Item.URI
	}
	return d.Item.Name
}

// ProgressStalls finds the shape a swallowed stop leaves in the events
// when the cloud poll keeps answering.
func ProgressStalls(frames []Frame, stallMs int64) []Stall {
	type anchor struct {
		t    int64
		uri  string
		prog int64
	}
	var a *anchor
	var raw []Stall
	for _, f := range playbackFrames(frames) {
		d := f.D
		if d.IsPlaying == nil || !*d.IsPlaying || d.ProgressMs == nil {
			a = nil
			continue
		}
		uri, prog := itemKey(d), *d.ProgressMs
		if a == nil || a.uri != uri || prog > a.prog {
			a = &anchor{f.T, uri, prog}
			continue
		}
		if f.T-a.t >= stallMs {
			raw = append(raw, Stall{Span{a.t, f.T}, uri, prog})
		}
	}
	var out []Stall
	for _, x := range raw {
		if n := len(out); n > 0 && out[n-1].From == x.From {
			out[n-1].To = x.To
			continue
		}
		out = append(out, x)
	}
	return out
}

// UIMismatch is a stretch where the bar contradicted a fresh backend
// reading for longer than the settle window: the title (a stale bar) or
// the play label (a frozen one).
type UIMismatch struct {
	Span
	Samples      int      `json:"samples"`
	Problems     []string `json:"problems"`
	Title        string   `json:"title"`
	BackendTrack string   `json:"backend_track"`
}

// UIMismatches compares each sample with the playback frame before it,
// skipping samples with no fresh one.
func UIMismatches(frames []Frame, samples []Sample, settleMs, staleAfterMs int64) []UIMismatch {
	st := playbackFrames(frames)
	type raw struct {
		t        int64
		problems []string
		title    string
		track    string
	}
	var rs []raw
	j := -1
	for _, s := range byT(samples, func(s Sample) int64 { return s.T }) {
		for j+1 < len(st) && st[j+1].T <= s.T {
			j++
		}
		if j < 0 || s.T-st[j].T > staleAfterMs {
			continue
		}
		d := st[j].D
		name := ""
		if d.Item != nil {
			name = d.Item.Name
		}
		var p []string
		if name != "" && s.Title != "" && s.Title != name {
			p = append(p, "title")
		}
		playing := d.IsPlaying != nil && *d.IsPlaying
		if s.Play != "" && ((playing && s.Play != "Pause") || (d.IsPlaying != nil && !playing && s.Play != "Resume")) {
			p = append(p, "glyph")
		}
		if len(p) > 0 {
			rs = append(rs, raw{s.T, p, s.Title, name})
		}
	}
	// Consecutive disagreeing samples are one mismatch; only those that
	// outlive the settle window count, so a round trip is never a defect.
	var groups []UIMismatch
	for _, r := range rs {
		if n := len(groups); n > 0 && r.t-groups[n-1].To <= 2000 {
			groups[n-1].To = r.t
			groups[n-1].Samples++
			continue
		}
		groups = append(groups, UIMismatch{Span{r.t, r.t}, 1, r.problems, r.title, r.track})
	}
	var out []UIMismatch
	for _, g := range groups {
		if g.To-g.From > settleMs {
			out = append(out, g)
		}
	}
	return out
}

// Halt is is_playing going false, or the snapshot going blank, in a body
// that asked for neither.
type Halt struct {
	T          int64  `json:"t"`
	Kind       string `json:"kind"`
	Track      string `json:"track"`
	ProgressMs int64  `json:"progress_ms"`
}

// UnrequestedHalts finds the other shape of aria.fm-2ve: the stop
// surfaced, and the backend no longer claims to play.
func UnrequestedHalts(frames []Frame, body Span) []Halt {
	var out []Halt
	was := false
	first := true
	for _, f := range playbackFrames(frames) {
		if f.T < body.From || f.T > body.To {
			continue
		}
		playing := f.D.IsPlaying != nil && *f.D.IsPlaying
		if !first && was && !playing {
			h := Halt{T: f.T, Kind: "paused"}
			if f.D.Item == nil {
				h.Kind = "blanked"
			} else {
				h.Track = f.D.Item.Name
			}
			if f.D.ProgressMs != nil {
				h.ProgressMs = *f.D.ProgressMs
			}
			out = append(out, h)
		}
		was, first = playing, false
	}
	return out
}

// IncidentProof is what surfaced around one incident.
type IncidentProof struct {
	Kind                   string   `json:"kind"`
	At                     int64    `json:"at"`
	Until                  int64    `json:"until"`
	SurfacedEvents         []string `json:"surfaced_events"`
	EndOfTrackNearby       int      `json:"end_of_track_nearby"`
	AudioReturnedWithin60s bool     `json:"audio_returned_within_60s"`
}

// SoakVerdict is the whole judgement.
type SoakVerdict struct {
	Verdict          string         `json:"verdict"`
	Body             Span           `json:"body"`
	RequiredMinutes  float64        `json:"required_minutes"`
	AssertedMinutes  float64        `json:"asserted_minutes"`
	Checks           []Check        `json:"checks"`
	Counts           map[string]int `json:"counts"`
	Named            map[string]int `json:"named"`
	Tracks           []TrackAt      `json:"tracks"`
	EndOfTrackCount  int            `json:"end_of_track_count"`
	TrackChanges     int            `json:"track_changes"`
	RecoveryExercise bool           `json:"recovery_exercised"`
}

// TrackAt is a track becoming current.
type TrackAt struct {
	T    int64  `json:"t"`
	Name string `json:"name"`
}

// TrackTimeline is the distinct consecutive tracks playback:state named.
func TrackTimeline(frames []Frame) []TrackAt {
	var out []TrackAt
	for _, f := range playbackFrames(frames) {
		if f.D.Item == nil || f.D.Item.Name == "" {
			continue
		}
		if n := len(out); n == 0 || out[n-1].Name != f.D.Item.Name {
			out = append(out, TrackAt{f.T, f.D.Item.Name})
		}
	}
	return out
}

// Check returns the check with id, or the zero Check.
func (v SoakVerdict) Check(id string) Check {
	for _, c := range v.Checks {
		if c.ID == id {
			return c
		}
	}
	return Check{}
}

func s1(ms int64) string { return fmt.Sprintf("%.1fs", float64(ms)/1000) }

// AnalyzeSoak decides a soak. The body is the "soak" phase, or the whole
// run without one.
func AnalyzeSoak(b SoakRun) SoakVerdict {
	req := b.RequiredMinutes
	if req == 0 {
		req = 60
	}
	body := Span{b.StartedAt, b.EndedAt}
	for _, p := range b.Phases {
		if p.Name == "soak" {
			body = Span{p.From, p.To}
		}
	}
	var checks []Check
	add := func(c Check) { checks = append(checks, c) }

	// I0: the instruments, before anything that depends on them.
	cov := IntersectSpans(AudioCoverage(b.RMS, 100, AudioGapMs), []Span{body})
	covMs, bodyMs := SpanMs(cov), max(0, body.To-body.From)
	holes := SubtractSpans([]Span{body}, cov)
	switch {
	case len(b.RMS) == 0:
		add(Check{ID: "I0-audio", Name: "PCM recorder produced windows", Status: Fail,
			Detail: "no RMS windows at all — the independent channel did not run, so nothing below about audio can be believed"})
	case bodyMs > 0 && float64(covMs)/float64(bodyMs) < 0.99:
		add(Check{ID: "I0-audio", Name: "PCM recorder produced windows", Status: Fail, Spans: holes,
			Detail: fmt.Sprintf("the recorder covered %s of a %s body (%.1f%%); %d gap(s) are UNKNOWN, not silent",
				s1(covMs), s1(bodyMs), float64(covMs)/float64(bodyMs)*100, len(holes))})
	default:
		add(Check{ID: "I0-audio", Name: "PCM recorder produced windows", Status: Pass, Spans: holes,
			Detail: fmt.Sprintf("%d windows covering %s of %s", len(b.RMS), s1(covMs), s1(bodyMs))})
	}

	// I1: the rig log itself, which is the app and its sampler.
	sg := SampleGaps(b.Samples, body.From, body.To, SampleGapMs)
	switch {
	case len(b.Samples) == 0:
		add(Check{ID: "I1-rig-log", Name: "the rig log kept arriving", Status: Fail,
			Detail: "no ui lines at all — the rig log was not wired up"})
	case len(sg) > 0:
		add(Check{ID: "I1-rig-log", Name: "the rig log kept arriving", Status: Fail, Spans: sg,
			Detail: fmt.Sprintf("%d gap(s) > %s in the ui lines — the app or its sampler, not playback, went quiet", len(sg), s1(SampleGapMs))})
	default:
		add(Check{ID: "I1-rig-log", Name: "the rig log kept arriving", Status: Pass,
			Detail: fmt.Sprintf("%d ui lines", len(b.Samples))})
	}

	playing := IntersectSpans(BackendPlayingSpans(b.Frames, StaleAfterMs), []Span{body})

	// I2: the window kept drawing, so the bar the samples read was live.
	stalls := FrameStalls(b.Samples, playing, SampleGapMs)
	if len(stalls) > 0 {
		add(Check{ID: "I2-frames", Name: "the window kept drawing while it played", Status: Fail, Spans: stalls,
			Detail: fmt.Sprintf("%d stretch(es) where the last frame was > %s old while the backend said it played — the UI hung", len(stalls), s1(SampleGapMs))})
	} else {
		add(Check{ID: "I2-frames", Name: "the window kept drawing while it played", Status: Pass,
			Detail: "no frame older than " + s1(SampleGapMs) + " while playing"})
	}
	instrumentsOK := true
	for _, c := range checks {
		instrumentsOK = instrumentsOK && c.Status == Pass
	}

	// C1: did it run long enough, under every channel?
	asserted := IntersectSpans(playing, cov)
	assertedMin := float64(SpanMs(asserted)) / 60000
	st := Fail
	if assertedMin >= req {
		st = Pass
	}
	add(Check{ID: "C1-duration", Name: fmt.Sprintf(">= %g min of playback under all three channels", req), Status: st,
		Detail: fmt.Sprintf("%.1f min in which a fresh playback:state said is_playing AND the PCM recorder was live", assertedMin)})

	// C2: the bug. Silence while the backend claims to play.
	var all []Span
	for _, s := range IntersectSpans(IntersectSpans(SilentSpans(b.RMS, 100), playing), cov) {
		if s.To-s.From >= SilenceIncidentMs {
			all = append(all, s)
		}
	}
	var enders []int64
	for _, f := range b.Frames {
		if f.Event == "player:end-of-track" || f.Event == "player:track-changed" {
			enders = append(enders, f.T)
		}
	}
	isTransition := func(s Span) bool {
		if s.To-s.From > TransitionGraceMs {
			return false
		}
		for _, e := range enders {
			if abs64(e-s.To) <= TransitionEventToleranceMs {
				return true
			}
		}
		return false
	}
	var trans, silent []Span
	for _, s := range all {
		if isTransition(s) {
			trans = append(trans, s)
		} else {
			silent = append(silent, s)
		}
	}
	c2 := Check{ID: "C2-silent-while-playing", Name: "audio never went silent mid-track while the backend claimed to be playing",
		Incidents: silent, Transitions: trans}
	switch {
	case !instrumentsOK:
		c2.Status = Inconclusive
	case len(silent) == 0:
		c2.Status = Pass
	default:
		c2.Status = Fail
	}
	if len(silent) == 0 {
		c2.Detail = fmt.Sprintf("0 spans of >= %s below %g dBFS inside a fresh is_playing span", s1(SilenceIncidentMs), SilentDB)
	} else {
		var longest int64
		for _, s := range silent {
			longest = max(longest, s.To-s.From)
		}
		c2.Detail = fmt.Sprintf("%d incident(s), longest %s", len(silent), s1(longest))
	}
	c2.Detail += fmt.Sprintf("; %d further span(s) of that length sat on a track boundary and are counted as transitions, not stops", len(trans))
	add(c2)

	// C3: the backend's own story.
	var ps []Span
	for _, s := range ProgressStalls(b.Frames, ProgressStallMs) {
		if s.From >= body.From && s.To <= body.To {
			ps = append(ps, s.Span)
		}
	}
	if len(ps) == 0 {
		add(Check{ID: "C3-progress", Name: "progress_ms advanced whenever the backend said it was playing", Status: Pass,
			Detail: fmt.Sprintf("no stall of >= %s on a single track", s1(ProgressStallMs))})
	} else {
		add(Check{ID: "C3-progress", Name: "progress_ms advanced whenever the backend said it was playing", Status: Fail, Spans: ps,
			Detail: fmt.Sprintf("%d stall(s)", len(ps))})
	}
	if g := TopicGaps(b.Frames, "playback:state", body.From, body.To, 30000); len(g) == 0 {
		add(Check{ID: "C3b-state-liveness", Name: "playback:state kept arriving", Status: Pass, Detail: "no gap > 30s"})
	} else {
		add(Check{ID: "C3b-state-liveness", Name: "playback:state kept arriving", Status: Fail, Spans: g,
			Detail: fmt.Sprintf("%d gap(s) > 30s — the backend stopped describing itself", len(g))})
	}

	// C4: the bar against reality.
	var mm []UIMismatch
	for _, m := range UIMismatches(b.Frames, b.Samples, UISettleMs, StaleAfterMs) {
		if m.From >= body.From && m.To <= body.To {
			mm = append(mm, m)
		}
	}
	if len(mm) == 0 {
		add(Check{ID: "C4-ui-truth", Name: "the now-playing bar matched a fresh backend reading", Status: Pass,
			Detail: fmt.Sprintf("no disagreement outlasting %s", s1(UISettleMs))})
	} else {
		add(Check{ID: "C4-ui-truth", Name: "the now-playing bar matched a fresh backend reading", Status: Fail, Mismatches: mm,
			Detail: fmt.Sprintf("%d disagreement(s)", len(mm))})
	}

	// C5: the end state, asserted positively, on the last 30s.
	tail := Span{max(body.From, body.To-30000), body.To}
	tailCov := SpanMs(IntersectSpans([]Span{tail}, cov))
	var tailWin, tailAud int
	for _, r := range b.RMS {
		if r.T >= tail.From && r.T < tail.To {
			tailWin++
			if audible(r.DB) {
				tailAud++
			}
		}
	}
	var last *Frame
	for _, f := range playbackFrames(b.Frames) {
		if f.T <= body.To {
			f := f
			last = &f
		}
	}
	var lastS *Sample
	for _, s := range byT(b.Samples, func(s Sample) int64 { return s.T }) {
		if s.T <= body.To {
			s := s
			lastS = &s
		}
	}
	fresh := last != nil && body.To-last.T <= StaleAfterMs
	endTrack, endPlaying := "", false
	if last != nil {
		if last.D.Item != nil {
			endTrack = last.D.Item.Name
		}
		endPlaying = last.D.IsPlaying != nil && *last.D.IsPlaying
	}
	barMatches := lastS != nil && endTrack != "" && lastS.Title == endTrack
	endOK := float64(tailCov) >= float64(tail.To-tail.From)*0.95 && tailAud > 0 && fresh && endPlaying && barMatches && lastS.Play == "Pause"
	freshTxt := "STALE or absent"
	if fresh {
		freshTxt = fmt.Sprintf("%dms before the end", body.To-last.T)
	}
	barTxt, glyph := "", ""
	if lastS != nil {
		barTxt, glyph = lastS.Title, lastS.Play
	}
	c5 := Check{ID: "C5-end-state", Name: "at the end: audio still emitted AND the bar still true",
		Detail: fmt.Sprintf("last 30s: %d/%d windows above %g dB, recorder covered %s; final playback:state %s, is_playing=%v, track=%q, bar=%q, glyph=%s",
			tailAud, tailWin, SilentDB, s1(tailCov), freshTxt, endPlaying, endTrack, barTxt, glyph)}
	switch {
	case tailWin == 0 || !fresh:
		c5.Status = Inconclusive
	case endOK:
		c5.Status = Pass
	default:
		c5.Status = Fail
	}
	add(c5)

	// C2b: an unrequested halt. The body issues no transport command, so
	// going not-playing is a stop on its own — aria.fm-2ve when the stop
	// DID surface, which C2 cannot see.
	halts := UnrequestedHalts(b.Frames, body)
	if len(halts) == 0 {
		add(Check{ID: "C2b-unrequested-halt", Name: "playback never stopped on its own", Status: Pass,
			Detail: "no is_playing true->false transition in a body that issued no transport command"})
	} else {
		add(Check{ID: "C2b-unrequested-halt", Name: "playback never stopped on its own", Status: Fail, Halts: halts,
			Detail: fmt.Sprintf("%d unrequested halt(s)", len(halts))})
	}

	// C6: did a stop surface, and did anything recover? A clean soak leaves
	// it not exercised, which is not a pass.
	type inc struct {
		kind      string
		at, until int64
	}
	var incs []inc
	for _, s := range silent {
		incs = append(incs, inc{"silent-while-claiming-playing", s.From, s.To})
	}
	for _, h := range halts {
		incs = append(incs, inc{"unrequested-halt", h.T, h.T})
	}
	c6 := Check{ID: "C6-recovery", Name: "a stop surfaced as a stop event and recovery followed"}
	if len(incs) == 0 {
		c6.Status = NotExercised
		c6.Detail = "nothing stopped, so no part of the surfacing or recovery path was exercised — this is NOT evidence that either works"
	} else {
		unannounced := 0
		for _, in := range incs {
			d := IncidentProof{Kind: in.kind, At: in.at, Until: in.until, SurfacedEvents: []string{}}
			for _, f := range b.Frames {
				if f.T < in.at-2000 || f.T > in.at+StopSurfacesWithinMs {
					continue
				}
				if StopEvents[f.Event] {
					d.SurfacedEvents = append(d.SurfacedEvents, f.Event)
				}
				if f.Event == "player:end-of-track" {
					d.EndOfTrackNearby++
				}
			}
			for _, r := range b.RMS {
				if r.T > in.until && r.T < in.until+60000 && audible(r.DB) {
					d.AudioReturnedWithin60s = true
					break
				}
			}
			if len(d.SurfacedEvents) == 0 {
				unannounced++
			}
			c6.Details = append(c6.Details, d)
		}
		if unannounced == 0 {
			c6.Status = Pass
			c6.Detail = fmt.Sprintf("every one of %d incident(s) was announced by player:stopped or player:unavailable", len(incs))
		} else {
			c6.Status = Fail
			c6.Detail = fmt.Sprintf("%d of %d incident(s) reached the window as NO stop event at all — the swallow, observed", unannounced, len(incs))
		}
	}
	add(c6)

	v := SoakVerdict{Body: body, RequiredMinutes: req, AssertedMinutes: math.Round(assertedMin*100) / 100,
		Checks: checks, Counts: map[string]int{}, Named: map[string]int{}, RecoveryExercise: len(incs) > 0}
	for _, f := range b.Frames {
		v.Counts[f.Event]++
	}
	for _, n := range NamedEvents {
		v.Named[n] = v.Counts[n]
	}
	var inBody []Frame
	for _, f := range b.Frames {
		if f.T >= body.From && f.T <= body.To {
			inBody = append(inBody, f)
			if f.Event == "player:end-of-track" {
				v.EndOfTrackCount++
			}
		}
	}
	// Frames first: filtering the timeline afterwards drops the track
	// already playing when the body opened.
	v.Tracks = TrackTimeline(inBody)
	v.TrackChanges = max(0, len(v.Tracks)-1)
	v.Verdict = Pass
	for _, c := range checks {
		if c.Status == Fail {
			v.Verdict = Fail
			break
		}
		if c.Status == Inconclusive {
			v.Verdict = Inconclusive
		}
	}
	return v
}

func abs64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// Render is the checks, one per two lines.
func (v SoakVerdict) Render() string {
	var b strings.Builder
	mark := map[string]string{Pass: "PASS", Fail: "FAIL", Inconclusive: "INCONCLUSIVE", NotExercised: "NOT EXERCISED"}
	for _, c := range v.Checks {
		fmt.Fprintf(&b, "  %-14s %-24s %s\n  %14s %24s %s\n", mark[c.Status], c.ID, c.Name, "", "", c.Detail)
	}
	return b.String()
}
