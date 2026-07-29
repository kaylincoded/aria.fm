//go:build linux

package audio

import (
	"encoding/binary"
	"math"
	"testing"
)

// s16 builds a little-endian s16 buffer from samples.
func s16(samples ...int16) []byte {
	b := make([]byte, len(samples)*2)
	for i, s := range samples {
		binary.LittleEndian.PutUint16(b[i*2:], uint16(s))
	}
	return b
}

func read16(t *testing.T, b []byte) []int16 {
	t.Helper()
	out := make([]int16, len(b)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[i*2:]))
	}
	return out
}

func TestApplyGain(t *testing.T) {
	tests := []struct {
		name string
		gain float64
		in   []int16
		want []int16
	}{
		{
			// Unity must be bit-exact and is short-circuited in applyGain —
			// every sample of normal playback takes this path.
			name: "unity is a no-op",
			gain: 1.0,
			in:   []int16{0, 1, -1, math.MaxInt16, math.MinInt16},
			want: []int16{0, 1, -1, math.MaxInt16, math.MinInt16},
		},
		{
			name: "half scales toward zero",
			gain: 0.5,
			in:   []int16{1000, -1000, 32766},
			want: []int16{500, -500, 16383},
		},
		{
			name: "zero silences",
			gain: 0.0,
			in:   []int16{1234, -32768, 32767},
			want: []int16{0, 0, 0},
		},
		{
			// Player.SetVolume clamps to 0..1, but the backend must not
			// produce wrapped garbage if it ever sees gain > 1: int16
			// overflow flips sign, turning a loud sample into a loud
			// opposite-phase one, which is audible as a hard click.
			name: "above unity clips instead of wrapping",
			gain: 4.0,
			in:   []int16{20000, -20000},
			want: []int16{math.MaxInt16, math.MinInt16},
		},
		{
			name: "min int16 does not overflow on negation",
			gain: 2.0,
			in:   []int16{math.MinInt16},
			want: []int16{math.MinInt16},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			buf := s16(tc.in...)
			applyGain(buf, tc.gain)
			got := read16(t, buf)
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("sample %d: got %d, want %d", i, got[i], tc.want[i])
				}
			}
		})
	}
}

// applyGain walks the buffer two bytes at a time; an odd-length tail would be
// a partial sample. It must be left alone rather than read out of bounds.
func TestApplyGainOddLengthBufferDoesNotPanic(t *testing.T) {
	buf := []byte{0x10, 0x27, 0x55} // one whole sample + a stray byte
	applyGain(buf, 0.5)
	if got := int16(binary.LittleEndian.Uint16(buf)); got != 5000 {
		t.Errorf("whole sample: got %d, want 5000", got)
	}
	if buf[2] != 0x55 {
		t.Errorf("trailing partial byte was modified: got %#x", buf[2])
	}
}
