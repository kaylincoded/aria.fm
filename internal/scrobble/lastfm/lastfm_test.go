package lastfm

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"aria.fm/internal/scrobble"
)

func TestSignMatchesLastFMsRecipe(t *testing.T) {
	// The recipe, by hand: names sorted, name+value run together, the
	// secret appended, md5 hex; format and callback left out.
	p := url.Values{"method": {"auth.getSession"}, "api_key": {"k"}, "token": {"t"}, "format": {"json"}}
	got := Sign(p, "secret")
	if len(got) != 32 {
		t.Fatalf("Sign gave %q, not md5 hex", got)
	}
	if got != md5hex("api_keykmethodauth.getSessiontokentsecret") {
		t.Fatalf("Sign = %s, want md5 of the sorted params and secret", got)
	}
}

func md5hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestCredentialsFromEnvironment(t *testing.T) {
	t.Setenv("ARIA_LASTFM_API_KEY", "")
	t.Setenv("ARIA_LASTFM_SECRET", "")
	if _, _, ok := Credentials(); ok {
		t.Fatal("a build with no key says it has one")
	}
	t.Setenv("ARIA_LASTFM_API_KEY", "key")
	t.Setenv("ARIA_LASTFM_SECRET", "sec")
	if k, s, ok := Credentials(); !ok || k != "key" || s != "sec" {
		t.Fatalf("Credentials() = %q %q %v", k, s, ok)
	}
}

// fakeLastFM checks every request's signature and answers by method.
type fakeLastFM struct {
	t       *testing.T
	mu      sync.Mutex
	secret  string
	calls   []url.Values
	answers map[string][]string // method → bodies in turn
}

func (f *fakeLastFM) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		f.t.Errorf("parse: %v", err)
	}
	p := r.Form
	sig := p.Get("api_sig")
	q := url.Values{}
	for k, v := range p {
		if k != "api_sig" {
			q[k] = v
		}
	}
	if Sign(q, f.secret) != sig {
		f.t.Errorf("%s: bad signature", p.Get("method"))
		_, _ = fmt.Fprint(w, `{"error":13,"message":"Invalid method signature supplied"}`)
		return
	}
	if p.Get("format") != "json" {
		f.t.Errorf("%s: format %q", p.Get("method"), p.Get("format"))
	}
	f.mu.Lock()
	f.calls = append(f.calls, p)
	m := p.Get("method")
	var body string
	if a := f.answers[m]; len(a) > 0 {
		body = a[0]
		if len(a) > 1 {
			f.answers[m] = a[1:]
		}
	}
	f.mu.Unlock()
	if strings.HasPrefix(body, "HTTP ") {
		var code int
		_, _ = fmt.Sscanf(body, "HTTP %d", &code)
		w.WriteHeader(code)
		return
	}
	_, _ = fmt.Fprint(w, body)
}

func newFake(t *testing.T, answers map[string][]string) (*Client, *fakeLastFM) {
	f := &fakeLastFM{t: t, secret: "shh", answers: answers}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c := New("key", "shh")
	c.API = srv.URL + "/2.0/"
	return c, f
}

func TestDesktopSignIn(t *testing.T) {
	c, f := newFake(t, map[string][]string{
		"auth.getToken": {`{"token":"tok123"}`},
		"auth.getSession": {
			`{"error":14,"message":"This token has not been authorized"}`,
			`{"session":{"name":"listener","key":"sk-abc","subscriber":0}}`,
		},
	})
	tok, err := c.Token()
	if err != nil || tok != "tok123" {
		t.Fatalf("Token() = %q, %v", tok, err)
	}
	if u := c.AuthURL(tok); u != DefaultAuth+"?api_key=key&token=tok123" {
		t.Fatalf("AuthURL = %s", u)
	}
	if _, _, err := c.Session(tok); !errors.Is(err, ErrNotApproved) {
		t.Fatalf("before approval: %v, want ErrNotApproved", err)
	}
	key, user, err := c.Session(tok)
	if err != nil || key != "sk-abc" || user != "listener" {
		t.Fatalf("Session() = %q %q %v", key, user, err)
	}
	if got := f.calls[1].Get("token"); got != "tok123" {
		t.Fatalf("getSession token %q", got)
	}
}

func TestNowPlayingAndScrobbleAreSignedWithTheSession(t *testing.T) {
	c, f := newFake(t, map[string][]string{
		"track.updateNowPlaying": {`{"nowplaying":{}}`},
		"track.scrobble": {`{"scrobbles":{"@attr":{"accepted":1,"ignored":1},"scrobble":[
			{"ignoredMessage":{"code":"0","#text":""}},
			{"ignoredMessage":{"code":"1","#text":"Artist was ignored"}}]}}`},
	})
	c.SessionKey = "sk-abc"
	l := scrobble.Listen{Key: "a", Artists: []string{"A", "B"}, Track: "T", Album: "Al", DurationMs: 201_500, StartedAtMs: 1_700_000_000_123}
	if err := c.NowPlaying(l); err != nil {
		t.Fatal(err)
	}
	np := f.calls[0]
	if np.Get("sk") != "sk-abc" || np.Get("artist") != "A, B" || np.Get("track") != "T" || np.Get("album") != "Al" || np.Get("duration") != "201" {
		t.Fatalf("updateNowPlaying params %v", np)
	}
	refused, err := c.Submit([]scrobble.Listen{l, {Key: "b", Artists: []string{"X"}, Track: "Y", StartedAtMs: 1_700_000_100_000}})
	if err != nil {
		t.Fatal(err)
	}
	sc := f.calls[1]
	if sc.Get("timestamp[0]") != "1700000000" || sc.Get("artist[1]") != "X" || sc.Get("track[1]") != "Y" || sc.Get("timestamp[1]") != "1700000100" {
		t.Fatalf("scrobble params %v", sc)
	}
	if len(refused) != 1 || refused[0].Key != "b" || !strings.Contains(refused[0].Reason, "artist") {
		t.Fatalf("refused %+v", refused)
	}
}

func TestScrobbleSingleAnswerIsAnObject(t *testing.T) {
	c, _ := newFake(t, map[string][]string{
		"track.scrobble": {`{"scrobbles":{"@attr":{"accepted":1,"ignored":0},"scrobble":{"ignoredMessage":{"code":"0","#text":""}}}}`},
	})
	c.SessionKey = "sk"
	refused, err := c.Submit([]scrobble.Listen{{Key: "a", Artists: []string{"A"}, Track: "T", StartedAtMs: 1000}})
	if err != nil || len(refused) != 0 {
		t.Fatalf("Submit = %v, %v", refused, err)
	}
}

func TestSubmitCapsAtFifty(t *testing.T) {
	c, f := newFake(t, map[string][]string{"track.scrobble": {`{"scrobbles":{"scrobble":[]}}`}})
	c.SessionKey = "sk"
	var ls []scrobble.Listen
	for i := range 60 {
		ls = append(ls, scrobble.Listen{Key: fmt.Sprint(i), Artists: []string{"A"}, Track: "T", StartedAtMs: int64(i) * 1000})
	}
	if _, err := c.Submit(ls); err != nil {
		t.Fatal(err)
	}
	if f.calls[0].Get("track[49]") == "" || f.calls[0].Get("track[50]") != "" {
		t.Fatal("a batch went over Last.fm's 50")
	}
}

func TestErrorsAreClassified(t *testing.T) {
	c, _ := newFake(t, map[string][]string{"track.scrobble": {
		`{"error":9,"message":"Invalid session key - Please re-authenticate"}`,
		`{"error":29,"message":"Rate limit exceeded"}`,
		`{"error":11,"message":"Service Offline"}`,
		"HTTP 503",
		`{"error":6,"message":"Invalid parameters"}`,
	}})
	c.SessionKey = "sk"
	one := []scrobble.Listen{{Key: "a", Artists: []string{"A"}, Track: "T", StartedAtMs: 1000}}
	var retry *scrobble.RetryError
	var refused *scrobble.RefusedError
	if _, err := c.Submit(one); !errors.Is(err, scrobble.ErrAuth) {
		t.Fatalf("error 9: %v, want ErrAuth", err)
	}
	for _, what := range []string{"rate limit", "offline", "503"} {
		if _, err := c.Submit(one); !errors.As(err, &retry) {
			t.Fatalf("%s: %v, want a retry", what, err)
		}
	}
	if _, err := c.Submit(one); !errors.As(err, &refused) {
		t.Fatalf("error 6: %v, want refused", err)
	}
}

func TestOfflineIsARetry(t *testing.T) {
	c := New("key", "shh")
	c.API = "http://127.0.0.1:1/2.0/"
	c.SessionKey = "sk"
	var retry *scrobble.RetryError
	if _, err := c.Submit([]scrobble.Listen{{Key: "a", Track: "T"}}); !errors.As(err, &retry) {
		t.Fatalf("offline: %v, want a retry", err)
	}
}

func TestNoSessionAsksForSignIn(t *testing.T) {
	c := New("key", "shh")
	if err := c.NowPlaying(scrobble.Listen{}); !errors.Is(err, scrobble.ErrAuth) {
		t.Fatalf("no session: %v", err)
	}
}
