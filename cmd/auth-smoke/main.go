// Command auth-smoke verifies the Spotify OAuth PKCE flow end-to-end.
//
// Run with: go run ./cmd/auth-smoke
//
// First run: opens browser, completes consent, persists token to keyring.
// Subsequent runs: loads token from keyring, refreshes if expired, fetches
// /v1/me to confirm the access token actually works. Pass -logout to clear
// the persisted token.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"aria.fm/internal/auth"
)

const clientID = "1c4416e8bb8a4a09979dd5d7638c83a6"

var scopes = []string{
	"user-read-playback-state",
	"user-modify-playback-state",
	"user-read-currently-playing",
	"streaming",
	"user-library-read",
	"playlist-read-private",
	"playlist-read-collaborative",
	"user-read-private",
	"user-read-email",
}

func main() {
	logout := flag.Bool("logout", false, "clear persisted token and exit")
	flag.Parse()

	m, err := auth.New(auth.Config{
		ClientID:    clientID,
		RedirectURI: "http://127.0.0.1:8888/callback",
		Scopes:      scopes,
	})
	if err != nil {
		log.Fatalf("auth.New: %v", err)
	}

	if *logout {
		if err := m.SignOut(); err != nil {
			log.Fatalf("SignOut: %v", err)
		}
		fmt.Println("Signed out, keyring cleared.")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if !m.IsSignedIn() {
		fmt.Println("Not signed in — opening browser…")
		if err := m.SignIn(ctx); err != nil {
			log.Fatalf("SignIn: %v", err)
		}
		fmt.Println("Sign-in complete, token persisted to keyring.")
	} else {
		fmt.Println("Already signed in (refresh token loaded from keyring).")
	}

	token, err := m.GetAccessToken(ctx)
	if err != nil {
		log.Fatalf("GetAccessToken: %v", err)
	}
	fmt.Printf("Got access token (len=%d, first 12 chars: %s…)\n", len(token), token[:12])

	if err := verifyAgainstSpotify(ctx, token); err != nil {
		log.Fatalf("verify: %v", err)
	}

	fmt.Println("\nDone. Run with -logout to clear the persisted token.")
	os.Exit(0)
}

func verifyAgainstSpotify(ctx context.Context, token string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.spotify.com/v1/me", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("spotify /v1/me returned %d: %s", resp.StatusCode, string(body))
	}

	var me struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
		Product     string `json:"product"`
		Country     string `json:"country"`
	}
	if err := json.Unmarshal(body, &me); err != nil {
		return err
	}
	fmt.Printf("Spotify /v1/me OK: id=%s display=%q product=%s country=%s\n",
		me.ID, me.DisplayName, me.Product, me.Country)
	if me.Product != "premium" {
		fmt.Println("WARNING: account is not Premium — playback will fail later (Spotify SDK requires Premium).")
	}
	return nil
}
