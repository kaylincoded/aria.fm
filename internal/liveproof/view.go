package liveproof

import "fmt"

// A reading taken from the rig log is a value plus its age, and past the
// freshness window the value is withheld rather than repeated: a harness
// that echoes the last event it heard goes quiet the same way the app does,
// and cannot observe it (aria.fm-o8dt, aria.fm-tebo). Ported from
// outage-view.mjs.

// StaleAfterMs is how long a playback:state may go unrefreshed before it
// stops counting as current. The backend polls every 2s, so this allows two
// missed ticks.
const StaleAfterMs = 6000

// Opt is a time or duration in milliseconds that may not exist. Absent and
// zero are different readings, as a banner that never appeared and one
// that appeared at the cut are.
type Opt struct {
	V  int64
	OK bool
}

// Some is a present Opt.
func Some(v int64) Opt { return Opt{V: v, OK: true} }

// None is an absent Opt.
var None = Opt{}

// delta is to minus from, or None when either is absent.
func delta(from, to Opt) Opt {
	if !from.OK || !to.OK {
		return None
	}
	return Some(to.V - from.V)
}

// LastFrame is the most recent frame of a topic.
func LastFrame(frames []Frame, event string) (Frame, bool) {
	var out Frame
	found := false
	for _, f := range frames {
		if f.Event == event && (!found || f.T > out.T) {
			out, found = f, true
		}
	}
	return out, found
}

// PlaybackView is what is known about playback at an instant, as distinct
// from what was last heard.
type PlaybackView struct {
	Known, Stale bool
	// IsPlaying is withheld (OK false) when the last frame is stale;
	// LastKnownIsPlaying keeps it under a name that can't be read as now.
	IsPlaying          Opt
	LastKnownIsPlaying Opt
	AgeMs              Opt
	Why                string
}

func boolOpt(b bool) Opt {
	if b {
		return Some(1)
	}
	return Some(0)
}

// ViewPlayback reads playback at now. A frame exactly staleAfterMs old is
// still fresh.
func ViewPlayback(frames []Frame, now, staleAfterMs int64) PlaybackView {
	last, ok := LastFrame(frames, "playback:state")
	if !ok {
		return PlaybackView{Why: "never received a playback:state"}
	}
	age := now - last.T
	stale := age > staleAfterMs
	playing := last.D.IsPlaying != nil && *last.D.IsPlaying
	v := PlaybackView{Known: !stale, Stale: stale, LastKnownIsPlaying: boolOpt(playing), AgeMs: Some(age)}
	if stale {
		v.Why = fmt.Sprintf("last playback:state was %.1fs ago", float64(age)/1000)
	} else {
		v.IsPlaying = boolOpt(playing)
	}
	return v
}

// RenderPlayback is one line for a log. A stale reading renders as UNKNOWN
// with its age, never as playing=true.
func RenderPlayback(v PlaybackView) string {
	if !v.Known && !v.AgeMs.OK {
		return "playing=UNKNOWN (" + v.Why + ")"
	}
	if v.Stale {
		return fmt.Sprintf("playing=UNKNOWN (%s; last known %v)", v.Why, v.LastKnownIsPlaying.V == 1)
	}
	return fmt.Sprintf("playing=%v (%.1fs ago)", v.IsPlaying.V == 1, float64(v.AgeMs.V)/1000)
}

// TopicCounts is the events received in [from, to], by topic.
func TopicCounts(frames []Frame, from, to int64) map[string]int {
	out := map[string]int{}
	for _, f := range frames {
		if f.T >= from && f.T <= to {
			out[f.Event]++
		}
	}
	return out
}

// ToldNothing is true when the window was demonstrably up through [from,
// to] (the sampler wrote) and the backend emitted nothing in it: the
// native form of the 0.8.x socket that carried only heartbeats. A span
// with no samples either is neither: nothing was observed.
func ToldNothing(lg *Log, from, to int64) bool {
	if len(TopicCounts(lg.Frames, from, to)) > 0 {
		return false
	}
	for _, s := range lg.Samples {
		if s.T >= from && s.T <= to {
			return true
		}
	}
	return false
}

// MarshalJSON writes an absent Opt as null and a present one as its
// number.
func (o Opt) MarshalJSON() ([]byte, error) {
	if !o.OK {
		return []byte("null"), nil
	}
	return []byte(fmt.Sprint(o.V)), nil
}

// String is the number, or "none".
func (o Opt) String() string {
	if !o.OK {
		return "none"
	}
	return fmt.Sprint(o.V)
}
