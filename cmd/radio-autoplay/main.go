// Command radio-autoplay verifies lrs_get_autoplay_context end to end
// (bead aria.fm-ocrt): it resolves a seed's radio station through the new
// FFI, parses the track URIs out of the Context JSON, plays them on our
// librespot device via the Web API URIs[] path, and reads back what's
// streaming — the flow that failed with 403 when the raw station playlist
// URI was handed to me/player/play as a context.
//
// NOTE: briefly HIJACKS active playback for the signed-in account.
//
//	go run ./cmd/radio-autoplay spotify:track:0gxyHStUsqpMadRV0Di1Qt
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/internal/secretstore"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
	"aria.fm/provider/spotify"
	"aria.fm/provider/spotify/auth"
)

const deviceName = "Aria-radio-autoplay"

// context is the Spotify Context protobuf serialized to JSON.
type autoplayContext struct {
	URI   string `json:"uri"`
	Pages []struct {
		NextPageURL string `json:"nextPageUrl"`
		Tracks      []struct {
			URI string `json:"uri"`
		} `json:"tracks"`
	} `json:"pages"`
}

func main() {
	flag.Parse()
	seed := flag.Arg(0)
	if seed == "" || !strings.HasPrefix(seed, "spotify:") {
		log.Fatal("usage: radio-autoplay <spotify:track|artist|album|playlist:ID>")
	}

	ctx := context.Background()
	authMgr, err := auth.New(auth.Config{
		ClientID:    auth.DefaultClientID,
		RedirectURI: auth.DefaultRedirectURI,
		Scopes:      auth.DefaultScopes,
		Secrets:     secretstore.ForProvider(spotify.ID, spotify.LegacySecrets()),
	})
	if err != nil {
		log.Fatalf("auth.New: %v", err)
	}
	if !authMgr.IsSignedIn() {
		log.Fatal("not signed in — run: go run ./cmd/auth-smoke")
	}
	token, err := authMgr.GetAccessToken(ctx)
	if err != nil {
		log.Fatalf("GetAccessToken: %v", err)
	}
	api := webapi.New(authMgr)

	s, err := librespot.Open()
	if err != nil {
		log.Fatalf("Open: %v", err)
	}
	connected := make(chan struct{}, 1)
	s.RegisterEventHandler(func(t int, payload string) {
		if t == librespot.EventSessionConnected {
			select {
			case connected <- struct{}{}:
			default:
			}
		}
	})
	if err := s.Init(); err != nil {
		log.Fatalf("Init: %v", err)
	}
	if err := s.StartWithToken(deviceName, token, "", 0, librespot.Normalisation{}); err != nil {
		log.Fatalf("StartWithToken: %v", err)
	}
	select {
	case <-connected:
		fmt.Println("== session connected ==")
	case <-time.After(25 * time.Second):
		log.Fatal("timeout waiting for SESSION_CONNECTED")
	}
	time.Sleep(2 * time.Second)
	defer func() { _ = s.Stop() }()

	// 1. resolve the station through the new FFI.
	raw, err := s.GetAutoplayContext(seed)
	if err != nil {
		log.Fatalf("GetAutoplayContext(%s): %v", seed, err)
	}
	var ac autoplayContext
	if err := json.Unmarshal(raw, &ac); err != nil {
		log.Fatalf("decode context (%d bytes): %v\n%s", len(raw), err, truncate(string(raw), 400))
	}
	uris := []string{}
	for _, p := range ac.Pages {
		for _, t := range p.Tracks {
			if t.URI != "" {
				uris = append(uris, t.URI)
			}
		}
	}
	fmt.Printf("station context uri=%s, %d pages, %d inline track URIs\n", ac.URI, len(ac.Pages), len(uris))
	if len(uris) == 0 {
		fmt.Printf("no inline tracks — first page nextPageUrl=%q (would resolve via AuthedGet)\n", firstNextPage(ac))
		fmt.Printf("raw preview: %s\n", truncate(string(raw), 500))
		log.Fatal("FAIL: station resolved but carried no inline tracks")
	}
	for i, u := range uris {
		if i >= 6 {
			break
		}
		fmt.Printf("  %2d. %s\n", i+1, u)
	}

	// 2. play the resolved tracks on our device (the URIs[] path).
	devID := ""
	for i := 0; i < 10 && devID == ""; i++ {
		devs, err := api.GetDevices(ctx)
		if err != nil {
			log.Fatalf("GetDevices: %v", err)
		}
		for _, d := range devs {
			if d.Name == deviceName {
				devID = d.ID
			}
		}
		if devID == "" {
			time.Sleep(time.Second)
		}
	}
	if devID == "" {
		log.Fatal("our device never appeared")
	}
	if err := api.Play(ctx, webapi.PlayOptions{URIs: uris, DeviceID: devID}); err != nil {
		log.Fatalf("Play(URIs): %v", err)
	}
	fmt.Println("play issued — settling…")
	time.Sleep(4 * time.Second)

	st, err := api.GetPlaybackState(ctx)
	if err != nil {
		log.Fatalf("GetPlaybackState: %v", err)
	}
	fmt.Printf("\n--- VERDICT ---\n")
	if st != nil && st.IsPlaying && st.Item != nil {
		fmt.Printf("PASS: radio playing — now: %s — %s\n", artistNames(st.Item), st.Item.Name)
	} else {
		fmt.Println("FAIL: nothing playing")
	}
}

func firstNextPage(ac autoplayContext) string {
	if len(ac.Pages) > 0 {
		return ac.Pages[0].NextPageURL
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func artistNames(t *types.Track) string {
	if t == nil {
		return ""
	}
	names := make([]string, 0, len(t.Artists))
	for _, a := range t.Artists {
		names = append(names, a.Name)
	}
	return strings.Join(names, ", ")
}
