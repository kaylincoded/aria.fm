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

	"aria.fm/internal/secretstore"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
	"aria.fm/provider/spotify"
	"aria.fm/provider/spotify/auth"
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
		Secrets:     secretstore.ForProvider(spotify.ID, spotify.LegacySecrets()),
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

	// --- M0 endpoints ---

	track, err := c.GetTrack(ctx, smokeTrackID)
	if err != nil {
		log.Fatalf("GetTrack: %v", err)
	}
	fmt.Printf("GetTrack OK: %s — %s (%dms)\n", artistNames(track.Artists), track.Name, track.DurationMs)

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

	// --- M1.A endpoints ---

	fmt.Println("\n--- M1.A: library + search + queue ---")

	saved, err := c.GetSavedTracks(ctx, 5, 0)
	if err != nil {
		log.Fatalf("GetSavedTracks: %v", err)
	}
	fmt.Printf("GetSavedTracks OK: %d of %d shown (limit=%d offset=%d)\n",
		len(saved.Items), saved.Total, saved.Limit, saved.Offset)
	for i, st := range saved.Items {
		fmt.Printf("  [%d] %s — %s (added %s)\n", i+1, artistNames(st.Track.Artists), st.Track.Name, st.AddedAt)
	}

	playlists, err := c.GetMyPlaylists(ctx, 5, 0)
	if err != nil {
		log.Fatalf("GetMyPlaylists: %v", err)
	}
	fmt.Printf("GetMyPlaylists OK: %d of %d shown\n", len(playlists.Items), playlists.Total)
	for i, p := range playlists.Items {
		owner := p.Owner.DisplayName
		if owner == "" {
			owner = p.Owner.ID
		}
		total := 0
		if p.Tracks != nil {
			total = p.Tracks.Total
		}
		fmt.Printf("  [%d] %q by %s (%d tracks)\n", i+1, p.Name, owner, total)
	}

	results, err := c.Search(ctx, "daft punk", nil, 3, 0)
	if err != nil {
		log.Fatalf("Search: %v", err)
	}
	fmt.Println("Search OK (q='daft punk', all kinds):")
	if results.Tracks != nil && len(results.Tracks.Items) > 0 {
		t := results.Tracks.Items[0]
		fmt.Printf("  tracks: %d of %d — first: %q by %s\n", len(results.Tracks.Items), results.Tracks.Total, t.Name, artistNames(t.Artists))
	}
	if results.Albums != nil && len(results.Albums.Items) > 0 {
		a := results.Albums.Items[0]
		fmt.Printf("  albums: %d of %d — first: %q (%s)\n", len(results.Albums.Items), results.Albums.Total, a.Name, a.AlbumType)
	}
	if results.Artists != nil && len(results.Artists.Items) > 0 {
		a := results.Artists.Items[0]
		fmt.Printf("  artists: %d of %d — first: %q (popularity %d)\n", len(results.Artists.Items), results.Artists.Total, a.Name, a.Popularity)
	}
	if results.Playlists != nil {
		fmt.Printf("  playlists: %d of %d\n", len(results.Playlists.Items), results.Playlists.Total)
	}

	q, err := c.GetQueue(ctx)
	if err != nil {
		log.Fatalf("GetQueue: %v", err)
	}
	switch {
	case q == nil:
		fmt.Println("GetQueue: no active device.")
	case q.CurrentlyPlaying == nil:
		fmt.Printf("GetQueue OK: nothing currently playing; %d items in queue.\n", len(q.Queue))
	default:
		fmt.Printf("GetQueue OK: now %q; %d in queue.\n", q.CurrentlyPlaying.Name, len(q.Queue))
		for i, t := range q.Queue {
			if i >= 3 {
				fmt.Printf("  ... and %d more\n", len(q.Queue)-i)
				break
			}
			fmt.Printf("  next %d: %s — %s\n", i+1, artistNames(t.Artists), t.Name)
		}
	}

	// --- search validation ---

	if _, err := c.Search(ctx, "", nil, 5, 0); err == nil {
		log.Fatal("Search('') should have errored on empty query")
	}
	if _, err := c.Search(ctx, "foo", []string{"bogus"}, 5, 0); err == nil {
		log.Fatal("Search(bogus kind) should have errored")
	}
	fmt.Println("Search input validation OK.")

	// --- playback control round-trip (M0, kept) ---

	fmt.Println("\nPlayback control test (Play):")
	err = c.Play(ctx, webapi.PlayOptions{URIs: []string{"spotify:track:" + smokeTrackID}})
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

	// --- M1.B control surface ---

	fmt.Println("\nM1.B control surface (best-effort against active device):")
	tryCtl("Seek(5000ms)", func() error { return c.Seek(ctx, 5000, "") })
	tryCtl("SetVolume(50)", func() error { return c.SetVolume(ctx, 50, "") })
	tryCtl("Next()", func() error { return c.Next(ctx, "") })
	time.Sleep(500 * time.Millisecond)
	tryCtl("Previous()", func() error { return c.Previous(ctx, "") })
	tryCtl("SetShuffle(false)", func() error { return c.SetShuffle(ctx, false, "") })
	tryCtl("SetRepeat(off)", func() error { return c.SetRepeat(ctx, "off", "") })
	tryCtl("AddToQueue(smoke)", func() error {
		return c.AddToQueue(ctx, "spotify:track:"+smokeTrackID, "")
	})

	if err := c.SetRepeat(ctx, "bogus", ""); err == nil {
		log.Fatal("SetRepeat('bogus') should have errored")
	}
	if err := c.AddToQueue(ctx, "", ""); err == nil {
		log.Fatal("AddToQueue('') should have errored")
	}
	fmt.Println("  Input validation OK (SetRepeat, AddToQueue).")

	fmt.Println("\nDone.")
}

func artistNames(as []types.Artist) string {
	names := make([]string, len(as))
	for i, a := range as {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

// tryCtl invokes a control endpoint and prints OK / ErrNoActiveDevice /
// the underlying error, so the smoke binary is useful even when no device
// is currently active.
func tryCtl(label string, fn func() error) {
	err := fn()
	switch {
	case err == nil:
		fmt.Printf("  %s OK\n", label)
	case errors.Is(err, webapi.ErrNoActiveDevice):
		fmt.Printf("  %s — no active device\n", label)
	default:
		fmt.Printf("  %s — %v\n", label, err)
	}
}
