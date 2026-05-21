// Command librespot-smoke validates the path-C FFI end-to-end.
//
// What it does:
//  1. Locates and opens librespot-ffi/target/release/liblibrespot_ffi.so.
//  2. Calls lrs_version through the FFI and prints the result.
//  3. Registers Go event + PCM handlers.
//  4. Calls lrs_init — expects EventInitialized.
//  5. Calls lrs_zeroconf_start("Aria-dev") — expects EventZeroconfStarted.
//  6. Blocks until Ctrl-C, logging events and per-second PCM throughput.
//
// Verification path: while it's running, open Spotify on your phone (same
// LAN), look for "Aria-dev" in the Connect device picker, tap it, play a
// track. Expect the PCM counter to settle at ~176400 B/s
// (44100 Hz * 2ch * 2 B/sample).
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"aria.fm/internal/librespot"
)

// expectedBytesPerSec is the realtime byte rate for s16le interleaved
// stereo at 44.1 kHz — the format the CallbackSink hands us. Used as the
// reference for the throughput counter and pacing memory.
const expectedBytesPerSec = 44100 * 2 * 2 // 176400

func main() {
	dumpPath := flag.String("dump", "", "optional file path to also dump PCM bytes to (for ffplay validation)")
	flag.Parse()

	s, err := librespot.Open()
	if err != nil {
		log.Fatalf("Open: %v", err)
	}
	fmt.Printf("Loaded cdylib from: %s\n", s.Path())
	fmt.Printf("FFI version: %s\n", s.Version())

	s.RegisterEventHandler(func(eventType int, payload string) {
		fmt.Printf("[event] type=%d (%s) payload=%s\n",
			eventType, eventName(eventType), payload)
	})

	var bytesSeen atomic.Uint64
	var dumpFile *os.File
	if *dumpPath != "" {
		f, err := os.Create(*dumpPath)
		if err != nil {
			log.Fatalf("create dump %s: %v", *dumpPath, err)
		}
		dumpFile = f
		defer f.Close()
		fmt.Printf("PCM dump: %s\n", *dumpPath)
	}

	s.RegisterPCMCallback(func(pcm []byte) {
		bytesSeen.Add(uint64(len(pcm)))
		if dumpFile != nil {
			_, _ = dumpFile.Write(pcm)
		}
	})

	if err := s.Init(); err != nil {
		log.Fatalf("Init: %v", err)
	}

	if err := s.StartZeroconf("Aria-dev"); err != nil {
		log.Fatalf("StartZeroconf: %v", err)
	}

	fmt.Println()
	fmt.Println("Now open Spotify and look for 'Aria-dev' in the Connect device picker.")
	fmt.Println("Tap it — you should see CredentialsReceived → SessionConnected → PlaybackStarted.")
	fmt.Printf("Then play any track. Throughput counter ticks every second; expect ~%d B/s.\n",
		expectedBytesPerSec)
	if *dumpPath != "" {
		fmt.Printf("Validate audio with:\n  ffplay -f s16le -ar 44100 -ac 2 %s\n", *dumpPath)
	}
	fmt.Println("Press Ctrl-C to exit.")
	fmt.Println()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	go pcmReporter(ctx, &bytesSeen)
	<-ctx.Done()
	fmt.Println("\nShutting down.")
}

// pcmReporter prints a once-per-second throughput line and a coarse OK/SLOW
// verdict relative to expectedBytesPerSec.
func pcmReporter(ctx context.Context, bytesSeen *atomic.Uint64) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var prev uint64
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cur := bytesSeen.Load()
			delta := cur - prev
			prev = cur
			if delta == 0 {
				continue
			}
			pct := float64(delta) / float64(expectedBytesPerSec) * 100
			verdict := "OK"
			if delta < expectedBytesPerSec*9/10 {
				verdict = "SLOW"
			} else if delta > expectedBytesPerSec*11/10 {
				verdict = "FAST"
			}
			fmt.Printf("[pcm] %d B/s (%.1f%% of realtime) total=%d B [%s]\n",
				delta, pct, cur, verdict)
		}
	}
}

func eventName(t int) string {
	switch t {
	case librespot.EventInitialized:
		return "Initialized"
	case librespot.EventZeroconfStarted:
		return "ZeroconfStarted"
	case librespot.EventCredentialsReceived:
		return "CredentialsReceived"
	case librespot.EventZeroconfStopped:
		return "ZeroconfStopped"
	case librespot.EventSessionConnected:
		return "SessionConnected"
	case librespot.EventPlaybackStarted:
		return "PlaybackStarted"
	case librespot.EventPlaybackEnded:
		return "PlaybackEnded"
	case librespot.EventError:
		return "Error"
	default:
		return "?"
	}
}
