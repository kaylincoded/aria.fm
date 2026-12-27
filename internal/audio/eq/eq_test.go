package eq

import (
	"encoding/binary"
	"math"
	"testing"
)

const testRate = 44100

// sineBuf renders freq Hz at the given amplitude (0..1 full scale) into
// interleaved stereo s16le (same signal both channels) for durSeconds.
func sineBuf(freq, amplitude, durSeconds float64) []byte {
	n := int(math.Round(durSeconds * testRate))
	buf := make([]byte, n*4)
	for i := 0; i < n; i++ {
		v := int16(math.Round(amplitude * math.MaxInt16 * math.Sin(2*math.Pi*freq*float64(i)/testRate)))
		binary.LittleEndian.PutUint16(buf[i*4:], uint16(v))
		binary.LittleEndian.PutUint16(buf[i*4+2:], uint16(v))
	}
	return buf
}

// rms of the left channel over buf[skip:].
func rms(buf []byte, skipFrames int) float64 {
	var acc float64
	var n int
	for f := skipFrames; f < len(buf)/4; f++ {
		v := float64(int16(binary.LittleEndian.Uint16(buf[f*4:])))
		acc += v * v
		n++
	}
	if n == 0 {
		return 0
	}
	return math.Sqrt(acc / float64(n))
}

// steadyGain measures the EQ's amplitude gain at freq: process one
// continuous sine buffer (no phase discontinuity — a mid-stream phase
// jump excites a decaying transient in the low bands and inflates the
// RMS), then measure over the trailing whole number of cycles and
// divide by the unprocessed reference RMS.
func steadyGain(t *testing.T, e *Equalizer, freq, amplitude float64) float64 {
	t.Helper()
	cycles := math.Ceil(freq) // ≥1 s probe window, exact integer cycle count
	probeSec := cycles / freq
	buf := sineBuf(freq, amplitude, 1.0+probeSec)
	probeFrames := int(math.Round(probeSec * testRate))
	ref := rms(buf, len(buf)/4-probeFrames)
	e.ProcessS16LE(buf)
	return rms(buf, len(buf)/4-probeFrames) / ref
}

// The headline guarantee: at each band's center frequency, a +6 dB
// peaking band must amplify by exactly 10^(6/20) ≈ 1.995, the RBJ
// cookbook's defining property.
func TestBandCenterResponse(t *testing.T) {
	const gainDB = 6.0
	want := math.Pow(10, gainDB/20) // 1.9953
	for band, f := range BandFrequencies {
		var gains [BandCount]float64
		gains[band] = gainDB
		e := New(testRate)
		e.SetGains(gains)
		// Divide the output trim back out (aria.fm-h1td): left in, it cancels
		// the boost by construction and every band measures 1.0.
		got := steadyGain(t, e, f, 0.2) / e.cfg.Load().makeup
		if math.Abs(got-want)/want > 0.01 {
			t.Errorf("band %d (%.2f Hz): center gain = %.4f, want %.4f ±1%%", band, f, got, want)
		}
	}
}

// Cut symmetry: -6 dB must give exactly 10^(-6/20) ≈ 0.501.
func TestBandCenterCut(t *testing.T) {
	const gainDB = -6.0
	want := math.Pow(10, gainDB/20)
	for band, f := range BandFrequencies {
		var gains [BandCount]float64
		gains[band] = gainDB
		e := New(testRate)
		e.SetGains(gains)
		got := steadyGain(t, e, f, 0.2)
		if math.Abs(got-want)/want > 0.01 {
			t.Errorf("band %d (%.2f Hz): center gain = %.4f, want %.4f ±1%%", band, f, got, want)
		}
	}
}

// Octave selectivity: a boosted band's response one octave away from its
// center must sit strictly between 0 dB and the center gain — the bell
// actually falls off instead of shelving or ringing. Loose bounds on
// purpose; the exact values are TestBandCenterResponse's job.
func TestOctaveFalloff(t *testing.T) {
	var gains [BandCount]float64
	gains[5] = 9 // 1 kHz band
	e := New(testRate)
	e.SetGains(gains)
	center := steadyGain(t, e, 1000, 0.2)
	above := steadyGain(t, e, 2000, 0.2)
	below := steadyGain(t, e, 500, 0.2)
	// Unity here is the cascade's trimmed baseline, not 1.0: a boosting curve
	// is scaled down so it cannot clip (aria.fm-h1td), which moves the whole
	// response but not its shape.
	unity := e.cfg.Load().makeup
	for name, g := range map[string]float64{"octave above": above, "octave below": below} {
		if g >= center {
			t.Errorf("%s: gain %.3f must be below center gain %.3f", name, g, center)
		}
		if g < unity*0.999 {
			t.Errorf("%s: gain %.3f dipped below the trimmed baseline %.3f — bell undershoots", name, g, unity)
		}
	}
}

// Flat EQ must be a bit-identical bypass: Active() false, bytes
// untouched. This is what guarantees the feature is truly optional —
// EQ off = zero processing, zero rounding drift.
func TestFlatIsBitIdentical(t *testing.T) {
	e := New(testRate)
	if e.Active() {
		t.Fatal("fresh Equalizer must be bypassed")
	}
	buf := sineBuf(440, 0.5, 0.1)
	want := append([]byte(nil), buf...)
	e.ProcessS16LE(buf)
	for i := range buf {
		if buf[i] != want[i] {
			t.Fatalf("byte %d changed under flat EQ: %d != %d", i, buf[i], want[i])
		}
	}
}

// Explicit all-zero SetGains must also bypass (settings round-trip:
// persisted "flat" gains re-applied on launch).
func TestExplicitZeroGainsBypass(t *testing.T) {
	e := New(testRate)
	var g [BandCount]float64
	g[3] = 6
	e.SetGains(g)
	if !e.Active() {
		t.Fatal("non-zero gain must activate the EQ")
	}
	e.SetGains([BandCount]float64{})
	if e.Active() {
		t.Fatal("all-zero gains must return to bypass")
	}
}

// Boost on a full-scale signal must hard-clamp at int16 bounds, never
// wrap around to the opposite sign (the classic int16 overflow bug).
func TestClampNoWraparound(t *testing.T) {
	var gains [BandCount]float64
	gains[5] = MaxGainDB
	e := New(testRate)
	e.SetGains(gains)
	buf := sineBuf(1000, 1.0, 0.5)
	e.ProcessS16LE(buf)
	for f := 100; f < len(buf)/4; f++ { // skip settle transient
		l := int16(binary.LittleEndian.Uint16(buf[f*4:]))
		r := int16(binary.LittleEndian.Uint16(buf[f*4+2:]))
		in := int16(math.Round(math.MaxInt16 * math.Sin(2*math.Pi*1000*float64(f)/testRate)))
		// Where the input is clearly positive, clamped output must stay
		// positive (wrap would flip it to large negative), and vice versa.
		if in > 16000 && l < 0 {
			t.Fatalf("frame %d: positive input wrapped to negative output %d", f, l)
		}
		if in < -16000 && l > 0 {
			t.Fatalf("frame %d: negative input wrapped to positive output %d", f, l)
		}
		if l != r {
			t.Fatalf("frame %d: channels diverged L=%d R=%d", f, l, r)
		}
	}
}

// Both channels must get identical treatment (per-channel state wires
// L→0, R→1; a mix-up would still pass on identical content — use
// asymmetric content).
func TestChannelsIndependent(t *testing.T) {
	var gains [BandCount]float64
	gains[0] = 12 // boost 31.25 Hz only
	e := New(testRate)
	e.SetGains(gains)
	// L = 31.25 Hz (boosted), R = 8 kHz (untouched band).
	n := testRate
	buf := make([]byte, n*4)
	for i := 0; i < n; i++ {
		l := int16(math.Round(0.2 * math.MaxInt16 * math.Sin(2*math.Pi*31.25*float64(i)/testRate)))
		r := int16(math.Round(0.2 * math.MaxInt16 * math.Sin(2*math.Pi*8000*float64(i)/testRate)))
		binary.LittleEndian.PutUint16(buf[i*4:], uint16(l))
		binary.LittleEndian.PutUint16(buf[i*4+2:], uint16(r))
	}
	refL := rms(buf[:], n/2) // pre-EQ mixed; measure per-channel below
	_ = refL
	var accL, accR float64
	e.ProcessS16LE(buf)
	var cnt int
	for f := n / 2; f < n; f++ {
		l := float64(int16(binary.LittleEndian.Uint16(buf[f*4:])))
		r := float64(int16(binary.LittleEndian.Uint16(buf[f*4+2:])))
		accL += l * l
		accR += r * r
		cnt++
	}
	outL := math.Sqrt(accL / float64(cnt))
	outR := math.Sqrt(accR / float64(cnt))
	// Both expectations carry the makeup trim (aria.fm-h1td). The invariant
	// is that L is +12 dB relative to R and neither leaks into the other.
	trim := e.cfg.Load().makeup
	wantL := trim * 0.2 * math.MaxInt16 / math.Sqrt2 * math.Pow(10, 12.0/20)
	if math.Abs(outL-wantL)/wantL > 0.02 {
		t.Errorf("L (boosted 31.25 Hz) RMS = %.0f, want %.0f ±2%%", outL, wantL)
	}
	wantR := trim * 0.2 * math.MaxInt16 / math.Sqrt2 // 8 kHz: band 0 bell is ~0 dB here
	if math.Abs(outR-wantR)/wantR > 0.02 {
		t.Errorf("R (untouched 8 kHz) RMS = %.0f, want %.0f ±2%% — cross-channel or cross-band leak", outR, wantR)
	}
}

// Trailing bytes that don't form a full stereo frame must pass through
// untouched — defensive; the pipeline never produces them.
func TestTrailingBytesPassThrough(t *testing.T) {
	e := New(testRate)
	var g [BandCount]float64
	g[0] = 6
	e.SetGains(g)
	buf := []byte{1, 2, 3, 4, 5, 6} // 1 frame + 2 trailing bytes
	e.ProcessS16LE(buf)
	if buf[4] != 5 || buf[5] != 6 {
		t.Fatalf("trailing bytes mutated: %v", buf[4:])
	}
}

// Preset table sanity: unique names, flat is all-zero and first, every
// gain within ±MaxGainDB (persisted presets must survive SetGains
// unclamped so the UI shows what it stored).
func TestPresets(t *testing.T) {
	ps := Presets()
	if len(ps) == 0 || ps[0].Name != "flat" {
		t.Fatalf("first preset must be flat, got %+v", ps)
	}
	seen := map[string]bool{}
	for _, p := range ps {
		if seen[p.Name] {
			t.Errorf("duplicate preset %q", p.Name)
		}
		seen[p.Name] = true
		for i, g := range p.Gains {
			if g < -MaxGainDB || g > MaxGainDB {
				t.Errorf("preset %q band %d gain %.1f outside ±%.0f dB", p.Name, i, g, MaxGainDB)
			}
		}
		if p.Name == "flat" && p.Gains != ([BandCount]float64{}) {
			t.Errorf("flat preset must be all zeros, got %v", p.Gains)
		}
	}
}

// Band gains must clamp at ±MaxGainDB rather than accept wild values
// from a hand-edited settings.json.
//
// Measured RELATIVE to a band the curve doesn't touch: the cascade is
// trimmed to unity (aria.fm-h1td), so a boost lowers everything else rather
// than raising the level.
func TestGainClamping(t *testing.T) {
	e := New(testRate)
	var g [BandCount]float64
	g[5] = 40 // absurd
	e.SetGains(g)
	boosted := steadyGain(t, e, 1000, 0.05)
	// 31.25 Hz — band 0, untouched by a band-5 boost.
	reference := steadyGain(t, e, BandFrequencies[0], 0.05)
	got := boosted / reference
	want := math.Pow(10, MaxGainDB/20) // clamped to +12 dB → 3.981
	if math.Abs(got-want)/want > 0.02 {
		t.Errorf("1 kHz relative to 31 Hz = %.4f, want %.4f (clamped to +%.0f dB)", got, want, MaxGainDB)
	}
}

// --- makeup attenuation (aria.fm-h1td) ---------------------------------------

// peakOf measures the cascade's realized peak gain the same way makeupFor
// does, so the assertions below are about the shipped curves rather than
// about the measurement.
func peakOf(t *testing.T, gains [BandCount]float64) (peak, makeup float64) {
	t.Helper()
	e := New(44100)
	e.SetGains(gains)
	c := e.cfg.Load()
	raw := c.coeffs
	m := makeupFor(&raw, 44100)
	p := 0.0
	for i := 0; i < 1024; i++ {
		f := math.Exp(math.Log(10) + (math.Log(44100/2*0.999)-math.Log(10))*float64(i)/1023)
		w := 2 * math.Pi * f / 44100
		mag := 1.0
		for b := range raw {
			mag *= magnitudeAt(&raw[b], w)
		}
		if mag > p {
			p = mag
		}
	}
	return p, m
}

// Every shipped preset must sit at or below unity once trimmed; untrimmed,
// Rock peaks well above full scale and clips any loud master.
func TestPresetsNeverExceedUnity(t *testing.T) {
	for _, p := range presets {
		peak, makeup := peakOf(t, p.Gains)
		if got := peak * makeup; got > 1.0001 {
			t.Errorf("preset %q: trimmed peak = %.4f; want <= 1", p.Name, got)
		}
	}
}

// A cut-only curve must not be lifted back up: cutting bass is a request
// for less bass, not for a louder everything-else.
func TestCutOnlyCurveIsNotAmplified(t *testing.T) {
	var g [BandCount]float64
	g[0], g[1] = -6, -4
	_, makeup := peakOf(t, g)
	if makeup != 1 {
		t.Errorf("cut-only makeup = %v; want exactly 1", makeup)
	}
}

// Flat is untouched.
func TestFlatMakeupIsUnity(t *testing.T) {
	_, makeup := peakOf(t, [BandCount]float64{})
	if makeup != 1 {
		t.Errorf("flat makeup = %v; want exactly 1", makeup)
	}
}

// The trim tracks the MEASURED peak, not the largest slider. Two adjacent
// boosts overlap and sum higher than either alone, so a naive
// trim-by-max-gain would still clip.
func TestOverlappingBandsTrimBelowLargestGain(t *testing.T) {
	var g [BandCount]float64
	g[4], g[5] = 6, 6
	peak, makeup := peakOf(t, g)
	single := math.Pow(10, 6.0/20)
	if peak <= single {
		t.Fatalf("adjacent +6 dB bands peaked at %.4f; expected more than one band alone (%.4f)", peak, single)
	}
	if got := peak * makeup; got > 1.0001 {
		t.Errorf("trimmed peak = %.4f; want <= 1", got)
	}
}

// End to end: a full-scale tone at a boosted band's center must stay inside
// full scale BEFORE the clamp, since an engaged clamp is what flat-tops the
// waveform. A post-clamp 32767 could be a legitimate full-scale peak.
func TestBoostedBandStaysInsideFullScale(t *testing.T) {
	e := New(44100)
	var g [BandCount]float64
	g[7] = 12 // 4 kHz, the largest boost the UI allows
	e.SetGains(g)
	c := e.cfg.Load()

	const frames = 44100
	worst := 0.0
	for f := 0; f < frames; f++ {
		x := 32767 * math.Sin(2*math.Pi*BandFrequencies[7]*float64(f)/44100)
		y := e.run(c, 0, x) * c.makeup
		// Skip the filter's settling transient, which overshoots the
		// steady-state response by design and is not what clips records.
		if f > 4410 && math.Abs(y) > worst {
			worst = math.Abs(y)
		}
	}
	if worst > 32767.5 {
		t.Errorf("peak reached %.1f; want <= 32767 so the clamp never engages", worst)
	}
}

// The trim has to be APPLIED, not merely computed correctly: the other
// headroom tests multiply by c.makeup themselves and would pass if
// ProcessS16LE never used it. Full-scale input is the case that matters:
// librespot pins the Spotify-side volume to u16::MAX, so the PCM arrives with
// no headroom of its own (aria.fm-h1td).
func TestProcessS16LEDoesNotClipOnABoostedPreset(t *testing.T) {
	worst := Preset{}
	for _, p := range Presets() {
		sum := 0.0
		for _, g := range p.Gains {
			if g > 0 {
				sum += g
			}
		}
		best := 0.0
		for _, g := range worst.Gains {
			if g > 0 {
				best += g
			}
		}
		if sum > best {
			worst = p
		}
	}
	if worst.Name == "" {
		t.Fatal("no preset with any boost; this test has nothing to prove")
	}

	e := New(44100)
	e.SetGains(worst.Gains)

	const frames = 44100
	buf := make([]byte, frames*4)
	for f := 0; f < frames; f++ {
		// A full-scale sweep across the band centers, so every filter in the
		// cascade is excited rather than just one.
		hz := BandFrequencies[f*BandCount/frames]
		v := int16(32767 * math.Sin(2*math.Pi*hz*float64(f)/44100))
		binary.LittleEndian.PutUint16(buf[f*4:], uint16(v))
		binary.LittleEndian.PutUint16(buf[f*4+2:], uint16(v))
	}
	e.ProcessS16LE(buf)

	// Settling transients overshoot by design (see
	// TestBoostedBandStaysInsideFullScale), so skip the first 0.1s.
	railed := 0
	for f := 4410; f < frames; f++ {
		l := int16(binary.LittleEndian.Uint16(buf[f*4:]))
		r := int16(binary.LittleEndian.Uint16(buf[f*4+2:]))
		if l == 32767 || l == -32768 || r == 32767 || r == -32768 {
			railed++
		}
	}
	if railed > 0 {
		t.Errorf("preset %q: %d samples hit the rail through ProcessS16LE; "+
			"the makeup trim is computed but not applied, or is too small",
			worst.Name, railed)
	}
}

// Soloist's route hands over samples as numbers around ±1 (aria.fm-hlxw.4).
// They come out as the 16-bit ones do, left and right apart.
func TestFloatSamplesAreFilteredAsTheIntegerOnes(t *testing.T) {
	gains := [BandCount]float64{6, 0, 0, -4, 0, 9, 0, 0, 0, 3}
	ints, floats := New(testRate), New(testRate)
	ints.SetGains(gains)
	floats.SetGains(gains)
	buf := sineBuf(1000, 0.5, 0.25)
	for f := 0; f < len(buf)/4; f++ { // the right channel at half the left
		v := int16(binary.LittleEndian.Uint16(buf[f*4+2:]))
		binary.LittleEndian.PutUint16(buf[f*4+2:], uint16(v/2))
	}
	samples := make([]float32, len(buf)/2)
	for i := range samples {
		samples[i] = float32(int16(binary.LittleEndian.Uint16(buf[i*2:]))) / 32768
	}
	ints.ProcessS16LE(buf)
	floats.ProcessFloat32(samples)
	for i, got := range samples {
		want := float64(int16(binary.LittleEndian.Uint16(buf[i*2:])))
		if math.Abs(float64(got)*32768-want) > 1 {
			t.Fatalf("sample %d = %.2f, want %.0f as the integers have it", i, got*32768, want)
		}
	}
}

func TestFloatSamplesPassAFlatCurveAndAreNotClamped(t *testing.T) {
	e := New(testRate)
	flat := []float32{0.25, -0.5, 1.5, -1.5}
	e.ProcessFloat32(flat)
	if flat[0] != 0.25 || flat[1] != -0.5 || flat[2] != 1.5 || flat[3] != -1.5 {
		t.Errorf("a flat curve changed the samples: %v", flat)
	}
	e.SetGains([BandCount]float64{-3})
	loud := make([]float32, 2*testRate)
	for i := range loud {
		loud[i] = 1.5 * float32(math.Sin(2*math.Pi*8000*float64(i/2)/testRate))
	}
	e.ProcessFloat32(loud)
	peak := float32(0)
	for _, v := range loud[testRate:] {
		peak = max(peak, v)
	}
	if peak < 1.4 {
		t.Errorf("a sample past 1 was cut to %.2f", peak)
	}
}

func TestCurveIsWhatSetGainsTakes(t *testing.T) {
	bands, makeup := Curve([]float64{MaxGainDB + 5, -MaxGainDB - 5, 3}, testRate)
	want := [BandCount]float64{MaxGainDB, -MaxGainDB, 3}
	if bands != want {
		t.Errorf("bands = %v, want %v", bands, want)
	}
	e := New(testRate)
	e.SetGains(want)
	if own := e.cfg.Load().makeup; makeup != own || makeup >= 1 {
		t.Errorf("makeup = %v, want this filter's own %v, below 1", makeup, own)
	}
	if _, flat := Curve(nil, testRate); flat != 1 {
		t.Errorf("no gains: makeup = %v, want 1", flat)
	}
}

// After a seek the filter starts as new: nothing of the old sound is left.
func TestResetForgetsTheSoundBefore(t *testing.T) {
	e := New(testRate)
	e.SetGains([BandCount]float64{12})
	e.ProcessS16LE(sineBuf(31.25, 0.8, 0.1))
	silence := make([]float32, 64)
	e.ProcessFloat32(silence)
	if silence[0] == 0 {
		t.Fatal("nothing was ringing, so this proves nothing")
	}
	e.Reset()
	clear(silence)
	e.ProcessFloat32(silence)
	for i, v := range silence {
		if v != 0 {
			t.Fatalf("sample %d = %v after a reset, want silence", i, v)
		}
	}
}
