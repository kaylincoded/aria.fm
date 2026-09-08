// Command recentlyplayed-verify answers one question for bead aria.fm-wl67.3:
// did a reported play land in the Spotify Web API's
// /v1/me/player/recently-played feed — the feed aria reconciles off-aria
// plays from
// (~hourly, last 50 tracks, 30s+ streams only)?
//
// It runs a throwaway PKCE flow against Aria's registered client-id with
// the user-read-recently-played scope added (aria's normal grants lack it),
// keeps the token in memory only, then prints the feed with played-at
// timestamps. One consent click; nothing is persisted.
//
//	go run ./cmd/recentlyplayed-verify
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pkg/browser"

	"aria.fm/internal/auth"
)

var scopes = []string{"user-read-recently-played"}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	token, err := mintToken(ctx)
	if err != nil {
		log.Fatalf("mint token: %v", err)
	}

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://api.spotify.com/v1/me/player/recently-played?limit=20", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		log.Fatalf("recently-played: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		log.Fatalf("recently-played %s: %s", resp.Status, body)
	}

	var out struct {
		Items []struct {
			PlayedAt string `json:"played_at"`
			Track    struct {
				Name    string `json:"name"`
				Artists []struct {
					Name string `json:"name"`
				} `json:"artists"`
			} `json:"track"`
			Context *struct {
				URI string `json:"uri"`
			} `json:"context"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		log.Fatalf("decode: %v", err)
	}
	fmt.Printf("Web API recently-played (%d items — the off-aria reconcile source):\n", len(out.Items))
	for _, it := range out.Items {
		artist := ""
		if len(it.Track.Artists) > 0 {
			artist = it.Track.Artists[0].Name
		}
		ctx := ""
		if it.Context != nil {
			ctx = it.Context.URI
		}
		fmt.Printf("  %s  %s — %s  [ctx %s]\n", it.PlayedAt, it.Track.Name, artist, ctx)
	}
}

func mintToken(ctx context.Context) (string, error) {
	verifier := randB64(64)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	state := randB64(16)

	u, err := url.Parse(auth.DefaultRedirectURI)
	if err != nil {
		return "", err
	}
	ln, err := net.Listen("tcp", u.Host)
	if err != nil {
		return "", fmt.Errorf("bind %s: %w", u.Host, err)
	}
	defer func() { _ = ln.Close() }()

	authURL := "https://accounts.spotify.com/authorize?" + url.Values{
		"client_id":             {auth.DefaultClientID},
		"response_type":         {"code"},
		"redirect_uri":          {auth.DefaultRedirectURI},
		"scope":                 {strings.Join(scopes, " ")},
		"code_challenge_method": {"S256"},
		"code_challenge":        {challenge},
		"state":                 {state},
	}.Encode()
	log.Printf("awaiting consent — if no browser opens, visit:\n%s", authURL)
	go func() { _ = browser.OpenURL(authURL) }()

	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if e := q.Get("error"); e != "" {
			http.Error(w, "denied: "+e, http.StatusBadRequest)
			errCh <- fmt.Errorf("consent denied: %s", e)
			return
		}
		if q.Get("state") != state {
			http.Error(w, "state mismatch", http.StatusBadRequest)
			errCh <- fmt.Errorf("state mismatch")
			return
		}
		_, _ = io.WriteString(w, "recentlyplayed-verify: got it, you can close this tab.")
		codeCh <- q.Get("code")
	})}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	var code string
	select {
	case code = <-codeCh:
	case err := <-errCh:
		return "", err
	case <-ctx.Done():
		return "", ctx.Err()
	}

	resp, err := http.PostForm("https://accounts.spotify.com/api/token", url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {auth.DefaultRedirectURI},
		"client_id":     {auth.DefaultClientID},
		"code_verifier": {verifier},
	})
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token exchange %s: %s", resp.Status, body)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		Scope       string `json:"scope"`
	}
	if err := json.Unmarshal(body, &tok); err != nil {
		return "", err
	}
	log.Printf("granted scopes: %s", tok.Scope)
	return tok.AccessToken, nil
}

func randB64(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		log.Fatalf("rand: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
