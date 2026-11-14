package liveproof

import (
	"bytes"
	"encoding/binary"
	"math"
	"reflect"
	"testing"
)

// Ported from soak-rms.test.mjs: the arithmetic of the audio tripwire,
// against signals whose answer is known in closed form. A full-scale sine
// is RMS 1/sqrt(2), -3.01 dBFS; half scale is 6.02 dB down. Digital silence
// has no logarithm and must come back as null, not 0 and not a very small
// number. (scripts/audio-probe-selftest.sh proves the route.)

func pcm(seconds, amplitude float64) []byte {
	const rate, freq = 48000, 440
	n := int(math.Round(seconds * rate))
	buf := make([]byte, n*4)
	for i := 0; i < n; i++ {
		v := int16(math.Round(amplitude * 32767 * math.Sin(2*math.Pi*freq*float64(i)/rate)))
		binary.LittleEndian.PutUint16(buf[i*4:], uint16(v))
		binary.LittleEndian.PutUint16(buf[i*4+2:], uint16(v))
	}
	return buf
}

func windows(t *testing.T, in []byte, t0 int64) []RMSLine {
	t.Helper()
	var out bytes.Buffer
	if err := WriteRMS(bytes.NewReader(in), &out, t0, 48000, 2, 100); err != nil {
		t.Fatal(err)
	}
	var ls []RMSLine
	for _, r := range ReadRMSLines(&out) {
		l := RMSLine{T: r.T}
		if !math.IsInf(r.DB, -1) {
			db := r.DB
			l.DB = &db
		}
		ls = append(ls, l)
	}
	return ls
}

func TestAFullScaleToneReadsMinus3dBFS(t *testing.T) {
	out := windows(t, pcm(1, 1), 1_000_000)
	if len(out) != 10 {
		t.Fatalf("%d windows in one second", len(out))
	}
	for _, w := range out {
		if w.DB == nil || math.Abs(*w.DB - -3.01) > 0.1 {
			t.Errorf("got %v", w.DB)
		}
	}
}

func TestHalfScaleIsSixDBDown(t *testing.T) {
	full, half := windows(t, pcm(0.5, 1), 0), windows(t, pcm(0.5, 0.5), 0)
	if d := *half[2].DB - *full[2].DB; math.Abs(d - -6.02) > 0.1 {
		t.Errorf("expected -6.02 dB, got %.2f", d)
	}
}

func TestDigitalSilenceIsNullNotANumber(t *testing.T) {
	out := windows(t, pcm(0.3, 0), 0)
	if len(out) != 3 {
		t.Fatalf("%d windows", len(out))
	}
	for _, w := range out {
		if w.DB != nil {
			t.Errorf("silence read %v", *w.DB)
		}
	}
}

// Timestamps come from the sample count, so they are evenly spaced
// whatever the pipe's timing, and a transition lands where it was put.
func TestWindowTimesComeFromTheSampleCount(t *testing.T) {
	const t0 = 1789800000000
	out := windows(t, append(pcm(0.5, 1), pcm(0.5, 0)...), t0)
	var got []int64
	for _, w := range out {
		got = append(got, w.T-t0)
	}
	if !reflect.DeepEqual(got, []int64{0, 100, 200, 300, 400, 500, 600, 700, 800, 900}) {
		t.Errorf("%v", got)
	}
	if out[4].DB == nil || out[5].DB != nil {
		t.Errorf("the transition moved: %v %v", out[4].DB, out[5].DB)
	}
}

func TestAWindowIsOnlyWrittenWhenAWholeOneHasArrived(t *testing.T) {
	if n := len(windows(t, pcm(0.15, 1), 0)); n != 1 {
		t.Errorf("150ms gave %d windows", n)
	}
}

// rms.txt is ffmpeg's ametadata dump of the finished wav, the
// authoritative channel.
func TestParseFFmpegRMS(t *testing.T) {
	text := "frame:0    pts:0       pts_time:0\nlavfi.astats.Overall.RMS_level=-23.45\n" +
		"frame:1    pts:4800    pts_time:0.1\nlavfi.astats.Overall.RMS_level=-inf\n" +
		"frame:2    pts:9600    pts_time:0.2\n" // torn: no level
	got := ParseFFmpegRMS(text, 5000)
	if len(got) != 2 || got[0] != (RMS{5000, -23.45}) || got[1].T != 5100 || !math.IsInf(got[1].DB, -1) {
		t.Errorf("%+v", got)
	}
}

func TestCrossCheckRecorders(t *testing.T) {
	var a, b []RMS
	for i := int64(0); i < 200; i++ {
		db := -20.0
		if i%50 == 0 {
			db = math.Inf(-1)
		}
		a = append(a, RMS{i * 100, db})
		b = append(b, RMS{i*100 + 3, db + 1}) // a few ms apart, 1 dB off
	}
	if c := CrossCheckRecorders(a, b); !c.OK || c.N != 200 || c.BothSilent != 4 {
		t.Errorf("agreeing recorders: %+v", c)
	}
	// One recorder hears silence for a third of the run.
	for i := range b[:70] {
		b[i].DB = math.Inf(-1)
	}
	if c := CrossCheckRecorders(a, b); c.OK || len(c.Disagree) == 0 {
		t.Errorf("disagreeing recorders passed: %+v", c)
	}
	if c := CrossCheckRecorders(a, nil); c.OK || c.Why == "" {
		t.Errorf("one recorder empty: %+v", c)
	}
	// A short overlap is not enough to vouch for anything.
	if c := CrossCheckRecorders(a[:50], a[:50]); c.OK {
		t.Errorf("50 windows vouched: %+v", c)
	}
}

func vol(t, v int64) Frame { return Frame{T: t, Event: "volume:local", Num: &v} }

func TestReadControl(t *testing.T) {
	p := Phase{Name: "control-open", From: 0, To: 20_000}
	var rms []RMS
	tone := func(from, to int64, db float64) {
		for t := from; t < to; t += 100 {
			rms = append(rms, RMS{t, db})
		}
	}
	tone(0, 1_000, -20)
	tone(1_000, 9_300, math.Inf(-1)) // the device queue drains within 300ms
	tone(9_300, 20_000, -20)
	frames := []Frame{vol(900, 0), vol(9_000, 100)}
	c := ReadControl("open", p, frames, rms)
	if !c.Ran || !c.Pass || c.MutedAudible != 0 || c.MutedWindows < 50 || c.RestoredWindows < 80 {
		t.Errorf("a clean control: %+v", c)
	}

	// The recorder is listening to something else: volume 0 changes nothing.
	var deaf []RMS
	for t := int64(0); t < 20_000; t += 100 {
		deaf = append(deaf, RMS{t, -20})
	}
	if c := ReadControl("open", p, frames, deaf); !c.Ran || c.Pass || c.MutedAudible == 0 {
		t.Errorf("a recorder that never went silent passed: %+v", c)
	}
	// Silenced and never restored: audio channel dead after, not proven.
	var dead []RMS
	for t := int64(0); t < 20_000; t += 100 {
		dead = append(dead, RMS{t, math.Inf(-1)})
	}
	if c := ReadControl("open", p, frames, dead); c.Pass {
		t.Errorf("a control that never came back passed: %+v", c)
	}
	// No volume 0 in the phase: the control did not run.
	if c := ReadControl("open", p, []Frame{vol(30_000, 0), vol(40_000, 100)}, rms); c.Ran || c.Pass {
		t.Errorf("a control outside its phase ran: %+v", c)
	}
}
