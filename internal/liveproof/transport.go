package liveproof

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The transport rig, contract C-1 (aria.fm-e45f): play, pause, next,
// previous, seek and volume each reach the player and come back to the
// bar, and the audio follows. Per command: what the backend said (the rig
// log's events), when the bar showed it (its ui lines), and what the audio
// device emitted (the PCM capture, which no aria.fm code touches). Volume
// is local-only — it scales samples, and volume:local just echoes the
// request — so the audio column is the only observable for its clause.
// Ported from transport-verify.mjs, which had no tests.

// Step is one thing done to the transport: a control clicked in the
// window (a cmd line), or a volume change (a run of volume:local events,
// whoever asked: the slider or MPRIS).
type Step struct {
	Name string
	T    int64
	// Arg is the seek target or the volume.
	Arg Opt
	Err string
}

// volumeRunMs groups volume:local events into one step: a slider drag
// sends many, MPRIS one.
const volumeRunMs = 300

// TransportSteps lists the steps of a run, in time order.
func TransportSteps(lg *Log) []Step {
	var out []Step
	for _, c := range lg.Cmds {
		name := c.Name
		switch name {
		case "resume":
			name = "play"
		case "pause", "next", "previous", "seek":
		default:
			continue // volume is read off its event, below
		}
		s := Step{Name: name, T: c.T, Err: c.Err}
		if c.Arg != nil {
			s.Arg = Some(*c.Arg)
		}
		out = append(out, s)
	}
	run, last := -1, int64(0)
	for _, f := range lg.Frames {
		if f.Event != "volume:local" || f.Num == nil {
			continue
		}
		if run >= 0 && f.T-last <= volumeRunMs {
			out[run].Arg, last = Some(*f.Num), f.T
			continue
		}
		out = append(out, Step{Name: "volume", T: f.T, Arg: Some(*f.Num)})
		run, last = len(out)-1, f.T
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].T < out[j].T })
	return out
}

var clockRe = regexp.MustCompile(`^(\d+):(\d{2})\s*/`)

// ClockMs reads the bar's elapsed time from its readout ("1:12 / 3:30");
// a withheld one ("--:-- / 3:30") or none reads as absent.
func ClockMs(readout string) Opt {
	m := clockRe.FindStringSubmatch(strings.TrimSpace(readout))
	if m == nil {
		return None
	}
	mm, _ := strconv.ParseInt(m[1], 10, 64)
	ss, _ := strconv.ParseInt(m[2], 10, 64)
	return Some((mm*60 + ss) * 1000)
}

// Band is the level over a window: mean power, not mean dB, reported back
// in dB, since averaging decibels lets one silent window drag a loud
// second to -Inf.
type Band struct {
	DB   float64 `json:"db"`
	N    int     `json:"n"`
	Peak float64 `json:"peak"`
	// FromMs and WindowMs say which part of a step's dwell was measured.
	FromMs   int64 `json:"from_ms,omitempty"`
	WindowMs int64 `json:"window_ms,omitempty"`
}

// BandDB is the level of the windows in [from, to); N 0 is no windows.
func BandDB(rms []RMS, from, to int64) Band {
	var p float64
	b := Band{Peak: math.Inf(-1)}
	for _, r := range rms {
		if r.T < from || r.T >= to {
			continue
		}
		b.N++
		if !math.IsInf(r.DB, -1) && !math.IsNaN(r.DB) {
			p += math.Pow(10, r.DB/10)
		}
		b.Peak = math.Max(b.Peak, r.DB)
	}
	if b.N == 0 {
		return Band{DB: math.NaN(), Peak: math.NaN()}
	}
	b.DB = math.Inf(-1)
	if p > 0 {
		b.DB = 10 * math.Log10(p/float64(b.N))
	}
	return b
}

// Reaction is when a channel first showed what a step asked for.
type Reaction struct {
	At int64  `json:"at"`
	Dt int64  `json:"dt"`
	By string `json:"by"`
}

// VolumeStep is a volume change measured across itself.
type VolumeStep struct {
	From, To    int64
	MeasuredDB  float64
	PredictedDB Opt100 // hundredths of a dB, absent for a step to or from 0
}

// Opt100 is a dB figure in hundredths, which may not exist.
type Opt100 = Opt

// Row is one step, read across the three channels.
type Row struct {
	Step    Step
	Backend *Reaction
	UI      *Reaction
	Audio   Band
	Volume  *VolumeStep
}

// RowsOf reads each step: the first event after it that carries the state
// it asked for (not merely the first event), the first sample that shows
// it, and the settled part of its dwell.
func RowsOf(steps []Step, frames []Frame, samples []Sample, rms []RMS, end int64) []Row {
	frames = byT(frames, func(f Frame) int64 { return f.T })
	samples = byT(samples, func(s Sample) int64 { return s.T })
	firstFrame := func(t int64, pred func(Frame) bool) *Reaction {
		for _, f := range frames {
			if f.T >= t && pred(f) {
				return &Reaction{At: f.T, Dt: f.T - t, By: f.Event}
			}
		}
		return nil
	}
	firstSample := func(t int64, pred func(Sample) bool) *Reaction {
		for _, s := range samples {
			if s.T >= t && pred(s) {
				return &Reaction{At: s.T, Dt: s.T - t, By: "ui"}
			}
		}
		return nil
	}
	stateAt := func(t int64) (FrameData, bool) {
		var d FrameData
		ok := false
		for _, f := range frames {
			if f.T > t {
				break
			}
			if f.Event == "playback:state" {
				d, ok = f.D, true
			}
		}
		return d, ok
	}
	barAt := func(t int64) Sample {
		var b Sample
		for _, s := range samples {
			if s.T > t {
				break
			}
			b = s
		}
		return b
	}
	isPlaying := func(f Frame, want bool) bool {
		return f.Event == "playback:state" && f.D.IsPlaying != nil && *f.D.IsPlaying == want
	}
	var rows []Row
	prevVol := None
	for i, s := range steps {
		next := end
		if i+1 < len(steps) {
			next = steps[i+1].T
		}
		r := Row{Step: s}
		t := s.T
		switch s.Name {
		case "pause":
			r.Backend = firstFrame(t, func(f Frame) bool { return f.Event == "player:paused" || isPlaying(f, false) })
			r.UI = firstSample(t, func(x Sample) bool { return x.Play == "Resume" })
		case "play":
			r.Backend = firstFrame(t, func(f Frame) bool { return f.Event == "player:playing" || isPlaying(f, true) })
			r.UI = firstSample(t, func(x Sample) bool { return x.Play == "Pause" })
		case "next", "previous":
			// A skip is a different track, or the same one restarted:
			// Previous restarts after a few seconds, as the service does it.
			d, _ := stateAt(t)
			was, pos := "", int64(0)
			if d.Item != nil {
				was = d.Item.Name
			}
			if d.ProgressMs != nil {
				pos = *d.ProgressMs
			}
			bar := barAt(t)
			barPos := ClockMs(bar.Time)
			r.Backend = firstFrame(t, func(f Frame) bool {
				if f.Event != "playback:state" || f.D.Item == nil {
					return false
				}
				p := int64(0)
				if f.D.ProgressMs != nil {
					p = *f.D.ProgressMs
				}
				return f.D.Item.Name != was || p+1500 < pos
			})
			r.UI = firstSample(t, func(x Sample) bool {
				c := ClockMs(x.Time)
				return (bar.Title != "" && x.Title != "" && x.Title != bar.Title) || (c.OK && barPos.OK && c.V+1500 < barPos.V)
			})
		case "seek":
			d, _ := stateAt(t)
			var was int64
			if d.ProgressMs != nil {
				was = *d.ProgressMs
			}
			barPos := ClockMs(barAt(t).Time)
			r.Backend = firstFrame(t, func(f Frame) bool {
				return f.Event == "playback:state" && f.D.ProgressMs != nil && abs64(*f.D.ProgressMs-was) > 4000
			})
			r.UI = firstSample(t, func(x Sample) bool {
				c := ClockMs(x.Time)
				return c.OK && barPos.OK && abs64(c.V-barPos.V) > 4000
			})
		case "volume":
			want := s.Arg.V
			r.Backend = &Reaction{At: t, By: "volume:local"}
			r.UI = firstSample(t, func(x Sample) bool { return x.Volume != nil && int64(*x.Volume) == want })
			// Measured across itself: 400ms ending at the change against
			// 400ms from 200ms after it. The guard covers the device queue
			// the gain is applied in front of; wider windows drift into the
			// music's own dynamics.
			pre, post := BandDB(rms, t-400, t), BandDB(rms, t+200, t+600)
			if prevVol.OK && pre.N > 0 && post.N > 0 && finiteDB(pre.DB) && finiteDB(post.DB) {
				vs := &VolumeStep{From: prevVol.V, To: want, MeasuredDB: round2(post.DB - pre.DB)}
				if prevVol.V > 0 && want > 0 {
					vs.PredictedDB = Some(int64(math.Round(2000 * math.Log10(float64(want)/float64(prevVol.V)))))
				}
				r.Volume = vs
			}
			prevVol = Some(want)
		}
		// The settled part of a dwell, skipping the head where the command
		// lands: 1.5s normally, less on a deliberately short one, so a
		// short step still reports something.
		stop := next - 200
		lead := int64(math.Min(1500, math.Max(300, float64(stop-t)*0.4)))
		r.Audio = BandDB(rms, t+lead, stop)
		r.Audio.FromMs, r.Audio.WindowMs = lead, stop-t-lead
		rows = append(rows, r)
	}
	return rows
}

func finiteDB(db float64) bool { return !math.IsInf(db, 0) && !math.IsNaN(db) }
func round2(x float64) float64 { return math.Round(x*100) / 100 }

// ControlReading is the negative control read across the channels: the
// app silencing its own pipeline (volume 0) while the backend and the bar
// still say playing. Channels 1 and 2 pass a silent pipeline; only the
// audio catches it, or the audio isn't measuring this app.
type ControlReading struct {
	Ran            bool
	PlayingFrames  int
	StateFrames    int
	Progressed     bool
	PlayingSamples int
	Samples        int
	Audio          Band
	Caught         bool
}

// ReadTransportControl reads the first volume-0 step.
func ReadTransportControl(rows []Row, frames []Frame, samples []Sample, rms []RMS, end int64) ControlReading {
	for i, r := range rows {
		if r.Step.Name != "volume" || r.Step.Arg.V != 0 {
			continue
		}
		stop := end
		if i+1 < len(rows) {
			stop = rows[i+1].Step.T
		}
		from, to := r.Step.T+1500, stop-200
		c := ControlReading{Ran: true, Audio: BandDB(rms, from, to)}
		var first, last *int64
		for _, f := range frames {
			if f.Event != "playback:state" || f.T < from || f.T >= to {
				continue
			}
			c.StateFrames++
			if f.D.IsPlaying != nil && *f.D.IsPlaying {
				c.PlayingFrames++
			}
			if f.D.ProgressMs != nil {
				p := *f.D.ProgressMs
				if first == nil {
					first = &p
				}
				last = &p
			}
		}
		c.Progressed = first != nil && last != nil && *last > *first
		for _, s := range samples {
			if s.T >= from && s.T < to {
				c.Samples++
				if s.Play == "Pause" {
					c.PlayingSamples++
				}
			}
		}
		c.Caught = c.Audio.N > 0 && !audible(c.Audio.DB)
		return c
	}
	return ControlReading{}
}

// Rung is one rung of the volume ladder, from its settled dwell.
type Rung struct {
	Volume      int64
	DB          float64
	DeltaDB     Opt100
	PredictedDB Opt100
}

// Ladder reads the rungs inside the "ladder" phase, rung to rung, from
// each settled dwell rather than the 800ms straddle, which is at the
// mercy of the music in those 800ms.
func Ladder(rows []Row, ladder Phase) []Rung {
	var out []Rung
	for _, r := range rows {
		if r.Step.Name != "volume" || r.Step.T < ladder.From || r.Step.T > ladder.To || r.Step.Arg.V <= 0 {
			continue
		}
		g := Rung{Volume: r.Step.Arg.V, DB: r.Audio.DB}
		if n := len(out); n > 0 && finiteDB(g.DB) && finiteDB(out[n-1].DB) {
			g.DeltaDB = Some(int64(math.Round((g.DB - out[n-1].DB) * 100)))
			g.PredictedDB = Some(int64(math.Round(2000 * math.Log10(float64(g.Volume)/float64(out[n-1].Volume)))))
		}
		out = append(out, g)
	}
	return out
}

// medianSpread is the median and range of xs, in dB.
func medianSpread(xs []float64) (med, lo, hi float64) {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	return s[len(s)/2], s[0], s[len(s)-1]
}

// TransportVerdict is C-1 decided.
type TransportVerdict struct {
	Pass    bool
	Why     []string
	Rows    []Row
	Control ControlReading
	Rungs   []Rung
}

// ReactWithinMs is the slowest a channel may be and still count as having
// reflected a step "within one event round-trip": the poll is 2s, and the
// window draws within a frame of hearing.
const ReactWithinMs = 5000

// clicked are the steps a person makes in the window; each must be there.
var clicked = []string{"pause", "play", "next", "previous", "seek"}

// DecideTransport decides C-1 from the rows.
func DecideTransport(lg *Log, rms []RMS, phases []Phase, end int64) TransportVerdict {
	rows := RowsOf(TransportSteps(lg), lg.Frames, lg.Samples, rms, end)
	v := TransportVerdict{Rows: rows, Control: ReadTransportControl(rows, lg.Frames, lg.Samples, rms, end)}
	for _, p := range phases {
		if p.Name == "ladder" {
			v.Rungs = Ladder(rows, p)
		}
	}
	fail := func(f string, a ...any) { v.Why = append(v.Why, fmt.Sprintf(f, a...)) }
	if len(rms) == 0 {
		fail("no PCM windows: the audio channel did not run, and C-1 forbids a pass on a silent pipeline")
	}
	for _, name := range clicked {
		var r *Row
		for i := range rows {
			if rows[i].Step.Name == name {
				r = &rows[i]
				break
			}
		}
		switch {
		case r == nil:
			fail("%s was never clicked", name)
		case r.Step.Err != "":
			fail("%s failed: %s", name, r.Step.Err)
		case r.Backend == nil || r.Backend.Dt > ReactWithinMs:
			fail("%s: the backend never reported it within %s", name, s1(ReactWithinMs))
		case r.UI == nil || r.UI.Dt > ReactWithinMs:
			fail("%s: the bar never showed it within %s", name, s1(ReactWithinMs))
		case name == "pause" && r.Audio.N > 0 && audible(r.Audio.DB):
			fail("pause: the audio kept playing (%.1f dB settled)", r.Audio.DB)
		case name == "play" && r.Audio.N > 0 && !audible(r.Audio.DB):
			fail("play: the audio stayed silent")
		}
	}
	switch c := v.Control; {
	case !c.Ran:
		fail("the silence control (volume 0) never ran")
	case !c.Caught:
		fail("the silence control: the audio did NOT go silent — the capture is not measuring this app")
	case c.PlayingFrames == 0 || c.PlayingSamples == 0:
		fail("the silence control: the backend or the bar stopped saying playing, so it proves nothing about the audio channel")
	}
	var errs []float64
	for _, r := range rows {
		if r.Volume != nil && r.Volume.PredictedDB.OK {
			pred := float64(r.Volume.PredictedDB.V) / 100
			if math.Signbit(r.Volume.MeasuredDB) != math.Signbit(pred) {
				fail("volume %d -> %d moved the level %.2f dB, against a predicted %.2f", r.Volume.From, r.Volume.To, r.Volume.MeasuredDB, pred)
			}
		}
	}
	for _, g := range v.Rungs {
		if g.DeltaDB.OK {
			errs = append(errs, float64(g.DeltaDB.V-g.PredictedDB.V)/100)
		}
	}
	if len(errs) > 0 {
		if med, _, _ := medianSpread(errs); math.Abs(med) > 3 {
			fail("the volume ladder's error median is %.2f dB; a linear gain predicts it within a few dB", med)
		}
	} else {
		fail("no volume ladder to measure the gain against")
	}
	v.Pass = len(v.Why) == 0
	return v
}

func fmtDB(db float64) string {
	switch {
	case math.IsNaN(db):
		return "--"
	case math.IsInf(db, -1):
		return "-inf"
	}
	return fmt.Sprintf("%.1f", db)
}

// Render is the table and the blocks under it.
func (v TransportVerdict) Render(t0 int64) string {
	var b strings.Builder
	fmt.Fprintln(&b, "step                   at     backend          ui   settled RMS      peak")
	for _, r := range v.Rows {
		be, ui := "--", "--"
		if r.Step.Err != "" {
			be = "ERROR"
		}
		if r.Backend != nil {
			be = fmt.Sprintf("+%dms", r.Backend.Dt)
		}
		if r.UI != nil {
			ui = fmt.Sprintf("+%dms", r.UI.Dt)
		}
		name := r.Step.Name
		if r.Step.Arg.OK {
			name += fmt.Sprintf(" %d", r.Step.Arg.V)
		}
		fmt.Fprintf(&b, "%-18s %8.2fs %11s %11s %10s dB %7s dB\n", name, float64(r.Step.T-t0)/1000, be, ui, fmtDB(r.Audio.DB), fmtDB(r.Audio.Peak))
	}
	if c := v.Control; c.Ran {
		fmt.Fprintln(&b, "\nnegative control — the app silences its own pipeline with volume 0:")
		fmt.Fprintf(&b, "  channel 1 (backend)   %d/%d playback:state say is_playing, progress still advancing: %v\n", c.PlayingFrames, c.StateFrames, c.Progressed)
		fmt.Fprintf(&b, "  channel 2 (the bar)   %d/%d samples still show Pause, i.e. \"playing\"\n", c.PlayingSamples, c.Samples)
		fmt.Fprintf(&b, "  channel 3 (the PCM)   %s dB across %d windows\n", fmtDB(c.Audio.DB), c.Audio.N)
		word := "DID NOT CATCH IT — the audio channel is not measuring this app"
		if c.Caught {
			word = "CATCHES it"
		}
		fmt.Fprintf(&b, "  channels 1 and 2 pass a silent pipeline; channel 3 %s\n", word)
	}
	if len(v.Rungs) > 1 {
		fmt.Fprintln(&b, "\nvolume ladder (each rung's settled dwell, rung to rung):")
		var errs []float64
		for _, g := range v.Rungs {
			line := fmt.Sprintf("  %3d%%  %7s dB", g.Volume, fmtDB(g.DB))
			if g.DeltaDB.OK {
				d, p := float64(g.DeltaDB.V)/100, float64(g.PredictedDB.V)/100
				errs = append(errs, d-p)
				line += fmt.Sprintf("   delta %7.2f dB   predicted %7.2f dB   error %6.2f dB", d, p, d-p)
			}
			fmt.Fprintln(&b, line)
		}
		if len(errs) > 0 {
			med, lo, hi := medianSpread(errs)
			fmt.Fprintf(&b, "  %d rung transitions, error median %.2f dB, spread %.2f .. %.2f dB\n", len(errs), med, lo, hi)
		}
	}
	var vs []float64
	for _, r := range v.Rows {
		if r.Volume != nil && r.Volume.PredictedDB.OK {
			if len(vs) == 0 {
				fmt.Fprintln(&b, "\nvolume steps (400ms either side of the change):")
			}
			p := float64(r.Volume.PredictedDB.V) / 100
			vs = append(vs, r.Volume.MeasuredDB-p)
			fmt.Fprintf(&b, "  %3d -> %3d   measured %7.2f dB   linear-gain prediction %7.2f dB   error %6.2f dB\n", r.Volume.From, r.Volume.To, r.Volume.MeasuredDB, p, r.Volume.MeasuredDB-p)
		}
	}
	if len(vs) > 0 {
		med, lo, hi := medianSpread(vs)
		fmt.Fprintf(&b, "  %d steps, error median %.2f dB, spread %.2f .. %.2f dB\n", len(vs), med, lo, hi)
	}
	return b.String()
}

// jsonDB is a level JSON can carry: null for silence or no reading.
func jsonDB(db float64) *float64 {
	if !finiteDB(db) {
		return nil
	}
	r := round2(db)
	return &r
}

// MarshalJSON writes silence and "no windows" as null: JSON has no -Inf.
func (b Band) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		DB       *float64 `json:"db"`
		N        int      `json:"n"`
		Peak     *float64 `json:"peak"`
		FromMs   int64    `json:"from_ms,omitempty"`
		WindowMs int64    `json:"window_ms,omitempty"`
	}{jsonDB(b.DB), b.N, jsonDB(b.Peak), b.FromMs, b.WindowMs})
}

// MarshalJSON writes a rung's level as Band does.
func (g Rung) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Volume      int64    `json:"volume"`
		DB          *float64 `json:"db"`
		DeltaDB     Opt100   `json:"delta_db_x100"`
		PredictedDB Opt100   `json:"predicted_db_x100"`
	}{g.Volume, jsonDB(g.DB), g.DeltaDB, g.PredictedDB})
}
