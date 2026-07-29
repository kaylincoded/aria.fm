// Command audio-smoke verifies internal/audio end-to-end by playing a
// 1-second 440 Hz sine through the platform audio backend (purego ALSA on
// linux, oto on macOS/Windows). If you hear a clean A4 through your default
// output device, internal/audio works.
//
// Usage:
//
//	go run ./cmd/audio-smoke
//	go run ./cmd/audio-smoke -seconds 3 -freq 220
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"log"
	"math"
	"time"

	"aria.fm/internal/audio"
)

func main() {
	seconds := flag.Float64("seconds", 1.0, "duration of the tone in seconds")
	freq := flag.Float64("freq", 440.0, "tone frequency in Hz (440 = A4)")
	amp := flag.Float64("amp", 0.25, "amplitude 0..1 (0.25 keeps things polite)")
	flag.Parse()

	p, err := audio.New()
	if err != nil {
		log.Fatalf("audio.New: %v", err)
	}
	defer p.Close()

	fmt.Printf("Playing %.2fs of %.0f Hz at amp=%.2f (s16le %dHz %dch)…\n",
		*seconds, *freq, *amp, audio.SampleRate, audio.ChannelCount)

	pcm := generateSine(*seconds, *freq, *amp)
	if _, err := p.Write(pcm); err != nil {
		log.Fatalf("Write: %v", err)
	}

	// Once Write returns there may still be queued samples in the backend's
	// device buffer. Sleep a beat past
	// the tone length to let the hardware drain before Close pauses the
	// player. Without this you can clip the tail of short tones.
	time.Sleep(time.Duration(*seconds*1000)*time.Millisecond + 300*time.Millisecond)

	if err := p.Err(); err != nil {
		log.Fatalf("audio backend error: %v", err)
	}
	fmt.Println("Done.")
}

// generateSine returns seconds*BytesPerSec bytes of s16le interleaved
// stereo at the given frequency and amplitude. Both channels carry the
// same waveform — mono content in a stereo container.
func generateSine(seconds, freq, amp float64) []byte {
	samplesPerCh := int(float64(audio.SampleRate) * seconds)
	bytesNeeded := samplesPerCh * audio.ChannelCount * 2
	buf := make([]byte, bytesNeeded)

	twoPiF := 2 * math.Pi * freq
	scale := amp * float64(math.MaxInt16)

	for i := range samplesPerCh {
		t := float64(i) / float64(audio.SampleRate)
		sample := int16(scale * math.Sin(twoPiF*t))

		// Interleaved L,R per frame.
		offset := i * audio.ChannelCount * 2
		binary.LittleEndian.PutUint16(buf[offset:], uint16(sample))
		binary.LittleEndian.PutUint16(buf[offset+2:], uint16(sample))
	}
	return buf
}
