// Command webapi-smoke verifies the Spotify Web API client against the
// already-signed-in account. Run cmd/auth-smoke first.
//
// Run with: go run ./cmd/webapi-smoke
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"aria.fm/internal/auth"
	"aria.fm/internal/webapi"
)

const (
	clientID = "1c4416e8bb8a4a09979dd5d7638c83a6"
	// Daft Punk — Get Lucky. Stable URI for smoke testing.
	smokeTrackID = "2Foc5Q5nqNiosCNqttzHof"
)

func main() {
	m, err := auth.New(auth.Config{
		ClientID:    clientID,
		RedirectURI: "http://127.0.0.1:8888/callback",
	})
	if err != nil {
		log.Fatalf("auth.New: %v", err)
	}
	if !m.IsSignedIn() {
		log.Fatal("Not signed in. Run: go run ./cmd/auth-smoke")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	c := webapi.New(m)

	track, err := c.GetTrack(ctx, smokeTrackID)
	if err != nil {
		log.Fatalf("GetTrack: %v", err)
	}
	names := make([]string, len(track.Artists))
	for i, a := range track.Artists {
		names[i] = a.Name
	}
	fmt.Printf("GetTrack OK: %s — %s (%dms)\n", strings.Join(names, ", "), track.Name, track.DurationMs)

	state, err := c.GetPlaybackState(ctx)
	if err != nil {
		log.Fatalf("GetPlaybackState: %v", err)
	}
	if state == nil {
		fmt.Println("GetPlaybackState: no active device.")
	} else {
		fmt.Printf("GetPlaybackState OK: device=%s (%s) playing=%v progress=%dms\n",
			state.Device.Name, state.Device.Type, state.IsPlaying, state.ProgressMs)
		if state.Item != nil {
			fmt.Printf("  current track: %s\n", state.Item.Name)
		}
	}

	current, err := c.GetCurrentlyPlaying(ctx)
	if err != nil {
		log.Fatalf("GetCurrentlyPlaying: %v", err)
	}
	if current == nil {
		fmt.Println("GetCurrentlyPlaying: nothing playing.")
	} else {
		fmt.Printf("GetCurrentlyPlaying OK: %s\n", current.Name)
	}

	fmt.Println("\nPlayback control test (Play):")
	err = c.Play(ctx, "spotify:track:"+smokeTrackID, "")
	switch {
	case err == nil:
		fmt.Println("  Play OK — track should be playing on your active device.")
		time.Sleep(2 * time.Second)
		if perr := c.Pause(ctx, ""); perr != nil {
			fmt.Printf("  Pause: %v\n", perr)
		} else {
			fmt.Println("  Pause OK.")
		}
	case errors.Is(err, webapi.ErrNoActiveDevice):
		fmt.Println("  ErrNoActiveDevice (expected — no playback device. Open Spotify on phone/desktop and re-run to test Play/Pause).")
	default:
		log.Fatalf("Play: %v", err)
	}

	fmt.Println("\nDone.")
}
