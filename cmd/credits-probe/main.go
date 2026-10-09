// Command credits-probe checks whether aria.fm can fetch track credits.
// The public Web API has no credits endpoint; the desktop app's credits come
// from an internal spclient view, reached here through librespot's
// authenticated GET (the same path lyrics use).
//
// Self-authenticates from the keyring like cmd/spclient-probe (run
// cmd/auth-smoke once to sign in) and brings up a session because spclient
// needs one live.
//
//	go run ./cmd/credits-probe <trackId|track name>
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"regexp"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/internal/secretstore"
	"aria.fm/internal/webapi"
	"aria.fm/provider/spotify"
	"aria.fm/provider/spotify/auth"
)

var base62 = regexp.MustCompile(`^[A-Za-z0-9]{22}$`)

// The endpoint the web player uses.
const creditsURL = "https://spclient.wg.spotify.com/track-credits-view/v0/experimental/%s/credits"

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: credits-probe <trackId|track name>")
	}
	arg := os.Args[1]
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
	// The second grant: librespot has its own client-id (auth.SessionClientID),
	// and the Web API token gets INVALID_CREDENTIALS from the access point.
	sessionAuthMgr, err := auth.New(auth.Config{
		ClientID:    auth.SessionClientID,
		RedirectURI: auth.SessionRedirectURI,
		Scopes:      auth.SessionScopes,
		SecretKey:   auth.SessionTokenKey,
		Secrets:     secretstore.ForProvider(spotify.ID, spotify.LegacySecrets()),
	})
	if err != nil {
		log.Fatalf("auth.New (librespot grant): %v", err)
	}
	if !sessionAuthMgr.IsSignedIn() {
		log.Fatal("librespot grant missing — sign in through the app once")
	}
	sessionToken, err := sessionAuthMgr.GetAccessToken(ctx)
	if err != nil {
		log.Fatalf("GetAccessToken (librespot grant): %v", err)
	}

	trackID := arg
	if !base62.MatchString(arg) {
		res, err := webapi.New(authMgr).Search(ctx, arg, []string{"track"}, 5, 0)
		if err != nil {
			log.Fatalf("search: %v", err)
		}
		if res.Tracks == nil || len(res.Tracks.Items) == 0 {
			log.Fatalf("no track found for %q", arg)
		}
		t := res.Tracks.Items[0]
		trackID = t.ID
		fmt.Printf("resolved %q -> %s (%s)\n", arg, t.Name, trackID)
	}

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
	if err := s.StartWithToken("Aria-credits-probe", sessionToken, "", 0, librespot.Normalisation{}); err != nil {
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

	u := fmt.Sprintf(creditsURL, trackID)
	fmt.Printf("GET %s\n", u)
	body, err := s.AuthedGet(u)
	if err != nil {
		log.Fatalf("AuthedGet: %v\n\nTHE ANSWER: credits are NOT reachable this way.", err)
	}
	var pretty map[string]any
	if json.Unmarshal(body, &pretty) == nil {
		out, _ := json.MarshalIndent(pretty, "", "  ")
		fmt.Printf("\n%s\n", out)
	} else {
		fmt.Printf("\n%s\n", body)
	}
}
