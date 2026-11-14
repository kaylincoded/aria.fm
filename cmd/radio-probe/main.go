// Command radio-probe reverse-engineers how the Spotify client fetches an
// endless radio/autoplay station from a seed (bead aria.fm-g5sw). Official
// /v1/recommendations is locked for new apps, so this fires the internal
// GET surfaces through the controller-mode AuthedGet FFI (same harness as
// cmd/spclient-probe): login5 bearer + client-token on a live session.
//
// Self-authenticates from the keyring — run cmd/auth-smoke once to sign in.
//
//	go run ./cmd/radio-probe spotify:track:0gxyHStUsqpMadRV0Di1Qt
//	go run ./cmd/radio-probe "STRFKR"        # resolves to spotify:artist:...
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/internal/secretstore"
	"aria.fm/internal/webapi"
	"aria.fm/provider/spotify"
	"aria.fm/provider/spotify/auth"
)

var base62 = regexp.MustCompile(`^[0-9A-Za-z]{22}$`)

// candidate is one seed→station endpoint to probe. {uri} and {id} are
// substituted with the seed's full URI and bare base62 id respectively.
type candidate struct {
	name string
	url  string
}

var candidates = []candidate{
	{"radio-apollo/v3/stations", "https://spclient.wg.spotify.com/radio-apollo/v3/stations/{uri}?count=20&autoplay=true"},
	{"radio-apollo/v3/tracks", "https://spclient.wg.spotify.com/radio-apollo/v3/tracks/{uri}?count=20"},
	{"inspiredby-mix/v2/seed_to_playlist", "https://spclient.wg.spotify.com/inspiredby-mix/v2/seed_to_playlist/{uri}?response-format=json"},
	{"autoplay-context-resolve", "https://spclient.wg.spotify.com/context-resolve/v1/autoplay?uri={uri}"},
}

func main() {
	flag.Parse()
	arg := flag.Arg(0)
	if arg == "" {
		log.Fatal("usage: radio-probe <spotify:track|artist|album|playlist:ID | name>")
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

	// Resolve the seed URI. A bare name resolves to an artist; a spotify:
	// URI or 22-char id is taken as-is (defaulting a bare id to a track).
	var seedURI string
	switch {
	case strings.HasPrefix(arg, "spotify:"):
		seedURI = arg
	case base62.MatchString(arg):
		seedURI = "spotify:track:" + arg
	default:
		res, err := webapi.New(authMgr).Search(ctx, arg, []string{"artist"}, 10, 0)
		if err != nil {
			log.Fatalf("search: %v", err)
		}
		if res.Artists == nil || len(res.Artists.Items) == 0 {
			log.Fatalf("no artist found for %q", arg)
		}
		a := res.Artists.Items[0]
		for _, cand := range res.Artists.Items {
			if strings.EqualFold(cand.Name, arg) {
				a = cand
				break
			}
		}
		seedURI = "spotify:artist:" + a.ID
		fmt.Printf("resolved %q -> %s (%s)\n", arg, a.Name, seedURI)
	}
	parts := strings.Split(seedURI, ":")
	seedID := parts[len(parts)-1]
	fmt.Printf("seed: %s (id=%s)\n", seedURI, seedID)

	// Bring up a controller-mode session (spclient/AuthedGet needs it live).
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
	if err := s.StartWithToken("Aria-radio-probe", token, "", 0, librespot.Normalisation{}); err != nil {
		log.Fatalf("StartWithToken: %v", err)
	}
	select {
	case <-connected:
		fmt.Println("== session connected ==")
	case <-time.After(25 * time.Second):
		log.Fatal("timeout waiting for SESSION_CONNECTED")
	}
	time.Sleep(time.Second) // let the client-token settle
	defer func() { _ = s.Stop() }()

	for _, c := range candidates {
		u := strings.NewReplacer("{uri}", seedURI, "{id}", seedID).Replace(c.url)
		fmt.Printf("\n=== %s ===\nGET %s\n", c.name, u)
		body, err := s.AuthedGet(u)
		if err != nil {
			fmt.Printf("  ERR: %v\n", err)
			continue
		}
		text := string(body)
		fmt.Printf("  OK: %d bytes\n", len(body))
		// Report track-shaped signals so we can tell a station apart from
		// an error envelope that still returns 200.
		for _, marker := range []string{`"tracks"`, `"original_gid"`, `"gid"`, `spotify:track:`, `"uri"`, `"next_page_url"`, `"stationUri"`} {
			if strings.Contains(text, marker) {
				fmt.Printf("  HIT %s\n", marker)
			}
		}
		preview := text
		if len(preview) > 700 {
			preview = preview[:700]
		}
		fmt.Printf("  preview: %s\n", preview)
	}
}
