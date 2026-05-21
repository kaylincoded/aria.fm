// Command librespot-smoke validates the path-C FFI end-to-end.
//
// What it does:
//  1. Locates and opens librespot-ffi/target/release/liblibrespot_ffi.so.
//  2. Calls lrs_version through the FFI and prints the result.
//  3. Registers a Go event handler.
//  4. Calls lrs_init — expects EventInitialized.
//  5. Calls lrs_zeroconf_start("Aria-dev") — expects EventZeroconfStarted.
//  6. Blocks until Ctrl-C, logging every event.
//
// Verification path: while it's running, open Spotify on your phone (same
// LAN), look for "Aria-dev" in the Connect device picker, tap it. Should
// produce a CredentialsReceived event.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"aria.fm/internal/librespot"
)

func main() {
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

	if err := s.Init(); err != nil {
		log.Fatalf("Init: %v", err)
	}

	if err := s.StartZeroconf("Aria-dev"); err != nil {
		log.Fatalf("StartZeroconf: %v", err)
	}

	fmt.Println()
	fmt.Println("Now open Spotify and look for 'Aria-dev' in the Connect device picker.")
	fmt.Println("Tap it — you should see CredentialsReceived → SessionConnected → PlaybackStarted.")
	fmt.Println("Then play any track; PCM frames will accumulate in /tmp/aria.raw.")
	fmt.Println("Validate with:")
	fmt.Println("  ffplay -f s16le -ar 44100 -ac 2 /tmp/aria.raw")
	fmt.Println("Press Ctrl-C to exit.")
	fmt.Println()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	<-ctx.Done()
	fmt.Println("\nShutting down.")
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
