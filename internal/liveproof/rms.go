package liveproof

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The audio channel: what came out of the audio device, captured by parec
// on a null sink's monitor with the app's stream moved onto it, and reduced
// to dBFS RMS per 100 ms window. No aria.fm code touches it, which is the
// point: the app's idea of playing can diverge from the speaker's. Ported
// from soak-rms.mjs and soak-verify.mjs.

// RMS is one window: its start, and its level in dBFS. Digital silence is
// -Inf: a silent window must not average like a quiet one.
type RMS struct {
	T  int64
	DB float64
}

// SilentDB is digital silence over a 100 ms window. The null sink monitor
// reads -inf when the app writes nothing or zeros (volume 0); real audio
// essentially never drops below -80 dB in 100 ms (the quietest measured
// dwell was -46.3 dB at 20% volume).
const SilentDB = -80.0

// audible is the one test of a window: -Inf and NaN are both not above.
func audible(db float64) bool { return db > SilentDB }

// RMSLine is a window as `live-proof rms` writes it: db is null for
// digital silence, which JSON cannot hold as -Inf.
type RMSLine struct {
	T  int64    `json:"t"`
	DB *float64 `json:"db"`
	W  int64    `json:"w"`
}

// WriteRMS reads raw s16le PCM from r and writes one RMSLine per window to
// w as each completes. A window's time is t0 plus the samples consumed
// before it, not the clock: a pipe read can be late, a window's place in
// the recording can't. The tail short of a window is never written.
func WriteRMS(r io.Reader, w io.Writer, t0 int64, rate, channels, windowMs int) error {
	frames := rate * windowMs / 1000
	win := make([]byte, frames*2*channels)
	enc := json.NewEncoder(w)
	for n := int64(0); ; n++ {
		if _, err := io.ReadFull(r, win); err != nil {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				return nil
			}
			return err
		}
		var acc float64
		for i := 0; i < len(win); i += 2 {
			v := float64(int16(binary.LittleEndian.Uint16(win[i:]))) / 32768
			acc += v * v
		}
		l := RMSLine{T: t0 + int64(math.Round(float64(n*int64(frames)*1000)/float64(rate))), W: n}
		if rms := math.Sqrt(acc / float64(len(win)/2)); rms > 0 {
			db := math.Round(20*math.Log10(rms)*100) / 100
			l.DB = &db
		}
		if err := enc.Encode(l); err != nil {
			return err
		}
		if f, ok := w.(interface{ Flush() error }); ok {
			_ = f.Flush()
		}
	}
}

// ReadRMSLines reads `live-proof rms` output; a torn last line is skipped.
func ReadRMSLines(r io.Reader) []RMS {
	var out []RMS
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		var l RMSLine
		if json.Unmarshal(sc.Bytes(), &l) != nil {
			continue
		}
		db := math.Inf(-1)
		if l.DB != nil {
			db = *l.DB
		}
		out = append(out, RMS{T: l.T, DB: db})
	}
	return out
}

var (
	ptsTime  = regexp.MustCompile(`pts_time:([\d.]+)`)
	rmsLevel = regexp.MustCompile(`RMS_level=(-?[\d.]+|-inf)`)
)

// ParseFFmpegRMS reads ffmpeg's ametadata dump (alternating "frame:N
// pts_time:T" and "lavfi.astats.Overall.RMS_level=X" lines, one pair per
// window) into windows timed from t0, the instant the capture started.
func ParseFFmpegRMS(text string, t0 int64) []RMS {
	var out []RMS
	var at float64
	have := false
	for _, l := range strings.Split(text, "\n") {
		if m := ptsTime.FindStringSubmatch(l); m != nil {
			at, _ = strconv.ParseFloat(m[1], 64)
			have = true
			continue
		}
		if m := rmsLevel.FindStringSubmatch(l); m != nil && have {
			db := math.Inf(-1)
			if m[1] != "-inf" {
				db, _ = strconv.ParseFloat(m[1], 64)
			}
			out = append(out, RMS{T: t0 + int64(math.Round(at*1000)), DB: db})
			have = false
		}
	}
	return out
}

func sortedRMS(rms []RMS) []RMS {
	s := append([]RMS(nil), rms...)
	sort.SliceStable(s, func(i, j int) bool { return s[i].T < s[j].T })
	return s
}

// AudioGapMs is the largest gap in the PCM record that still counts as
// continuous coverage: parec writes steadily, so a longer one means the
// recorder was not running, not that the app was quiet.
const AudioGapMs = 2000

// AudioCoverage is where the recorder was demonstrably producing windows,
// so a dead recorder can't read as a silent app. Each span runs windowMs
// past its last window.
func AudioCoverage(rms []RMS, windowMs, maxGapMs int64) []Span {
	s := sortedRMS(rms)
	if len(s) == 0 {
		return nil
	}
	var out []Span
	from, prev := s[0].T, s[0].T
	for _, r := range s[1:] {
		if r.T-prev > maxGapMs {
			out = append(out, Span{from, prev + windowMs})
			from = r.T
		}
		prev = r.T
	}
	return MergeSpans(append(out, Span{from, prev + windowMs}))
}

// SilentSpans are the digital silences in the PCM record; only meaningful
// inside AudioCoverage.
func SilentSpans(rms []RMS, windowMs int64) []Span {
	var out []Span
	var from, prev int64
	open := false
	for _, r := range sortedRMS(rms) {
		quiet := !audible(r.DB)
		if quiet && !open {
			from, open = r.T, true
		}
		if !quiet && open {
			out = append(out, Span{from, prev + windowMs})
			open = false
		}
		prev = r.T
	}
	if open {
		out = append(out, Span{from, prev + windowMs})
	}
	return MergeSpans(out)
}

// CrossCheck compares the two recorders on one monitor, window by window:
// they agree when both are silent, or both audible within 6 dB. A soak
// whose two independent instruments disagree says so rather than picking
// one.
type CrossCheck struct {
	OK         bool    `json:"ok"`
	Why        string  `json:"why,omitempty"`
	N          int     `json:"n"`
	Agree      int     `json:"agree"`
	BothSilent int     `json:"both_silent"`
	Ratio      float64 `json:"ratio"`
	Disagree   []RMS2  `json:"disagree,omitempty"`
}

// RMS2 is one window the two recorders read differently.
type RMS2 struct {
	T    int64   `json:"t"`
	Wav  float64 `json:"wav"`
	Live float64 `json:"live"`
}

// CrossCheckRecorders aligns a and b on 100 ms buckets.
func CrossCheckRecorders(a, b []RMS) CrossCheck {
	if len(a) == 0 || len(b) == 0 {
		return CrossCheck{Why: "one of the two recorders produced nothing"}
	}
	idx := map[int64]float64{}
	for _, r := range b {
		idx[int64(math.Round(float64(r.T)/100))] = r.DB
	}
	var c CrossCheck
	for _, r := range a {
		o, ok := idx[int64(math.Round(float64(r.T)/100))]
		if !ok {
			continue
		}
		c.N++
		aS, bS := !audible(r.DB), !audible(o)
		switch {
		case aS && bS:
			c.BothSilent++
			c.Agree++
		case aS != bS:
			if len(c.Disagree) < 5 {
				c.Disagree = append(c.Disagree, RMS2{r.T, finite(r.DB), finite(o)})
			}
		case math.Abs(r.DB-o) < 6:
			c.Agree++
		default:
			if len(c.Disagree) < 5 {
				c.Disagree = append(c.Disagree, RMS2{r.T, finite(r.DB), finite(o)})
			}
		}
	}
	if c.N > 0 {
		c.Ratio = float64(c.Agree) / float64(c.N)
	}
	c.OK = c.N > 100 && c.Ratio > 0.95
	return c
}

// finite is a dB JSON can carry: silence as -999.
func finite(db float64) float64 {
	if math.IsInf(db, -1) || math.IsNaN(db) {
		return -999
	}
	return db
}

// Control is a negative control: the app silencing its own pipeline
// through a path it ships (volume 0), which the audio channel must see. If
// it doesn't go silent, the recorder isn't listening to this app.
type Control struct {
	Tag             string `json:"tag"`
	Ran             bool   `json:"ran"`
	MutedAt         int64  `json:"muted_at,omitempty"`
	RestoredAt      int64  `json:"restored_at,omitempty"`
	MutedWindows    int    `json:"muted_windows"`
	MutedAudible    int    `json:"muted_audible"`
	RestoredWindows int    `json:"restored_windows"`
	RestoredAudible int    `json:"restored_audible"`
	Pass            bool   `json:"pass"`
}

// ReadControl reads the control in phase p off the volume:local events the
// app emitted: muted from the first volume 0 (after 2s, for the device
// queue to drain) to the next volume above 0, restored from 1.5s after that
// to the end of the phase.
func ReadControl(tag string, p Phase, frames []Frame, rms []RMS) Control {
	c := Control{Tag: tag}
	for _, f := range frames {
		if f.Event != "volume:local" || f.Num == nil || f.T < p.From || f.T > p.To {
			continue
		}
		if *f.Num == 0 && c.MutedAt == 0 {
			c.MutedAt = f.T
		} else if *f.Num > 0 && c.MutedAt != 0 && c.RestoredAt == 0 {
			c.RestoredAt = f.T
		}
	}
	if c.MutedAt == 0 || c.RestoredAt == 0 {
		return c
	}
	c.Ran = true
	for _, r := range rms {
		switch {
		case r.T > c.MutedAt+2000 && r.T < c.RestoredAt:
			c.MutedWindows++
			if audible(r.DB) {
				c.MutedAudible++
			}
		case r.T > c.RestoredAt+1500 && r.T < p.To:
			c.RestoredWindows++
			if audible(r.DB) {
				c.RestoredAudible++
			}
		}
	}
	c.Pass = c.MutedWindows > 20 && c.MutedAudible == 0 &&
		c.RestoredWindows > 20 && float64(c.RestoredAudible) > float64(c.RestoredWindows)*0.5
	return c
}
