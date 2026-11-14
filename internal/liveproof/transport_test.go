package liveproof

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// transport-verify.mjs had no tests; these are its first. A synthetic C-1
// run in which everything works, and one red per thing the verdict exists
// to catch.

type tpRun struct {
	lg     *Log
	rms    []RMS
	phases []Phase
	end    int64
}

// tpGood is the sequence the run script asks for, every channel reacting
// as a working build does.
func tpGood() tpRun {
	type ev struct {
		t       int64
		track   string
		dur     int64
		pos     int64 // progress at t
		playing bool
	}
	// The playback timeline the backend reports.
	timeline := []ev{
		{0, "Track A", 240_000, 30_000, true},
		{10_050, "Track A", 240_000, 40_050, false}, // pause
		{18_050, "Track A", 240_000, 40_050, true},  // play
		{26_600, "Track B", 200_000, 0, true},       // next
		{34_500, "Track B", 200_000, 0, true},       // previous: restart
		{35_700, "Track A", 240_000, 0, true},       // previous again: back
		{43_400, "Track A", 240_000, 120_000, true}, // seek
	}
	at := func(t int64) (ev, int64) {
		cur := timeline[0]
		for _, e := range timeline {
			if e.t <= t {
				cur = e
			}
		}
		pos := cur.pos
		if cur.playing {
			pos += t - cur.t
		}
		return cur, pos
	}
	lg := &Log{}
	cmd := func(t int64, name string, arg ...int64) {
		c := CmdAt{T: t, Cmd: Cmd{Name: name, Ms: 40}}
		if len(arg) > 0 {
			c.Arg = &arg[0]
		}
		lg.Cmds = append(lg.Cmds, c)
	}
	cmd(10_000, "pause")
	cmd(18_000, "resume")
	cmd(26_000, "next")
	cmd(34_000, "previous")
	cmd(35_200, "previous")
	cmd(43_000, "seek", 120_000)
	lg.Frames = append(lg.Frames, Frame{T: 10_050, Event: "player:paused"}, Frame{T: 18_050, Event: "player:playing"})
	for t := int64(0); t <= 75_000; t += 2000 {
		e, pos := at(t)
		lg.Frames = append(lg.Frames, playing(t, e.track, pos, e.playing))
		lg.Frames[len(lg.Frames)-1].D.Item.DurationMs = e.dur
	}
	for _, e := range timeline[1:] {
		lg.Frames = append(lg.Frames, playing(e.t, e.track, e.pos, e.playing))
	}
	volumes := []struct{ t, v int64 }{{2_000, 100}, {51_000, 20}, {54_000, 100}, {57_000, 20}, {60_000, 100}, {63_000, 0}, {70_000, 100}}
	volAt := func(t int64) int64 {
		v := int64(64)
		for _, x := range volumes {
			if x.t <= t {
				v = x.v
			}
		}
		return v
	}
	for _, x := range volumes {
		lg.Frames = append(lg.Frames, vol(x.t, x.v))
	}
	lg.Frames = byT(lg.Frames, func(f Frame) int64 { return f.T })
	for t := int64(0); t <= 75_000; t += 500 {
		e, pos := at(t - 300) // the bar draws a frame after the event
		v := int(volAt(t - 300))
		label := "Resume"
		if e.playing {
			label = "Pause"
		}
		lg.Samples = append(lg.Samples, Sample{T: t, UI: UI{Frame: t, Title: e.track, Play: label, Volume: &v,
			Time: fmt.Sprintf("%d:%02d / %d:%02d", pos/60000, pos/1000%60, e.dur/60000, e.dur/1000%60)}})
	}
	var rms []RMS
	for t := int64(0); t <= 75_000; t += 100 {
		e, _ := at(t - 100)
		v := volAt(t - 100)
		db := math.Inf(-1)
		if e.playing && v > 0 {
			db = -20 + 20*math.Log10(float64(v)/100) + 0.5*math.Sin(float64(t)/700)
		}
		rms = append(rms, RMS{t, db})
	}
	return tpRun{lg: lg, rms: rms, phases: []Phase{{Name: "ladder", From: 50_000, To: 62_000}}, end: 75_000}
}

func (r tpRun) decide() TransportVerdict { return DecideTransport(r.lg, r.rms, r.phases, r.end) }

func TestTransportGreen(t *testing.T) {
	v := tpGood().decide()
	if !v.Pass {
		t.Fatalf("a working run fails: %v\n%s", v.Why, v.Render(0))
	}
	names := []string{}
	for _, r := range v.Rows {
		names = append(names, r.Step.Name)
	}
	if got := strings.Join(names, " "); got != "volume pause play next previous previous seek volume volume volume volume volume volume" {
		t.Errorf("steps %q", got)
	}
	// Each reaction comes after its click and within a poll: a bar that
	// already read "Pause" before Play was clicked has shown nothing.
	for _, r := range v.Rows {
		if r.Step.Name == "volume" {
			continue
		}
		if r.Backend == nil || r.UI == nil || r.Backend.Dt < 0 || r.Backend.Dt > 2100 || r.UI.Dt < 0 || r.UI.Dt > 1000 {
			t.Errorf("%s at %d: backend %+v ui %+v", r.Step.Name, r.Step.T, r.Backend, r.UI)
		}
	}
	if !v.Control.Caught || v.Control.PlayingFrames == 0 || !v.Control.Progressed {
		t.Errorf("control %+v", v.Control)
	}
	if len(v.Rungs) != 4 {
		t.Fatalf("rungs %+v", v.Rungs)
	}
	for _, g := range v.Rungs[1:] {
		if math.Abs(float64(g.DeltaDB.V-g.PredictedDB.V)/100) > 1.0 {
			t.Errorf("rung %+v: a linear gain off by more than the music's wobble", g)
		}
	}
	// 100 -> 20 is -13.98 dB, which the straddle measures.
	for _, r := range v.Rows {
		if r.Volume != nil && r.Volume.From == 100 && r.Volume.To == 20 && (r.Volume.PredictedDB.V != -1398 || math.Abs(r.Volume.MeasuredDB - -13.98) > 1) {
			t.Errorf("100 -> 20: %+v", r.Volume)
		}
	}
	out := v.Render(0)
	for _, want := range []string{"channel 3 CATCHES it", "3 rung transitions", "volume steps"} {
		if !strings.Contains(out, want) {
			t.Errorf("render lacks %q:\n%s", want, out)
		}
	}
}

func TestTransportRed(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(r *tpRun)
		want   string
	}{
		{"a silent pipeline cannot pass: no PCM at all", func(r *tpRun) { r.rms = nil }, "no PCM windows"},
		{"a control never clicked", func(r *tpRun) {
			var keep []CmdAt
			for _, c := range r.lg.Cmds {
				if c.Name != "seek" {
					keep = append(keep, c)
				}
			}
			r.lg.Cmds = keep
		}, "seek was never clicked"},
		{"a click that failed", func(r *tpRun) { r.lg.Cmds[0].Err = "403 Restriction violated" }, "pause failed"},
		{"a bar that never showed the pause", func(r *tpRun) {
			for i := range r.lg.Samples {
				r.lg.Samples[i].Play = "Pause"
			}
		}, "pause: the bar never showed it"},
		{"a backend that never said it paused", func(r *tpRun) {
			var keep []Frame
			for _, f := range r.lg.Frames {
				if f.Event != "player:paused" && !(f.Event == "playback:state" && f.D.IsPlaying != nil && !*f.D.IsPlaying) {
					keep = append(keep, f)
				}
			}
			r.lg.Frames = keep
		}, "pause: the backend never reported it"},
		{"audio that kept playing through the pause", func(r *tpRun) {
			for i, x := range r.rms {
				if x.T > 10_000 && x.T < 18_000 {
					r.rms[i].DB = -20
				}
			}
		}, "pause: the audio kept playing"},
		{"a capture that does not hear the app: volume 0 is not silent", func(r *tpRun) {
			for i, x := range r.rms {
				if x.T > 63_000 && x.T < 70_000 {
					r.rms[i].DB = -20
				}
			}
		}, "the capture is not measuring this app"},
		{"a control that ran while the bar said paused proves nothing", func(r *tpRun) {
			for i, s := range r.lg.Samples {
				if s.T > 63_000 && s.T < 70_000 {
					r.lg.Samples[i].Play = "Resume"
				}
			}
		}, "proves nothing"},
		{"volume that changes nothing in the audio", func(r *tpRun) {
			for i, x := range r.rms {
				if x.T > 50_000 && x.T < 63_000 {
					r.rms[i].DB = -20
				}
			}
		}, "error median"},
		{"no ladder phase", func(r *tpRun) { r.phases = nil }, "no volume ladder"},
		{"no silence control", func(r *tpRun) {
			var keep []Frame
			for _, f := range r.lg.Frames {
				if !(f.Event == "volume:local" && *f.Num == 0) {
					keep = append(keep, f)
				}
			}
			r.lg.Frames = keep
		}, "never ran"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := tpGood()
			tc.mutate(&r)
			v := r.decide()
			if v.Pass || !strings.Contains(strings.Join(v.Why, "; "), tc.want) {
				t.Errorf("pass=%v why=%v, want %q", v.Pass, v.Why, tc.want)
			}
		})
	}
}

func TestVolumeEventsGroupIntoSteps(t *testing.T) {
	// A slider drag: many events 50ms apart are one step, ending where the
	// drag did; a pause between them starts another.
	lg := &Log{Frames: []Frame{vol(1000, 90), vol(1050, 80), vol(1100, 60), vol(1150, 40), vol(2000, 0)}}
	st := TransportSteps(lg)
	if len(st) != 2 || st[0].Arg != Some(40) || st[0].T != 1000 || st[1].Arg != Some(0) {
		t.Errorf("%+v", st)
	}
}

func TestClockMs(t *testing.T) {
	for in, want := range map[string]Opt{"1:12 / 3:30": Some(72_000), "12:05 / 20:00": Some(725_000), "--:-- / 3:30": None, "": None} {
		if got := ClockMs(in); got != want {
			t.Errorf("%q: %+v", in, got)
		}
	}
}

func TestBandDBIsMeanPowerNotMeanDecibels(t *testing.T) {
	// One silent window must not drag a loud second to -Inf.
	rms := []RMS{{0, -20}, {100, math.Inf(-1)}}
	if b := BandDB(rms, 0, 200); b.N != 2 || math.Abs(b.DB-(-20-10*math.Log10(2))) > 1e-9 {
		t.Errorf("%+v", b)
	}
	if b := BandDB(rms, 100, 200); !math.IsInf(b.DB, -1) {
		t.Errorf("all silent: %+v", b)
	}
	if b := BandDB(rms, 500, 600); b.N != 0 || !math.IsNaN(b.DB) {
		t.Errorf("no windows: %+v", b)
	}
}
