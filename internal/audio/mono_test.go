package audio

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"

	"aria.fm/internal/audio/eq"
)

// frames encodes left/right pairs as s16le stereo.
func frames(pairs ...[2]int16) []byte {
	b := make([]byte, 0, len(pairs)*bytesPerFrame)
	for _, p := range pairs {
		b = binary.LittleEndian.AppendUint16(b, uint16(p[0]))
		b = binary.LittleEndian.AppendUint16(b, uint16(p[1]))
	}
	return b
}

func TestDownmixPutsTheMeanInBothChannels(t *testing.T) {
	in := frames(
		[2]int16{1000, 3000},     // an ordinary frame
		[2]int16{12000, 0},       // hard left: half of it reaches the right
		[2]int16{0, -12000},      // hard right
		[2]int16{32767, 32767},   // full scale stays full scale
		[2]int16{-32768, -32768}, // and the other way
		[2]int16{32767, -32768},  // opposite extremes cancel
		[2]int16{5, -5},          // out of phase is silence
		[2]int16{3, 4},           // an odd sum rounds down
		[2]int16{-3, -4},         // toward negative infinity
	)
	want := frames(
		[2]int16{2000, 2000},
		[2]int16{6000, 6000},
		[2]int16{-6000, -6000},
		[2]int16{32767, 32767},
		[2]int16{-32768, -32768},
		[2]int16{-1, -1},
		[2]int16{0, 0},
		[2]int16{3, 3},
		[2]int16{-4, -4},
	)
	downmixS16LE(in)
	if !bytes.Equal(in, want) {
		t.Errorf("downmix gave\n%v, want\n%v", in, want)
	}
}

// A buffer that ends inside a frame keeps those bytes as they came.
func TestDownmixLeavesAPartialFrameAlone(t *testing.T) {
	in := append(frames([2]int16{100, 300}), 0x7f, 0x01, 0x02)
	downmixS16LE(in)
	want := append(frames([2]int16{200, 200}), 0x7f, 0x01, 0x02)
	if !bytes.Equal(in, want) {
		t.Errorf("downmix gave %v, want %v", in, want)
	}
	downmixS16LE(nil) // and nothing is nothing
}

// pipePlayer is a Player whose pipe the test reads, with no audio device.
func pipePlayer(t *testing.T) (*Player, func(n int) []byte) {
	t.Helper()
	r, w := io.Pipe()
	t.Cleanup(func() { _ = w.Close(); _ = r.Close() })
	p := &Player{pipeW: w, eq: eq.New(SampleRate)}
	return p, func(n int) []byte {
		out := make([]byte, n)
		if _, err := io.ReadFull(r, out); err != nil {
			t.Fatal(err)
		}
		return out
	}
}

// Write is where the downmix happens: off, the samples pass as they came;
// on, what reaches the output is mono; off again, stereo again.
func TestWriteDownmixesOnlyWhileMonoIsOn(t *testing.T) {
	p, read := pipePlayer(t)
	stereo := frames([2]int16{12000, 0}, [2]int16{-400, 800})
	write := func() []byte {
		buf := append([]byte(nil), stereo...)
		got := make(chan []byte, 1)
		go func() { got <- read(len(buf)) }()
		if _, err := p.Write(buf); err != nil {
			t.Fatal(err)
		}
		return <-got
	}
	if got := write(); !bytes.Equal(got, stereo) {
		t.Errorf("with mono off the output is %v, want it untouched %v", got, stereo)
	}
	p.SetMono(true)
	if got, want := write(), frames([2]int16{6000, 6000}, [2]int16{200, 200}); !bytes.Equal(got, want) {
		t.Errorf("with mono on the output is %v, want %v", got, want)
	}
	p.SetMono(false)
	if got := write(); !bytes.Equal(got, stereo) {
		t.Errorf("with mono off again the output is %v, want %v", got, stereo)
	}
}
