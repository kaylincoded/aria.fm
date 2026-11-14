package liveproof

import (
	"fmt"
	"sort"
	"strings"
)

// The outage rig (aria.fm-a8t, aria.fm-o8dt, aria.fm-tebo), reduced to the
// timings its acceptance test is about:
//
//	"pull the network cable mid-playback -> banner appears within ~15s"
//	"restore network -> banner clears"
//
// With audio playing, the cut and the session noticing it are minutes apart
// (the buffer and the cache keep the music going), so "15s after the cut"
// and "15s after the drop" are different claims, reported separately. The
// banner reading comes from the ui lines: events say what the backend sent,
// only the frame says what a person saw. "Cleared" needs a sample without
// the banner after one with it. Ported from outage-timeline.mjs.

// DownStates are the session lifecycle states that mean the link is not up.
var DownStates = map[string]bool{"reconnecting": true, "disconnected": true}

// OutageBanners are the strips that tell the listener something.
// "unreachable" is the only one a plain cable pull reaches, since the
// session stays connected; a bare "connecting" has no attempt count,
// countdown or action, so it doesn't score as "the banner appeared".
var OutageBanners = map[string]bool{"unreachable": true, "reconnecting": true, "disconnected": true}

// OutageRun is one run: the rig log, and when the cut was applied, how
// long it was for, and when it was lifted early (if it was).
type OutageRun struct {
	CutAt      Opt
	Secs       int64
	RestoredAt Opt
	Frames     []Frame
	Samples    []Sample
}

// Transition is a session:state frame, flattened.
type Transition struct {
	T                    int64
	State                string
	Attempt, MaxAttempts int
	NextRetryInMs        int64
}

// ReachTransition is a reach:state frame, flattened.
type ReachTransition struct {
	T        int64
	State    string
	LastOK   int64
	Failures int
}

func byT[T any](xs []T, t func(T) int64) []T {
	out := append([]T(nil), xs...)
	sort.SliceStable(out, func(i, j int) bool { return t(out[i]) < t(out[j]) })
	return out
}

// Transitions are the session:state frames in order. A frame with no state
// is not one.
func Transitions(frames []Frame) []Transition {
	var out []Transition
	for _, f := range byT(frames, func(f Frame) int64 { return f.T }) {
		if f.Event == "session:state" && f.D.State != "" {
			out = append(out, Transition{f.T, f.D.State, f.D.Attempt, f.D.MaxAttempts, f.D.NextRetryInMs})
		}
	}
	return out
}

// ReachTransitions are the reach:state frames in order.
func ReachTransitions(frames []Frame) []ReachTransition {
	var out []ReachTransition
	for _, f := range byT(frames, func(f Frame) int64 { return f.T }) {
		if f.Event == "reach:state" && f.D.State != "" {
			out = append(out, ReachTransition{f.T, f.D.State, f.D.LastOKUnixMs, f.D.Failures})
		}
	}
	return out
}

// UnreachableAt is when the window was first told the backend could not
// reach the service: the instant aria.fm-a8t's "~15s" is about.
func UnreachableAt(frames []Frame) Opt {
	for _, x := range ReachTransitions(frames) {
		if x.State == "lost" {
			return Some(x.T)
		}
	}
	return None
}

// ReachableAgainAt is the first return to ok after the outage was reported.
func ReachableAgainAt(frames []Frame) Opt {
	u := UnreachableAt(frames)
	if !u.OK {
		return None
	}
	for _, x := range ReachTransitions(frames) {
		if x.T > u.V && x.State == "ok" {
			return Some(x.T)
		}
	}
	return None
}

// DropAt is when the window was first told the session was gone: the
// instant the banner's own state machine starts from, and not the cut.
func DropAt(frames []Frame) Opt {
	for _, x := range Transitions(frames) {
		if DownStates[x.State] {
			return Some(x.T)
		}
	}
	return None
}

// ReconnectedAt is the first return to connected after the drop.
func ReconnectedAt(frames []Frame) Opt {
	d := DropAt(frames)
	if !d.OK {
		return None
	}
	for _, x := range Transitions(frames) {
		if x.T > d.V && x.State == "connected" {
			return Some(x.T)
		}
	}
	return None
}

// BannerSpan is what a person watching the window saw.
type BannerSpan struct {
	Shown                bool
	FirstAt, LastAt      Opt
	FirstKind            string
	Kinds                []string
	Samples              int
	ClearedAt            Opt
	ClearReason          string
	FirstText, FirstTime string
}

// BannerSpanOf reads the strip off the samples, counting only kinds when
// it is non-nil. When no sample carried one every time is absent, so
// "appeared at offset 0" and "never appeared" stay distinct.
func BannerSpanOf(samples []Sample, kinds map[string]bool) BannerSpan {
	var seen []Sample
	for _, s := range samples {
		if s.Banner != "" && (kinds == nil || kinds[s.Banner]) {
			seen = append(seen, s)
		}
	}
	if len(seen) == 0 {
		return BannerSpan{ClearReason: "the banner never appeared in any sample"}
	}
	sp := BannerSpan{Shown: true, FirstAt: Some(seen[0].T), FirstKind: seen[0].Banner,
		LastAt: Some(seen[len(seen)-1].T), Samples: len(seen), FirstText: seen[0].BannerText, FirstTime: seen[0].Time}
	have := map[string]bool{}
	for _, s := range seen {
		if !have[s.Banner] {
			have[s.Banner] = true
			sp.Kinds = append(sp.Kinds, s.Banner)
		}
	}
	for _, s := range samples {
		if s.T > sp.LastAt.V && s.Banner == "" {
			sp.ClearedAt = Some(s.T)
			break
		}
	}
	if !sp.ClearedAt.OK {
		sp.ClearReason = "the run ended with the banner still on screen — no sample observed it clear"
	}
	return sp
}

// OutageEnd is when the outage ended: lifted early, or the cut expired. The
// expiry counts, so a late drop can be placed inside or after the outage.
func OutageEnd(r OutageRun) (Opt, string) {
	if r.RestoredAt.OK {
		return r.RestoredAt, "restored early, on the drop"
	}
	if r.CutAt.OK && r.Secs > 0 {
		return Some(r.CutAt.V + r.Secs*1000), fmt.Sprintf("the %ds cut expired", r.Secs)
	}
	return None, "unknown"
}

// Timeline is the whole reduction.
type Timeline struct {
	CutAt, DropAt, RestoredAt, ReconnectedAt Opt
	Transitions                              []Transition
	ReachTransitions                         []ReachTransition
	// Banner is every strip on screen; Actionable narrows it to
	// OutageBanners. The gap between them is a finding of its own.
	Banner, Actionable    BannerSpan
	ActionableAfterCutMs  Opt
	ActionableAfterDropMs Opt
	// UnreachableAfterCutMs is the number the ticket asks for.
	UnreachableAt, UnreachableAfterCutMs Opt
	ReachableAgainAt                     Opt
	ReachRecoveredAfterOutageEndMs       Opt
	BannerAfterCutMs, BannerAfterDropMs  Opt
	// DropAfterCutMs is how long the buffer kept the app playing.
	DropAfterCutMs                Opt
	ReconnectAfterRestoreMs       Opt
	BannerClearedAfterReconnectMs Opt
	// BannerClearedAfterReachBackMs is the same against reachability
	// coming back, which is what clears the strip a cable pull raises.
	BannerClearedAfterReachBackMs Opt
	OutageEndedAt                 Opt
	OutageEndedHow                string
	ReconnectAfterOutageEndMs     Opt
	// DropWasInsideOutage is absent when either end is unknown; a drop
	// after the network is back answers nothing about the outage.
	DropWasInsideOutage Opt
	// Readouts is the bar's time readout while the actionable strip was
	// up: it must be withheld, not echo a position (aria.fm-o8dt).
	Readouts []string
}

// ReduceOutage reduces a run.
func ReduceOutage(r OutageRun) Timeline {
	drop := DropAt(r.Frames)
	back := ReconnectedAt(r.Frames)
	end, how := OutageEnd(r)
	banner := BannerSpanOf(r.Samples, nil)
	act := BannerSpanOf(r.Samples, OutageBanners)
	unreach := UnreachableAt(r.Frames)
	tl := Timeline{
		CutAt: r.CutAt, DropAt: drop, RestoredAt: r.RestoredAt, ReconnectedAt: back,
		Transitions: Transitions(r.Frames), ReachTransitions: ReachTransitions(r.Frames),
		Banner: banner, Actionable: act,
		ActionableAfterCutMs:  delta(r.CutAt, act.FirstAt),
		ActionableAfterDropMs: delta(drop, act.FirstAt),
		UnreachableAt:         unreach, UnreachableAfterCutMs: delta(r.CutAt, unreach),
		ReachableAgainAt:               ReachableAgainAt(r.Frames),
		BannerAfterCutMs:               delta(r.CutAt, banner.FirstAt),
		BannerAfterDropMs:              delta(drop, banner.FirstAt),
		DropAfterCutMs:                 delta(r.CutAt, drop),
		ReconnectAfterRestoreMs:        delta(r.RestoredAt, back),
		BannerClearedAfterReconnectMs:  delta(back, banner.ClearedAt),
		OutageEndedAt:                  end,
		OutageEndedHow:                 how,
		ReconnectAfterOutageEndMs:      delta(end, back),
		ReachRecoveredAfterOutageEndMs: None,
	}
	tl.ReachRecoveredAfterOutageEndMs = delta(end, tl.ReachableAgainAt)
	tl.BannerClearedAfterReachBackMs = delta(tl.ReachableAgainAt, banner.ClearedAt)
	if drop.OK && end.OK {
		tl.DropWasInsideOutage = boolOpt(drop.V < end.V)
	}
	for _, s := range r.Samples {
		if OutageBanners[s.Banner] {
			tl.Readouts = append(tl.Readouts, s.Time)
		}
	}
	return tl
}

func secs(o Opt) string {
	if !o.OK {
		return "n/a"
	}
	return fmt.Sprintf("%.1fs", float64(o.V)/1000)
}

// rel is a signed offset in words, so a negative one is not read as a
// measurement error. Negatives are real: "connecting" raises its own strip
// before the drop, and entering "reconnecting" hides it under the reveal
// delay before the reconnect lands.
func rel(o Opt, after, before string) string {
	if !o.OK {
		return "n/a"
	}
	if o.V >= 0 {
		return secs(o) + " " + after
	}
	return secs(Some(-o.V)) + " " + before
}

func stamp(cut Opt, t int64) string {
	d := delta(cut, Some(t))
	switch {
	case !d.OK:
		return "t+?"
	case d.V < 0:
		return "t-" + secs(Some(-d.V))
	}
	return "t+" + secs(d)
}

// Withheld is whether every readout shown under the strip withheld the
// elapsed time. False, with the offending readout, when one claimed a
// position; vacuously true when the bar drew no readout (narrow window).
func (tl Timeline) Withheld() (bool, string) {
	for _, r := range tl.Readouts {
		if r != "" && !strings.HasPrefix(r, "--:--") {
			return false, r
		}
	}
	return true, ""
}

// Pass is the ticket's two timings: told unreachable within budgetMs of
// the cut, an actionable strip on screen, cleared once the network was
// back, and the readout withheld while it was up.
func (tl Timeline) Pass(budgetMs int64) (bool, []string) {
	var why []string
	if !tl.UnreachableAfterCutMs.OK {
		why = append(why, "the backend never reported the service unreachable")
	} else if tl.UnreachableAfterCutMs.V > budgetMs {
		why = append(why, fmt.Sprintf("reported unreachable %s after the cut, over the %s budget", secs(tl.UnreachableAfterCutMs), secs(Some(budgetMs))))
	}
	if !tl.Actionable.Shown {
		why = append(why, "no actionable strip was ever on screen")
	}
	if !tl.Banner.ClearedAt.OK {
		why = append(why, "the banner was not seen to clear")
	}
	if ok, r := tl.Withheld(); !ok {
		why = append(why, fmt.Sprintf("the time readout claimed a position (%q) under the strip", r))
	}
	return len(why) == 0, why
}

// Render is the human-readable report. Every "n/a" is a thing that did
// not happen.
func (tl Timeline) Render() string {
	var L []string
	add := func(f string, a ...any) { L = append(L, fmt.Sprintf(f, a...)) }
	add("cut applied .............. t+0")
	add("REPORTED UNREACHABLE ..... %s after the cut   <- the ticket's \"~15s\"", secs(tl.UnreachableAfterCutMs))
	add("session reported down .... %s after the cut   (a lagging indicator: 357.7s / 530.8s / never, measured)", secs(tl.DropAfterCutMs))
	add("outage ended ............. %s after the cut (%s)", secs(delta(tl.CutAt, tl.OutageEndedAt)), tl.OutageEndedHow)
	inside := "unknown"
	if tl.DropWasInsideOutage.OK {
		inside = "NO — it dropped after the network was already back"
		if tl.DropWasInsideOutage.V == 1 {
			inside = "YES"
		}
	}
	add("drop happened during the outage: %s", inside)
	add("")
	if tl.Banner.Shown {
		add("banner appeared .......... YES (%s), in %d samples", strings.Join(tl.Banner.Kinds, ", "), tl.Banner.Samples)
	} else {
		add("banner appeared .......... NO — never, in any sample")
	}
	add("  ... vs the cut ......... %s   <- the ticket's \"~15s\", measured from the cable", rel(tl.BannerAfterCutMs, "after it", "BEFORE it"))
	add("  ... vs the drop ........ %s", rel(tl.BannerAfterDropMs, "after it", "BEFORE the drop was reported"))
	if tl.Actionable.Shown {
		add("  ... of which actionable  YES (%s), %s", strings.Join(tl.Actionable.Kinds, ", "), rel(tl.ActionableAfterCutMs, "after the cut", "BEFORE the cut"))
		add("  ... first sentence ..... %q, readout %q", tl.Actionable.FirstText, tl.Actionable.FirstTime)
	} else {
		add("  ... of which actionable  NONE — every strip shown was the bare \"Connecting…\", with no attempt count, no countdown and nothing to do")
	}
	add("reconnected .............. %s after the outage ended", secs(tl.ReconnectAfterOutageEndMs))
	add("reachability recovered ... %s after the outage ended", secs(tl.ReachRecoveredAfterOutageEndMs))
	switch {
	case tl.Banner.ClearedAt.OK && tl.ReconnectedAt.OK:
		add("banner cleared ........... %s", rel(tl.BannerClearedAfterReconnectMs, "after the reconnect", "BEFORE the reconnect — so the reconnect is not what cleared it"))
	case tl.Banner.ClearedAt.OK:
		add("banner cleared ........... %s (the session never dropped)", rel(tl.BannerClearedAfterReachBackMs, "after reachability came back", "BEFORE reachability came back"))
	default:
		add("banner cleared ........... NO — %s", tl.Banner.ClearReason)
	}
	if ok, r := tl.Withheld(); ok {
		add("readout under the strip .. withheld")
	} else {
		add("readout under the strip .. CLAIMED A POSITION: %q", r)
	}
	add("")
	add("reach:state transitions:")
	if len(tl.ReachTransitions) == 0 {
		add("  none — the backend never said anything about whether it could reach the service")
	}
	for _, x := range tl.ReachTransitions {
		f := ""
		if x.Failures > 0 {
			f = fmt.Sprintf(" (%d failed polls)", x.Failures)
		}
		add("  %9s  %s%s", stamp(tl.CutAt, x.T), x.State, f)
	}
	add("")
	add("session:state transitions:")
	for _, x := range tl.Transitions {
		extra := ""
		if x.State == "reconnecting" {
			extra = fmt.Sprintf(" attempt %d/%d next_retry %dms", x.Attempt, x.MaxAttempts, x.NextRetryInMs)
		}
		add("  %9s  %s%s", stamp(tl.CutAt, x.T), x.State, extra)
	}
	return strings.Join(L, "\n")
}
