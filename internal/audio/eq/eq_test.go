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
// peaking band must amplify by exactly 10^(6/20) ≈ 1.995. This is the
// RBJ cookbook's defining property and the metric that gates the whole
// package — if coefficient math, normalization, or the per-channel state
// handling drifts, this test goes red.
func TestBandCenterResponse(t *testing.T) {
	const gainDB = 6.0
	want := math.Pow(10, gainDB/20) // 1.9953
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
	for name, g := range map[string]float64{"octave above": above, "octave below": below} {
		if g >= center {
			t.Errorf("%s: gain %.3f must be below center gain %.3f", name, g, center)
		}
		if g < 1.0 {
			t.Errorf("%s: gain %.3f dipped below unity (0 dB) — bell undershoots", name, g)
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
	wantL := 0.2 * math.MaxInt16 / math.Sqrt2 * math.Pow(10, 12.0/20)
	if math.Abs(outL-wantL)/wantL > 0.02 {
		t.Errorf("L (boosted 31.25 Hz) RMS = %.0f, want %.0f ±2%%", outL, wantL)
	}
	wantR := 0.2 * math.MaxInt16 / math.Sqrt2 // 8 kHz: band 0 bell is ~0 dB here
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
	if _, ok := PresetByName("rock"); !ok {
		t.Error("PresetByName(rock) not found")
	}
	if _, ok := PresetByName("nope"); ok {
		t.Error("PresetByName(nope) must not match")
	}
}

// Band gains must clamp at ±MaxGainDB rather than accept wild values
// from a hand-edited settings.json.
func TestGainClamping(t *testing.T) {
	e := New(testRate)
	var g [BandCount]float64
	g[5] = 40 // absurd
	e.SetGains(g)
	got := steadyGain(t, e, 1000, 0.05)
	want := math.Pow(10, MaxGainDB/20) // clamped to +12 dB → 3.981
	if math.Abs(got-want)/want > 0.01 {
		t.Errorf("gain at 1 kHz = %.4f, want %.4f (clamped to +%.0f dB)", got, want, MaxGainDB)
	}
}
