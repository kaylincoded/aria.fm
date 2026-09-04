package auth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// tokenServer is a fake Spotify token endpoint. handler runs per POST and
// decides the response; the form it received is parsed for the test.
type tokenServer struct {
	*httptest.Server
	hits  atomic.Int32
	forms chan url.Values
}

func newTokenServer(t *testing.T, respond func(form url.Values) (int, string)) *tokenServer {
	t.Helper()
	ts := &tokenServer{forms: make(chan url.Values, 8)}
	ts.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ts.hits.Add(1)
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		select {
		case ts.forms <- form:
		default:
		}
		status, resp := respond(form)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, resp)
	}))
	t.Cleanup(ts.Close)
	return ts
}

func okToken(url.Values) (int, string) { return http.StatusOK, okTokenBody }

// newSignInManager is a Manager whose loopback listener binds an ephemeral
// port and whose token endpoint is the fake server.
func newSignInManager(t *testing.T, tokenURL string) *Manager {
	t.Helper()
	return &Manager{
		cfg: Config{
			ClientID:    "cid",
			RedirectURI: "http://127.0.0.1:0/callback",
			Scopes:      []string{"user-read-private", "streaming"},
		},
		store:    &memStore{},
		http:     &http.Client{Timeout: 5 * time.Second},
		tokenURL: tokenURL,
	}
}

// stubOpenURL replaces the browser launcher for the test's duration and
// returns a counter of launches plus a channel that receives each URL.
func stubOpenURL(t *testing.T) (*atomic.Int32, <-chan string) {
	t.Helper()
	var n atomic.Int32
	urls := make(chan string, 4)
	prev := openURL
	openURL = func(u string) error {
		n.Add(1)
		urls <- u
		return nil
	}
	t.Cleanup(func() { openURL = prev })
	return &n, urls
}

func callbackURL(att *SignInAttempt, q url.Values) string {
	return "http://" + att.Addr().String() + att.path + "?" + q.Encode()
}

func waitErr(t *testing.T, errCh <-chan error) error {
	t.Helper()
	select {
	case err := <-errCh:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Wait did not return")
		return nil
	}
}

// The whole browser flow minus the browser: bind, redirect back with a code,
// exchange with a form that proves PKCE possession, install into the store.
func TestBeginSignIn_WaitInstallsToken(t *testing.T) {
	ts := newTokenServer(t, okToken)
	m := newSignInManager(t, ts.URL)
	launches, _ := stubOpenURL(t)

	att, err := m.BeginSignIn(context.Background())
	if err != nil {
		t.Fatalf("BeginSignIn: %v", err)
	}
	if launches.Load() != 0 {
		t.Fatal("BeginSignIn must not open a browser")
	}
	genBefore := m.authGen

	authURL, err := url.Parse(att.AuthorizeURL())
	if err != nil {
		t.Fatalf("AuthorizeURL parse: %v", err)
	}
	aq := authURL.Query()
	if aq.Get("client_id") != "cid" || aq.Get("response_type") != "code" || aq.Get("code_challenge_method") != "S256" {
		t.Fatalf("authorize URL missing PKCE fields: %s", att.AuthorizeURL())
	}
	if aq.Get("redirect_uri") != m.cfg.RedirectURI {
		t.Fatalf("redirect_uri = %q", aq.Get("redirect_uri"))
	}
	if aq.Get("scope") != "user-read-private streaming" {
		t.Fatalf("scope = %q", aq.Get("scope"))
	}

	errCh := make(chan error, 1)
	go func() { errCh <- att.Wait(context.Background()) }()

	resp, err := http.Get(callbackURL(att, url.Values{"code": {"C1"}, "state": {aq.Get("state")}}))
	if err != nil {
		t.Fatalf("GET callback: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != htmlSuccess {
		t.Fatalf("callback body is not htmlSuccess:\n%s", body)
	}

	if err := waitErr(t, errCh); err != nil {
		t.Fatalf("Wait: %v", err)
	}

	form := <-ts.forms
	if form.Get("grant_type") != "authorization_code" {
		t.Errorf("grant_type = %q", form.Get("grant_type"))
	}
	if form.Get("code") != "C1" {
		t.Errorf("code = %q", form.Get("code"))
	}
	if form.Get("redirect_uri") != m.cfg.RedirectURI {
		t.Errorf("redirect_uri = %q", form.Get("redirect_uri"))
	}
	if form.Get("client_id") != "cid" {
		t.Errorf("client_id = %q", form.Get("client_id"))
	}
	if challengeFor(form.Get("code_verifier")) != aq.Get("code_challenge") {
		t.Error("code_verifier does not hash to the code_challenge in the authorize URL")
	}

	saved, err := m.store.load()
	if err != nil {
		t.Fatalf("store.load: %v", err)
	}
	if saved.RefreshToken != "RT" || saved.AccessToken != "AT" {
		t.Errorf("stored token = %+v", saved)
	}
	if !m.IsSignedIn() {
		t.Error("IsSignedIn = false after Wait")
	}
	if m.authGen != genBefore+1 {
		t.Errorf("authGen = %d, want %d", m.authGen, genBefore+1)
	}
	if launches.Load() != 0 {
		t.Error("Wait must not open a browser")
	}
}

// Cancel is the only way out of a browser wait: the listener must close
// synchronously inside Wait so the next attempt can rebind the same port,
// the token endpoint must never be hit, and SignIn (not BeginSignIn) is
// what launches the browser, exactly once.
func TestSignInAttempt_CancelClosesListener(t *testing.T) {
	ts := newTokenServer(t, okToken)
	m := newSignInManager(t, ts.URL)
	launches, urls := stubOpenURL(t)

	// BeginSignIn + Wait: zero launches.
	att, err := m.BeginSignIn(context.Background())
	if err != nil {
		t.Fatalf("BeginSignIn: %v", err)
	}
	addr := att.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- att.Wait(ctx) }()
	cancel()
	if err := waitErr(t, errCh); !errors.Is(err, context.Canceled) {
		t.Fatalf("Wait after cancel = %v, want context.Canceled", err)
	}
	if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		c.Close()
		t.Fatalf("listener %s still accepting after cancelled Wait", addr)
	}
	if launches.Load() != 0 {
		t.Fatalf("BeginSignIn/Wait launched a browser %d times", launches.Load())
	}

	// SignIn: exactly one launch, then cancelled.
	ctx2, cancel2 := context.WithCancel(context.Background())
	errCh2 := make(chan error, 1)
	go func() { errCh2 <- m.SignIn(ctx2) }()
	select {
	case u := <-urls:
		if !strings.HasPrefix(u, authorizeEndpoint+"?") {
			t.Errorf("opened URL %q is not the authorize endpoint", u)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SignIn never opened the browser")
	}
	cancel2()
	if err := waitErr(t, errCh2); !errors.Is(err, context.Canceled) {
		t.Fatalf("SignIn after cancel = %v, want context.Canceled", err)
	}
	if launches.Load() != 1 {
		t.Errorf("SignIn launched the browser %d times, want 1", launches.Load())
	}
	if ts.hits.Load() != 0 {
		t.Errorf("token endpoint hit %d times on cancelled flows, want 0", ts.hits.Load())
	}
	if m.IsSignedIn() {
		t.Error("signed in after two cancelled attempts")
	}
}

// Every failure shape of the callback route maps to an exported sentinel,
// renders the string it always did, and never echoes raw query text into
// the page.
func TestServeCallback_DenialStateMismatchMissingCode(t *testing.T) {
	cases := []struct {
		name     string
		query    url.Values
		sentinel error
		rendered string
		body     string
	}{
		{
			name:     "denied",
			query:    url.Values{"error": {"access_denied"}, "state": {"S"}},
			sentinel: ErrConsentDenied,
			rendered: "auth: spotify denied: access_denied",
			body:     "Spotify returned: access_denied",
		},
		{
			name:     "denied with markup is escaped",
			query:    url.Values{"error": {"<script>alert(1)</script>"}, "state": {"S"}},
			sentinel: ErrConsentDenied,
			rendered: "auth: spotify denied: <script>alert(1)</script>",
			body:     "Spotify returned: &lt;script&gt;alert(1)&lt;/script&gt;",
		},
		{
			name:     "state mismatch",
			query:    url.Values{"code": {"C"}, "state": {"not-S"}},
			sentinel: ErrStateMismatch,
			rendered: "auth: state mismatch (possible CSRF)",
			body:     "State mismatch",
		},
		{
			name:     "missing code",
			query:    url.Values{"state": {"S"}},
			sentinel: ErrMissingCode,
			rendered: "auth: callback missing code",
			body:     "Missing authorization code",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resultCh := make(chan callbackResult, 1)
			h := callbackHandler("S", resultCh)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/callback?"+tc.query.Encode(), nil))

			res := <-resultCh
			if !errors.Is(res.err, tc.sentinel) {
				t.Fatalf("err = %v, not the sentinel %v", res.err, tc.sentinel)
			}
			if res.err.Error() != tc.rendered {
				t.Errorf("rendered = %q, want %q", res.err.Error(), tc.rendered)
			}
			body := rec.Body.String()
			if !strings.Contains(body, tc.body) {
				t.Errorf("body missing %q:\n%s", tc.body, body)
			}
			if strings.Contains(body, "<script>") {
				t.Errorf("raw markup echoed into the page:\n%s", body)
			}
		})
	}
}

// A second hit on the callback route after the first result is buffered
// must return immediately instead of parking its goroutine on the channel.
func TestServeCallback_SecondHitDoesNotBlock(t *testing.T) {
	resultCh := make(chan callbackResult, 1) // nobody reads: the buffer stays full
	h := callbackHandler("S", resultCh)

	first := httptest.NewRecorder()
	h.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/callback?code=C1&state=S", nil))

	done := make(chan struct{})
	go func() {
		defer close(done)
		second := httptest.NewRecorder()
		h.ServeHTTP(second, httptest.NewRequest(http.MethodGet, "/callback?code=C2&state=S", nil))
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("second callback hit blocked on the full result channel")
	}

	res := <-resultCh
	if res.code != "C1" {
		t.Errorf("buffered result code = %q, want the first hit C1", res.code)
	}
	select {
	case extra := <-resultCh:
		t.Errorf("unexpected second result %+v", extra)
	default:
	}
}

// A context that is already cancelled by the time the bind completes must
// not leave a live listener behind (nothing will ever Wait on it), and a
// busy port must surface as ErrBind.
func TestBeginSignIn_CancelledContextDoesNotLeakListener(t *testing.T) {
	m := newSignInManager(t, "http://unused.invalid")

	// Pin the port so we can probe it afterwards.
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	probe.Close()
	m.cfg.RedirectURI = fmt.Sprintf("http://127.0.0.1:%d/callback", port)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	att, err := m.BeginSignIn(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("BeginSignIn(cancelled) = %v, %v; want context.Canceled", att, err)
	}
	if att != nil {
		t.Fatal("BeginSignIn returned an attempt alongside an error")
	}
	// The port must be free again: a rebind succeeds.
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatalf("port %d still bound after cancelled BeginSignIn: %v", port, err)
	}
	defer ln.Close()

	// With the port now genuinely busy, BeginSignIn reports ErrBind.
	_, err = m.BeginSignIn(context.Background())
	if !errors.Is(err, ErrBind) {
		t.Fatalf("BeginSignIn on a busy port = %v, want ErrBind", err)
	}
	want := fmt.Sprintf("auth: bind 127.0.0.1:%d: ", port)
	if !strings.HasPrefix(err.Error(), want) {
		t.Errorf("rendered = %q, want prefix %q", err.Error(), want)
	}
}

// A token endpoint that answers but returns garbage is a deterministic
// failure, not a transient blip: exactly one attempt lands (no retry loop),
// the store stays empty, and Wait surfaces the wrapped exchange error so the
// caller can distinguish it from a cancellation.
func TestWait_TokenExchangeGarbageResponse(t *testing.T) {
	ts := newTokenServer(t, func(url.Values) (int, string) { return http.StatusOK, "not-json" })
	m := newSignInManager(t, ts.URL)

	att, err := m.BeginSignIn(context.Background())
	if err != nil {
		t.Fatalf("BeginSignIn: %v", err)
	}
	errCh := make(chan error, 1)
	go func() { errCh <- att.Wait(context.Background()) }()

	aq, _ := url.Parse(att.AuthorizeURL())
	resp, err := http.Get(callbackURL(att, url.Values{"code": {"C1"}, "state": {aq.Query().Get("state")}}))
	if err != nil {
		t.Fatalf("GET callback: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	if err := waitErr(t, errCh); !errors.Is(err, ErrTokenExchange) {
		t.Fatalf("Wait = %v, want an ErrTokenExchange-wrapped failure", err)
	}
	if ts.hits.Load() != 1 {
		t.Errorf("token endpoint hits = %d, want 1 (no retry on a deterministic failure)", ts.hits.Load())
	}
	if m.IsSignedIn() {
		t.Error("signed in after a garbage token response")
	}
	saved, err := m.store.load()
	if !errors.Is(err, ErrNotSignedIn) || saved != nil {
		t.Errorf("store after garbage response = %+v, %v; want empty", saved, err)
	}
}

// A cancel that lands while the exchange is on the wire must surface as the
// bare context.Canceled — one cancellation shape regardless of where it
// struck — rather than parking in a retry against a black-holing endpoint.
func TestWait_TokenExchangeCancellation(t *testing.T) {
	var hits atomic.Int32
	entered := make(chan struct{})
	stop := make(chan struct{})
	hang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		close(entered)
		select {
		case <-r.Context().Done(): // the client walked away
		case <-stop: // ...or the test is done; never wedge httptest.Close
		}
	}))
	t.Cleanup(func() { close(stop); hang.Close() })

	m := newSignInManager(t, hang.URL+"/token")
	att, err := m.BeginSignIn(context.Background())
	if err != nil {
		t.Fatalf("BeginSignIn: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- att.Wait(ctx) }()

	aq, _ := url.Parse(att.AuthorizeURL())
	resp, err := http.Get(callbackURL(att, url.Values{"code": {"C1"}, "state": {aq.Query().Get("state")}}))
	if err != nil {
		t.Fatalf("GET callback: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	<-entered // the exchange is on the wire
	cancel()
	if err := waitErr(t, errCh); !errors.Is(err, context.Canceled) {
		t.Fatalf("Wait after cancel mid-exchange = %v, want bare context.Canceled", err)
	}
	if hits.Load() != 1 {
		t.Errorf("token endpoint hits = %d, want 1 (one exchange started, none retried)", hits.Load())
	}
	if m.IsSignedIn() {
		t.Error("signed in after a cancelled exchange")
	}
}
