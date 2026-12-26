// Package eq implements aria.fm's 10-band parametric equalizer: a cascade of
// RBJ audio-EQ-cookbook peaking biquads at the ISO octave center
// frequencies, applied in-place to interleaved s16le stereo PCM before it
// reaches the audio pipe (internal/audio).
//
// Pure Go, stdlib-only, no platform dependencies — the filter runs
// identically on darwin/linux/windows because it never touches an audio
// API (internal/audio's backends are the only platform layer, downstream
// of this package).
//
// Concurrency: ProcessS16LE runs on the librespot PCM callback thread;
// SetGains runs on whichever goroutine applies the preference (App.SetEQ,
// off the window's main thread). Coefficients are swapped
// atomically per buffer; filter state is only touched by ProcessS16LE and
// is therefore single-threaded by contract (same contract as
// Player.Write, which is the only caller).
package eq

import (
	"encoding/binary"
	"math"
	"sync/atomic"
)

// BandCount is the fixed number of EQ bands. Persisted gains arrays and
// the UI slider row both key off this count.
const BandCount = 10

// BandFrequencies are the ISO octave center frequencies (Hz) of the
// bands, lowest to highest. 31.25/62.5 are the exact octave series
// (1000 * 2^-5 …); players label them "31" and "62".
var BandFrequencies = [BandCount]float64{
	31.25, 62.5, 125, 250, 500, 1000, 2000, 4000, 8000, 16000,
}

// bandQ is the peaking-filter quality factor. At octave spacing, Q = √2
// gives ~1-octave bandwidth per band, so adjacent bands meet near their
// -3 dB points and a flat-topped "all bands +G" setting stays smooth
// instead of rippling.
const bandQ = math.Sqrt2

// MaxGainDB bounds each band's gain. ±12 dB matches common graphic-EQ
// travel and keeps boost-induced clipping a deliberate choice rather
// than an accident.
const MaxGainDB = 12.0

// Preset is a named gain vector (dB per band, ordered like
// BandFrequencies).
type Preset struct {
	Name  string             `json:"name"`
	Gains [BandCount]float64 `json:"gains"`
}

// presets is the canonical preset table. The Go backend owns this list —
// the UI renders whatever GetEQPresets returns, so adding a preset
// is a one-line change here with no UI work. Values follow the classic
// 10-band genre curves (bass/treble shelves with genre-appropriate mid
// contour), scaled to moderate travel.
var presets = []Preset{
	{Name: "flat", Gains: [BandCount]float64{}},
	{Name: "rock", Gains: [BandCount]float64{4, 3, 1, -1, -2, -1, 2, 4, 5, 5}},
	{Name: "pop", Gains: [BandCount]float64{-1, 0, 1, 3, 4, 4, 2, 0, -1, -1}},
	{Name: "dance", Gains: [BandCount]float64{5, 4, 2, 0, -1, -2, -2, -1, 2, 5}},
	{Name: "hip-hop", Gains: [BandCount]float64{6, 5, 2, 1, 0, 0, 1, 0, 2, 3}},
	{Name: "jazz", Gains: [BandCount]float64{3, 2, 1, 2, -1, -1, 0, 1, 2, 3}},
	{Name: "classical", Gains: [BandCount]float64{3, 2, 0, 0, 0, 0, -1, -1, 0, 3}},
	{Name: "bass-boost", Gains: [BandCount]float64{7, 6, 4, 2, 1, 0, 0, 0, 0, 0}},
	{Name: "vocal", Gains: [BandCount]float64{-2, -1, 0, 2, 4, 4, 3, 1, 0, -1}},
}

// Presets returns the canonical preset list ("flat" first).
func Presets() []Preset {
	out := make([]Preset, len(presets))
	copy(out, presets)
	return out
}

// biquad holds normalized Direct-Form-I coefficients (a0 == 1).
type biquad struct {
	b0, b1, b2, a1, a2 float64
}

// biquadState is the per-channel delay line for one biquad.
type biquadState struct {
	x1, x2, y1, y2 float64
}

// config is the immutable coefficient set swapped in atomically.
type config struct {
	coeffs [BandCount]biquad
	active bool // false ⇔ all gains 0 — Process short-circuits
	// makeup scales the cascade's output so a boosted curve cannot exceed
	// full scale. See makeupFor.
	makeup float64
}

// Equalizer is a 10-band peaking EQ over interleaved stereo s16le.
// Construct one per Player; it is safe for one processing goroutine plus
// any number of SetGains callers.
type Equalizer struct {
	sampleRate int
	cfg        atomic.Pointer[config]
	// state[ch][band] — only touched inside ProcessS16LE.
	state [2][BandCount]biquadState
}

// New returns an Equalizer at the given sample rate with flat response
// (bypassed). sampleRate must match the PCM being processed; the
// pipeline is fixed at 44100.
func New(sampleRate int) *Equalizer {
	e := &Equalizer{sampleRate: sampleRate}
	e.SetGains([BandCount]float64{})
	return e
}

// SetGains recomputes band coefficients and swaps them in atomically.
// Gains are clamped to ±MaxGainDB. The swap takes effect on the next
// ProcessS16LE call; in-flight buffers finish with the old curve (a band
// switch mid-stream is inaudible against a buffer boundary).
func (e *Equalizer) SetGains(gains [BandCount]float64) {
	c := &config{}
	for i, g := range gains {
		g = math.Max(-MaxGainDB, math.Min(MaxGainDB, g))
		if g != 0 {
			c.active = true
		}
		c.coeffs[i] = peaking(BandFrequencies[i], g, bandQ, float64(e.sampleRate))
	}
	c.makeup = makeupFor(&c.coeffs, float64(e.sampleRate))
	e.cfg.Store(c)
}

// Curve is gains as SetGains takes them, one for each band and none past
// ±MaxGainDB, with the scale that keeps what they boost from clipping. It is
// for a filter other than this one.
func Curve(gains []float64, sampleRate int) (bands [BandCount]float64, makeup float64) {
	copy(bands[:], gains)
	e := New(sampleRate)
	e.SetGains(bands)
	for i := range bands {
		bands[i] = math.Max(-MaxGainDB, math.Min(MaxGainDB, bands[i]))
	}
	return bands, e.cfg.Load().makeup
}

// Q is every band's quality factor.
const Q = bandQ

// Active reports whether any band has non-zero gain (false = bypass).
func (e *Equalizer) Active() bool {
	return e.cfg.Load().active
}

// peaking computes RBJ-cookbook peaking-EQ coefficients.
//
//	A     = 10^(dB/40)
//	w0    = 2π f0/Fs
//	alpha = sin(w0) / (2Q)
func peaking(f0, gainDB, q, fs float64) biquad {
	if gainDB == 0 {
		// Exact passthrough — keeps a 0 dB band sample-neutral even in
		// the middle of an active cascade.
		return biquad{b0: 1}
	}
	A := math.Pow(10, gainDB/40)
	w0 := 2 * math.Pi * f0 / fs
	alpha := math.Sin(w0) / (2 * q)
	cosw0 := math.Cos(w0)

	a0 := 1 + alpha/A
	return biquad{
		b0: (1 + alpha*A) / a0,
		b1: -2 * cosw0 / a0,
		b2: (1 - alpha*A) / a0,
		a1: -2 * cosw0 / a0,
		a2: (1 - alpha/A) / a0,
	}
}

// ProcessS16LE applies the cascade to buf in place. buf is interleaved
// stereo s16le; any trailing bytes that don't form a complete L/R frame
// (should never happen on the fixed-format pipe) pass through untouched.
//
// Output is trimmed by the cascade's own peak gain first (see makeupFor),
// so a boosting curve cannot drive the signal past full scale; the int16
// clamp is a guard rail, not the normal path (aria.fm-h1td).
func (e *Equalizer) ProcessS16LE(buf []byte) {
	c := e.cfg.Load()
	if !c.active {
		return
	}
	frames := len(buf) / 4
	for f := 0; f < frames; f++ {
		off := f * 4
		l := float64(int16(binary.LittleEndian.Uint16(buf[off:])))
		r := float64(int16(binary.LittleEndian.Uint16(buf[off+2:])))
		l = e.run(c, 0, l) * c.makeup
		r = e.run(c, 1, r) * c.makeup
		binary.LittleEndian.PutUint16(buf[off:], uint16(clamp16(l)))
		binary.LittleEndian.PutUint16(buf[off+2:], uint16(clamp16(r)))
	}
}

// run pushes one sample through the band cascade for channel ch.
func (e *Equalizer) run(c *config, ch int, x float64) float64 {
	for b := 0; b < BandCount; b++ {
		if c.coeffs[b].b0 == 1 && c.coeffs[b].b1 == 0 && c.coeffs[b].b2 == 0 && c.coeffs[b].a1 == 0 && c.coeffs[b].a2 == 0 {
			continue // passthrough band (0 dB)
		}
		s := &e.state[ch][b]
		y := c.coeffs[b].b0*x + c.coeffs[b].b1*s.x1 + c.coeffs[b].b2*s.x2 - c.coeffs[b].a1*s.y1 - c.coeffs[b].a2*s.y2
		s.x2, s.x1 = s.x1, x
		s.y2, s.y1 = s.y1, y
		x = y
	}
	return x
}

// makeupFor returns the scale that keeps the cascade at or below unity
// gain: 1/peak when the curve boosts anywhere, 1 otherwise. It never
// amplifies — a cut-only curve is left alone rather than being lifted back
// up, because a user who cut 6 dB of bass asked for less bass, not for the
// rest of the track to get louder.
//
// The trim is the MEASURED peak of the whole cascade, not the largest band
// gain: adjacent bands overlap and sum higher than either alone. It runs once
// per gain change, never per sample.
func makeupFor(coeffs *[BandCount]biquad, sampleRate float64) float64 {
	peak := 0.0
	// Log-spaced from 10 Hz to just under Nyquist: peaking filters put their
	// maxima at their center frequencies, which are themselves log-spaced,
	// and a dense grid catches the overlap humps between them.
	const points = 1024
	lo, hi := math.Log(10), math.Log(sampleRate/2*0.999)
	at := func(f float64) {
		if f <= 0 || f >= sampleRate/2 {
			return
		}
		w := 2 * math.Pi * f / sampleRate
		mag := 1.0
		for b := range coeffs {
			mag *= magnitudeAt(&coeffs[b], w)
		}
		if mag > peak {
			peak = mag
		}
	}
	for i := 0; i < points; i++ {
		at(math.Exp(lo + (hi-lo)*float64(i)/float64(points-1)))
	}
	// The grid can straddle a band's center, where a peaking filter's maximum
	// sits, so sample the centers explicitly.
	for _, f := range BandFrequencies {
		at(f)
	}
	if peak <= 1 {
		return 1
	}
	return 1 / peak
}

// magnitudeAt evaluates |H(e^jw)| for one normalized biquad
// (y = b0·x + b1·x₁ + b2·x₂ − a1·y₁ − a2·y₂, so the denominator is
// 1 + a1·z⁻¹ + a2·z⁻²).
func magnitudeAt(c *biquad, w float64) float64 {
	cosw, sinw := math.Cos(w), math.Sin(w)
	cos2w, sin2w := math.Cos(2*w), math.Sin(2*w)
	numRe := c.b0 + c.b1*cosw + c.b2*cos2w
	numIm := -(c.b1*sinw + c.b2*sin2w)
	denRe := 1 + c.a1*cosw + c.a2*cos2w
	denIm := -(c.a1*sinw + c.a2*sin2w)
	den := math.Hypot(denRe, denIm)
	if den == 0 {
		return 1
	}
	return math.Hypot(numRe, numIm) / den
}

// clamp16 rounds to nearest and clamps to int16 range.
func clamp16(v float64) int16 {
	if v > math.MaxInt16 {
		return math.MaxInt16
	}
	if v < math.MinInt16 {
		return math.MinInt16
	}
	return int16(math.Round(v))
}

// Reset zeroes the delay lines (e.g. after a seek/track gap) so stale
// state can't thump into fresh PCM. Coefficients are unchanged.
func (e *Equalizer) Reset() {
	e.state = [2][BandCount]biquadState{}
}

// ProcessFloat32 is ProcessS16LE for samples as numbers around ±1, which are
// not clamped.
func (e *Equalizer) ProcessFloat32(buf []float32) {
	c := e.cfg.Load()
	if !c.active {
		return
	}
	for i := 0; i+1 < len(buf); i += 2 {
		buf[i] = float32(e.run(c, 0, float64(buf[i])) * c.makeup)
		buf[i+1] = float32(e.run(c, 1, float64(buf[i+1])) * c.makeup)
	}
}
