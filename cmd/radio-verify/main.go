// Command radio-verify proves the seed→station→play flow end to end
// (bead aria.fm-g5sw). It resolves a seed to a radio playlist URI via the
// inspiredby-mix seed_to_playlist endpoint (AuthedGet), brings up a
// controller-mode librespot device, tells the Web API to play that context
// on our device, then reads back the playback state and queue to confirm
// real tracks are streaming from the station.
//
// NOTE: this HIJACKS active Spotify playback for the signed-in account for
// a few seconds. Run only when you're OK with that.
//
//	go run ./cmd/radio-verify spotify:track:0gxyHStUsqpMadRV0Di1Qt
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

const deviceName = "Aria-radio-verify"

func main() {
	flag.Parse()
	seed := flag.Arg(0)
	if seed == "" || !strings.HasPrefix(seed, "spotify:") {
		log.Fatal("usage: radio-verify <spotify:track|artist|album|playlist:ID>")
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

	// Bring up our controller-mode device.
	s, err := librespot.Open()
	if err != nil {
		log.Fatalf("Open: %v", err)
	}
	connected := make(chan struct{}, 1)
	s.RegisterEventHandler(func(t int, payload string) {
		switch t {
		case librespot.EventSessionConnected:
			select {
			case connected <- struct{}{}:
			default:
			}
		case librespot.EventError:
			fmt.Printf("[event error] %s\n", payload)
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
	time.Sleep(2 * time.Second) // let the device register with the cloud
	defer func() { _ = s.Stop() }()

	// 1. seed -> radio playlist URI.
	radioURI, err := resolveStation(s, seed)
	if err != nil {
		log.Fatalf("resolveStation: %v", err)
	}
	fmt.Printf("station: %s -> %s\n", seed, radioURI)

	// 2. find our device.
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
		log.Fatal("our device never appeared in GetDevices")
	}
	fmt.Printf("device: %s\n", devID)

	// 3. play the station context on our device.
	if err := api.Play(ctx, webapi.PlayOptions{ContextURI: radioURI, DeviceID: devID}); err != nil {
		log.Fatalf("Play(context=%s): %v", radioURI, err)
	}
	fmt.Println("play issued — waiting for state to settle…")
	time.Sleep(4 * time.Second)

	// 4. read back playback state.
	st, err := api.GetPlaybackState(ctx)
	if err != nil {
		log.Fatalf("GetPlaybackState: %v", err)
	}
	if st == nil {
		log.Fatal("nil playback state")
	}
	ctxURI, ctxType := "", ""
	if st.Context != nil {
		ctxURI, ctxType = st.Context.URI, st.Context.Type
	}
	fmt.Printf("\n--- PLAYBACK STATE ---\n")
	fmt.Printf("is_playing=%v  context=%s (%s)\n", st.IsPlaying, ctxURI, ctxType)
	if st.Item != nil {
		fmt.Printf("now: %s — %s\n", artistNames(st.Item), st.Item.Name)
	} else {
		fmt.Println("now: <nil item>")
	}

	// 5. read the upcoming queue — proves the station is an ordered list.
	q, err := api.GetQueue(ctx)
	if err != nil {
		fmt.Printf("GetQueue: %v\n", err)
	} else if q != nil {
		fmt.Printf("\n--- QUEUE (next %d) ---\n", len(q.Queue))
		for i, t := range q.Queue {
			if i >= 8 {
				break
			}
			fmt.Printf("  %2d. %s — %s\n", i+1, artistNames(&t), t.Name)
		}
	}

	// Verdict.
	fmt.Printf("\n--- VERDICT ---\n")
	if st.IsPlaying && st.Item != nil && ctxURI == radioURI {
		fmt.Println("PASS: station context is playing real tracks on our device.")
	} else if st.IsPlaying && st.Item != nil {
		fmt.Printf("PARTIAL: playing, but context is %q not the station URI.\n", ctxURI)
	} else {
		fmt.Println("FAIL: station did not start playing.")
	}
}

func resolveStation(s *librespot.Session, seed string) (string, error) {
	u := "https://spclient.wg.spotify.com/inspiredby-mix/v2/seed_to_playlist/" +
		seed + "?response-format=json"
	body, err := s.AuthedGet(u)
	if err != nil {
		return "", err
	}
	var resp struct {
		MediaItems []struct {
			URI string `json:"uri"`
		} `json:"mediaItems"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", fmt.Errorf("decode %q: %w", string(body), err)
	}
	if len(resp.MediaItems) == 0 || resp.MediaItems[0].URI == "" {
		return "", fmt.Errorf("no station in response: %s", string(body))
	}
	return resp.MediaItems[0].URI, nil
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
