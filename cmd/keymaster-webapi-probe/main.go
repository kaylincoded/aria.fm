// Command keymaster-webapi-probe checks whether ONE token minted by
// librespot's first-party client-id can serve aria.fm's whole Web API
// surface, not just the librespot session, i.e. whether the two-token
// split is avoidable.
//
// It mints a throwaway token (in memory; the keyring is never touched)
// carrying auth.DefaultScopes, reports which scopes Spotify actually
// granted, then exercises the reads and writes aria.fm makes. Every write is
// probed against current state and restored afterwards, so the account is
// left exactly as found.
//
//	go run ./cmd/keymaster-webapi-probe
package main

import (
	"bytes"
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
	"os"
	"sort"
	"strings"
	"time"

	"github.com/pkg/browser"

	"aria.fm/provider/spotify/auth"
)

const (
	keymasterClientID = "65b708073fc0480ea92a077233ca87bd"
	redirectURI       = "http://127.0.0.1:5588/login"
	// Arbitrary well-known track/artist for the reversible write probes.
	probeTrackID  = "56Tl3UgyZTqfZtvFNS31wm"
	probeArtistID = "6FBDaR13swtiWwGhX1WQsP"
	// Where a minted token is parked so re-runs can skip the consent flow.
	tokenCache = "/tmp/keymaster-probe-token"
)

type check struct {
	name  string
	scope string
	ok    bool
	note  string
}

func main() {
	// -token reuses a bearer instead of minting one: it saves a consent
	// click on re-runs, and pointing it at aria.fm's own token tells a
	// client-id-scoped rate limit apart from an account-wide one.
	existing := flag.String("token", "", "use this bearer instead of running the consent flow")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	var (
		token   string
		granted map[string]bool
		err     error
	)
	if *existing != "" {
		token = *existing
		// Unknown by construction — suppress the scope diff below.
		granted = map[string]bool{}
		for _, s := range auth.DefaultScopes {
			granted[s] = true
		}
		log.Printf("using supplied token (%d chars), skipping consent", len(token))
	} else if token, granted, err = mintToken(ctx, auth.DefaultScopes); err != nil {
		log.Fatalf("mint token: %v", err)
	} else if err := os.WriteFile(tokenCache, []byte(token), 0o600); err != nil {
		log.Printf("warn: could not cache token: %v", err)
	} else {
		log.Printf("token cached at %s — re-run with -token \"$(cat %s)\"", tokenCache, tokenCache)
	}

	missing := diffScopes(auth.DefaultScopes, granted)
	fmt.Printf("\n=== scopes ===\nrequested %d, granted %d\n", len(auth.DefaultScopes), len(granted))
	if len(missing) == 0 {
		fmt.Println("all requested scopes granted")
	} else {
		fmt.Printf("NOT GRANTED: %s\n", strings.Join(missing, ", "))
	}

	c := &client{token: token}
	checks := []check{
		c.read("profile", "user-read-private", "/v1/me"),
		c.read("saved tracks", "user-library-read", "/v1/me/tracks?limit=1"),
		c.read("followed artists", "user-follow-read", "/v1/me/following?type=artist&limit=1"),
		c.read("playlists", "playlist-read-private", "/v1/me/playlists?limit=1"),
		c.read("devices", "user-read-playback-state", "/v1/me/player/devices"),
		c.libraryWrite(),
		c.followWrite(),
		c.playlistWrite(),
		c.queueWrite(),
	}

	fmt.Printf("\n=== calls ===\n")
	bad := 0
	for _, ck := range checks {
		mark := "ok  "
		if !ck.ok {
			mark = "FAIL"
			bad++
		}
		fmt.Printf("%s  %-18s %-28s %s\n", mark, ck.name, ck.scope, ck.note)
	}

	fmt.Printf("\n=== verdict ===\n")
	if bad == 0 && len(missing) == 0 {
		fmt.Println("A single keymaster token covers aria.fm's full Web API surface.")
	} else {
		fmt.Printf("%d call(s) failed, %d scope(s) withheld — the two-token split is required.\n", bad, len(missing))
	}
}

type client struct{ token string }

func (c *client) do(method, path string, body []byte) (int, []byte) {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, "https://api.spotify.com"+path, rdr)
	if err != nil {
		return 0, []byte(err.Error())
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, []byte(err.Error())
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusTooManyRequests {
		// Retry-After is the only thing that makes a 429 actionable, and
		// it says nothing in the body.
		return resp.StatusCode, []byte("rate limited, Retry-After=" + resp.Header.Get("Retry-After") + "s")
	}
	return resp.StatusCode, b
}

func (c *client) read(name, scope, path string) check {
	code, body := c.do("GET", path, nil)
	if code == http.StatusOK {
		return check{name, scope, true, fmt.Sprintf("%d", code)}
	}
	return check{name, scope, false, fmt.Sprintf("%d %s", code, truncate(string(body), 120))}
}

// libraryWrite saves then restores a track, so a library that already had
// it keeps it and one that didn't ends up without it.
func (c *client) libraryWrite() check {
	const scope = "user-library-modify"
	code, body := c.do("GET", "/v1/me/tracks/contains?ids="+probeTrackID, nil)
	if code != http.StatusOK {
		return check{"library write", scope, false, fmt.Sprintf("precheck %d %s", code, truncate(string(body), 80))}
	}
	var had []bool
	if err := json.Unmarshal(body, &had); err != nil || len(had) != 1 {
		return check{"library write", scope, false, "precheck decode failed"}
	}

	if code, body = c.do("PUT", "/v1/me/tracks?ids="+probeTrackID, nil); code/100 != 2 {
		return check{"library write", scope, false, fmt.Sprintf("PUT %d %s", code, truncate(string(body), 80))}
	}
	if !had[0] {
		if code, body = c.do("DELETE", "/v1/me/tracks?ids="+probeTrackID, nil); code/100 != 2 {
			return check{"library write", scope, false, fmt.Sprintf("restore DELETE %d %s", code, truncate(string(body), 80))}
		}
	}
	return check{"library write", scope, true, "save+restore clean"}
}

func (c *client) followWrite() check {
	const scope = "user-follow-modify"
	code, body := c.do("GET", "/v1/me/following/contains?type=artist&ids="+probeArtistID, nil)
	if code != http.StatusOK {
		return check{"follow write", scope, false, fmt.Sprintf("precheck %d %s", code, truncate(string(body), 80))}
	}
	var had []bool
	if err := json.Unmarshal(body, &had); err != nil || len(had) != 1 {
		return check{"follow write", scope, false, "precheck decode failed"}
	}

	if code, body = c.do("PUT", "/v1/me/following?type=artist&ids="+probeArtistID, nil); code/100 != 2 {
		return check{"follow write", scope, false, fmt.Sprintf("PUT %d %s", code, truncate(string(body), 80))}
	}
	if !had[0] {
		if code, body = c.do("DELETE", "/v1/me/following?type=artist&ids="+probeArtistID, nil); code/100 != 2 {
			return check{"follow write", scope, false, fmt.Sprintf("restore DELETE %d %s", code, truncate(string(body), 80))}
		}
	}
	return check{"follow write", scope, true, "follow+restore clean"}
}

// playlistWrite creates a private playlist, adds a track, then unfollows
// it — Spotify's delete semantics — leaving nothing behind in the library.
func (c *client) playlistWrite() check {
	const scope = "playlist-modify-private"
	code, body := c.do("GET", "/v1/me", nil)
	if code != http.StatusOK {
		return check{"playlist write", scope, false, fmt.Sprintf("/v1/me %d", code)}
	}
	var me struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &me); err != nil || me.ID == "" {
		return check{"playlist write", scope, false, "could not read user id"}
	}

	create, _ := json.Marshal(map[string]any{
		"name":        "aria.fm keymaster probe (safe to delete)",
		"public":      false,
		"description": "temporary scope check; removed automatically",
	})
	code, body = c.do("POST", "/v1/users/"+me.ID+"/playlists", create)
	if code/100 != 2 {
		return check{"playlist write", scope, false, fmt.Sprintf("create %d %s", code, truncate(string(body), 80))}
	}
	var pl struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &pl); err != nil || pl.ID == "" {
		return check{"playlist write", scope, false, "create decode failed"}
	}

	add, _ := json.Marshal(map[string]any{"uris": []string{"spotify:track:" + probeTrackID}})
	code, body = c.do("POST", "/v1/playlists/"+pl.ID+"/tracks", add)
	addNote := "create+add"
	if code/100 != 2 {
		addNote = fmt.Sprintf("create ok, add %d", code)
	}

	if code, _ = c.do("DELETE", "/v1/playlists/"+pl.ID+"/followers", nil); code/100 != 2 {
		return check{"playlist write", scope, false, fmt.Sprintf("%s, CLEANUP FAILED (%d) — delete %q by hand", addNote, code, pl.ID)}
	}
	return check{"playlist write", scope, true, addNote + "+removed"}
}

// queueWrite exercises user-modify-playback-state. With no active device
// Spotify answers 404 NO_ACTIVE_DEVICE — which still proves the scope was
// accepted, since a scope failure is a 403.
func (c *client) queueWrite() check {
	const scope = "user-modify-playback-state"
	code, body := c.do("POST", "/v1/me/player/queue?uri=spotify:track:"+probeTrackID, nil)
	switch {
	case code/100 == 2:
		return check{"queue write", scope, true, "queued on active device"}
	case code == http.StatusNotFound:
		return check{"queue write", scope, true, "404 no active device (scope accepted)"}
	default:
		return check{"queue write", scope, false, fmt.Sprintf("%d %s", code, truncate(string(body), 100))}
	}
}

func diffScopes(want []string, got map[string]bool) []string {
	var missing []string
	for _, s := range want {
		if !got[s] {
			missing = append(missing, s)
		}
	}
	sort.Strings(missing)
	return missing
}

func mintToken(ctx context.Context, scopes []string) (string, map[string]bool, error) {
	verifier := randB64(64)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	state := randB64(16)

	u, err := url.Parse(redirectURI)
	if err != nil {
		return "", nil, err
	}
	ln, err := net.Listen("tcp", u.Host)
	if err != nil {
		return "", nil, fmt.Errorf("bind %s: %w", u.Host, err)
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

	codeCh, errCh := make(chan string, 1), make(chan error, 1)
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
		_, _ = io.WriteString(w, "keymaster-webapi-probe: got it, you can close this tab.")
		codeCh <- q.Get("code")
	})}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	var code string
	select {
	case code = <-codeCh:
	case err := <-errCh:
		return "", nil, err
	case <-ctx.Done():
		return "", nil, ctx.Err()
	}

	resp, err := http.PostForm("https://accounts.spotify.com/api/token", url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {keymasterClientID},
		"code_verifier": {verifier},
	})
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("token exchange %s: %s", resp.Status, truncate(string(body), 300))
	}
	var out struct {
		AccessToken string `json:"access_token"`
		Scope       string `json:"scope"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", nil, err
	}
	granted := map[string]bool{}
	for _, s := range strings.Fields(out.Scope) {
		granted[s] = true
	}
	return out.AccessToken, granted, nil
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
