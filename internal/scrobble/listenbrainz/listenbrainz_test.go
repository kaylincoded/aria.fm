package listenbrainz

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"aria.fm/internal/scrobble"
)

type fakeLB struct {
	mu     sync.Mutex
	token  string
	posts  []submission
	status []int
	header http.Header
}

func (f *fakeLB) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.header = r.Header.Clone()
	authorized := r.Header.Get("Authorization") == "Token "+f.token
	switch r.URL.Path {
	case "/1/validate-token":
		if !authorized {
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "message": "Token invalid.", "valid": false})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "message": "Token valid.", "valid": true, "user_name": "lbuser"})
	case "/1/submit-listens":
		if len(f.status) > 0 {
			code := f.status[0]
			f.status = f.status[1:]
			if code == http.StatusTooManyRequests {
				w.Header().Set("X-RateLimit-Reset-In", "7")
			}
			w.WriteHeader(code)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "error": "nope"})
			return
		}
		if !authorized {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 401, "error": "Invalid authorization token."})
			return
		}
		var s submission
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.posts = append(f.posts, s)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func newFake(t *testing.T) (*Client, *fakeLB) {
	f := &fakeLB{token: "good-token"}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return New(srv.URL+"/", "  good-token \n", "1.2.3"), f
}

func TestValidateNamesTheAccount(t *testing.T) {
	c, _ := newFake(t)
	user, err := c.Validate()
	if err != nil || user != "lbuser" {
		t.Fatalf("Validate() = %q, %v", user, err)
	}
	c.Token = "wrong"
	if _, err := c.Validate(); !errors.Is(err, ErrBadToken) {
		t.Fatalf("a wrong token: %v, want ErrBadToken", err)
	}
}

func TestSubmissionsCarryTheListen(t *testing.T) {
	c, f := newFake(t)
	l := scrobble.Listen{Key: "a", Artists: []string{"A", "B"}, Track: "T", Album: "Al", DurationMs: 201_500,
		StartedAtMs: 1_700_000_000_999, ShareURL: "https://open.example.com/track/xyz", ISRC: "USX123"}
	if err := c.NowPlaying(l); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Submit([]scrobble.Listen{l}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Submit([]scrobble.Listen{l, l}); err != nil {
		t.Fatal(err)
	}
	if len(f.posts) != 3 {
		t.Fatalf("posts %d", len(f.posts))
	}
	np, single, imp := f.posts[0], f.posts[1], f.posts[2]
	if np.ListenType != "playing_now" || np.Payload[0].ListenedAt != 0 {
		t.Fatalf("now playing %+v", np)
	}
	if single.ListenType != "single" || single.Payload[0].ListenedAt != 1_700_000_000 {
		t.Fatalf("single %+v", single)
	}
	if imp.ListenType != "import" || len(imp.Payload) != 2 {
		t.Fatalf("import %+v", imp)
	}
	m := single.Payload[0].Track
	if m.Artist != "A, B" || m.Track != "T" || m.Release != "Al" {
		t.Fatalf("metadata %+v", m)
	}
	info := m.Info
	want := map[string]any{
		"submission_client": "aria.fm", "submission_client_version": "1.2.3",
		"duration_ms": float64(201_500), "isrc": "USX123",
		"origin_url": "https://open.example.com/track/xyz", "music_service": "example.com",
	}
	for k, v := range want {
		if info[k] != v {
			t.Errorf("additional_info[%s] = %v, want %v", k, info[k], v)
		}
	}
	if names, _ := info["artist_names"].([]any); len(names) != 2 {
		t.Errorf("artist_names %v", info["artist_names"])
	}
}

func TestStatusesAreClassified(t *testing.T) {
	c, f := newFake(t)
	one := []scrobble.Listen{{Key: "a", Artists: []string{"A"}, Track: "T", StartedAtMs: 1000}}
	f.status = []int{http.StatusTooManyRequests, http.StatusBadGateway, http.StatusBadRequest}
	var retry *scrobble.RetryError
	if _, err := c.Submit(one); !errors.As(err, &retry) || retry.After != 7*time.Second {
		t.Fatalf("429: %v", err)
	}
	if _, err := c.Submit(one); !errors.As(err, &retry) {
		t.Fatalf("502: %v", err)
	}
	var refused *scrobble.RefusedError
	if _, err := c.Submit(one); !errors.As(err, &refused) {
		t.Fatalf("400: %v", err)
	}
	c.Token = "revoked"
	if _, err := c.Submit(one); !errors.Is(err, scrobble.ErrAuth) {
		t.Fatalf("401: %v, want ErrAuth", err)
	}
}

func TestServerAddress(t *testing.T) {
	cases := map[string]string{
		"":                           DefaultServer,
		"lb.example.org":             "https://lb.example.org",
		"http://10.0.0.2:8100/":      "http://10.0.0.2:8100",
		" https://lb.example.org/ ": "https://lb.example.org",
	}
	for in, want := range cases {
		if got := NormalizeServer(in); got != want {
			t.Errorf("NormalizeServer(%q) = %q, want %q", in, got, want)
		}
	}
	if ValidServer("ftp://x") || ValidServer("https://") {
		t.Error("an address with no host or a wrong scheme passed")
	}
}
