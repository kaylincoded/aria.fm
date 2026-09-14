// Command keymaster-probe answers one question: does a session whose AP
// token was minted by librespot's own first-party client-id get past the
// spclient connect-state PUT that 403s for Aria's registered client-id?
//
// It runs its own throwaway PKCE flow against KEYMASTER_CLIENT_ID and
// keeps the result in memory — nothing touches the keyring, so the token
// internal/auth persists for the Web API is left alone.
//
//	go run ./cmd/keymaster-probe spotify:track:56Tl3UgyZTqfZtvFNS31wm
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pkg/browser"

	"aria.fm/internal/librespot"
)

// librespot's SessionConfig::default_for_os client-id for everything that
// isn't android/ios, and the loopback URI its OAuth flow registers.
const (
	keymasterClientID = "65b708073fc0480ea92a077233ca87bd"
	redirectURI       = "http://127.0.0.1:5588/login"
	deviceName        = "Aria-keymaster-probe"
)

// librespot's OAUTH_SCOPES, minus the first-party-only entries a
// third-party consent screen would reject anyway — we only need enough to
// reach connect-state.
var scopes = []string{
	"app-remote-control",
	"streaming",
	"user-modify-playback-state",
	"user-read-playback-state",
	"user-read-currently-playing",
	"user-read-private",
	"user-read-email",
}

func main() {
	flag.Parse()
	seed := flag.Arg(0)
	if seed == "" || !strings.HasPrefix(seed, "spotify:") {
		log.Fatal("usage: keymaster-probe <spotify:track|artist|album|playlist:ID>")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	token, err := mintToken(ctx)
	if err != nil {
		log.Fatalf("mint token: %v", err)
	}
	log.Printf("keymaster access token: %d chars", len(token))

	s, err := librespot.Open()
	if err != nil {
		log.Fatalf("Open: %v", err)
	}
	log.Printf("cdylib: %s (v%s)", s.Path(), s.Version())

	connected := make(chan struct{}, 1)
	s.RegisterEventHandler(func(t int, payload string) {
		log.Printf("event %d: %s", t, payload)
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
		log.Print("== session connected ==")
	case <-time.After(25 * time.Second):
		log.Fatal("timeout waiting for SESSION_CONNECTED")
	}
	defer func() { _ = s.Stop() }()

	// Give Spirc time to attempt the connect-state PUT — that request is
	// the whole point, and it lands a beat after SESSION_CONNECTED.
	time.Sleep(5 * time.Second)

	raw, err := s.GetAutoplayContext(seed)
	if err != nil {
		log.Fatalf("GetAutoplayContext(%s): %v", seed, err)
	}
	fmt.Printf("== station resolved, %d bytes ==\n%s\n", len(raw), truncate(string(raw), 600))
}

// mintToken runs PKCE against the keymaster client-id and returns the
// access token. In-memory only: no refresh token is kept, no store is
// written.
func mintToken(ctx context.Context) (string, error) {
	verifier := randB64(64)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	state := randB64(16)

	u, err := url.Parse(redirectURI)
	if err != nil {
		return "", err
	}
	ln, err := net.Listen("tcp", u.Host)
	if err != nil {
		return "", fmt.Errorf("bind %s: %w", u.Host, err)
	}
	defer func() { _ = ln.Close() }()

	authURL := "https://accounts.spotify.com/authorize?" + url.Values{
		"client_id":             {keymasterClientID},
		"response_type":         {"code"},
		"redirect_uri":          {redirectURI},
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
		_, _ = io.WriteString(w, "keymaster-probe: got it, you can close this tab.")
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
		"redirect_uri":  {redirectURI},
		"client_id":     {keymasterClientID},
		"code_verifier": {verifier},
	})
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token exchange %s: %s", resp.Status, truncate(string(body), 300))
	}
	var out struct {
		AccessToken string `json:"access_token"`
		Scope       string `json:"scope"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	log.Printf("granted scopes: %s", out.Scope)
	return out.AccessToken, nil
}

func randB64(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		log.Fatalf("rand: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
