// Command spclient-probe explores how to fetch an artist's monthly
// listeners (bead aria.fm-e9d). It self-authenticates from the keyring
// (like the app — run cmd/auth-smoke once to sign in), resolves an artist
// name to an id via the Web API, brings up a controller-mode session, then
// fires the pathfinder queryArtistOverview GraphQL query through the
// authenticated-GET FFI and reports whether monthlyListeners came back.
//
//	go run ./cmd/spclient-probe "STRFKR"
//	go run ./cmd/spclient-probe -hash <sha256> 0gxyHStUsqpMadRV0Di1Qt
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/url"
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

func main() {
	hash := flag.String("hash", "eafb1620d783ece118e72fbfede2b0064483e029d3c1aafafa1c2de0e25a89e7",
		"queryArtistOverview persisted-query sha256Hash")
	flag.Parse()
	arg := flag.Arg(0)
	if arg == "" {
		log.Fatal("usage: spclient-probe [-hash H] <artist name or 22-char id>")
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

	// Resolve the artist id (Web API search unless the arg is already an id).
	artistID := arg
	if !base62.MatchString(arg) {
		res, err := webapi.New(authMgr).Search(ctx, arg, []string{"artist"}, 10, 0)
		if err != nil {
			log.Fatalf("search: %v", err)
		}
		if res.Artists == nil || len(res.Artists.Items) == 0 {
			log.Fatalf("no artist found for %q", arg)
		}
		// Prefer an exact (case-insensitive) name match; Spotify's relevance
		// can otherwise rank a more popular near-match first.
		a := res.Artists.Items[0]
		for _, cand := range res.Artists.Items {
			if strings.EqualFold(cand.Name, arg) {
				a = cand
				break
			}
		}
		artistID = a.ID
		fmt.Printf("resolved %q -> %s (%s)\n", arg, a.Name, artistID)
	}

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
	if err := s.StartWithToken("Aria-probe", token, "", 0, librespot.Normalisation{}); err != nil {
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

	vars := fmt.Sprintf(`{"uri":"spotify:artist:%s","locale":"","includePrerelease":true}`, artistID)
	ext := fmt.Sprintf(`{"persistedQuery":{"version":1,"sha256Hash":"%s"}}`, *hash)
	u := "https://api-partner.spotify.com/pathfinder/v1/query?operationName=queryArtistOverview" +
		"&variables=" + url.QueryEscape(vars) + "&extensions=" + url.QueryEscape(ext)

	fmt.Printf("GET %s\n", u)
	body, err := s.AuthedGet(u)
	if err != nil {
		fmt.Printf("ERR: %v\n", err)
		return
	}
	text := string(body)
	fmt.Printf("OK: %d bytes\n", len(body))
	if i := strings.Index(text, "monthlyListeners"); i >= 0 {
		end := min(i+140, len(text))
		fmt.Printf(">>> monthlyListeners FOUND: ...%s...\n", text[max(i-20, 0):end])
		// Related artists ride the same overview payload (aria.fm-o94.1).
		if j := strings.Index(text, `"relatedArtists"`); j >= 0 {
			end := min(j+600, len(text))
			fmt.Printf(">>> relatedArtists FOUND: ...%s...\n", text[j:end])
		} else {
			fmt.Println(">>> relatedArtists NOT in payload")
		}
	} else {
		preview := text
		if len(preview) > 1500 {
			preview = preview[:1500]
		}
		fmt.Printf("no monthlyListeners — preview:\n%s\n", preview)
	}
}
