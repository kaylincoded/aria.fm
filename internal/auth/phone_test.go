package auth

import (
	"context"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeClock is an injectable Now. Atomic because handlers read it under
// p.mu while the test advances it from outside.
type fakeClock struct{ ns atomic.Int64 }

func newFakeClock() *fakeClock {
	c := &fakeClock{}
	c.ns.Store(time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC).UnixNano())
	return c
}

func (c *fakeClock) Now() time.Time      { return time.Unix(0, c.ns.Load()) }
func (c *fakeClock) Set(t time.Time)     { c.ns.Store(t.UnixNano()) }
func (c *fakeClock) Add(d time.Duration) { c.ns.Add(int64(d)) }

const testSiteRedirect = "https://example.test/auth/callback"

func newPhoneManager(t *testing.T, tokenURL string) *Manager {
	t.Helper()
	return &Manager{
		cfg: Config{
			ClientID:    "cid",
			RedirectURI: DefaultRedirectURI,
			Scopes:      []string{"user-read-private", "streaming"},
		},
		store:    &memStore{},
		http:     &http.Client{Timeout: 5 * time.Second},
		tokenURL: tokenURL,
	}
}

func startTestLink(t *testing.T, m *Manager, clock *fakeClock) *PhoneLink {
	t.Helper()
	p, err := m.StartPhoneLink(context.Background(), PhoneLinkOptions{
		Bind:         "127.0.0.1:0",
		AdvertiseIP:  net.IPv4(127, 0, 0, 1),
		SiteRedirect: testSiteRedirect,
		Now:          clock.Now,
	})
	if err != nil {
		t.Fatalf("StartPhoneLink: %v", err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return p
}

// noRedirect captures 3xx responses instead of following them.
var noRedirect = &http.Client{
	Timeout: 5 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// linkParts splits a LinkURL into (hostport, nonce).
func linkParts(t *testing.T, linkURL string) (string, string) {
	t.Helper()
	u, err := url.Parse(linkURL)
	if err != nil {
		t.Fatalf("parse %q: %v", linkURL, err)
	}
	nonce := strings.TrimPrefix(u.Path, "/link/")
	if nonce == "" || nonce == u.Path {
		t.Fatalf("LinkURL %q has no /link/<nonce> path", linkURL)
	}
	return u.Host, nonce
}

func doGet(t *testing.T, rawURL string) (*http.Response, string) {
	t.Helper()
	resp, err := noRedirect.Get(rawURL)
	if err != nil {
		t.Fatalf("GET %s: %v", rawURL, err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, string(body)
}

// scan GETs /link and returns the authorize redirect's query.
func scan(t *testing.T, linkURL string) url.Values {
	t.Helper()
	resp, _ := doGet(t, linkURL)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("GET %s = %d, want 302", linkURL, resp.StatusCode)
	}
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("Location parse: %v", err)
	}
	if got := loc.Scheme + "://" + loc.Host + loc.Path; got != authorizeEndpoint {
		t.Fatalf("Location = %s, want %s", got, authorizeEndpoint)
	}
	return loc.Query()
}

// hasTitle reports whether body renders spec's title (escaped, as served).
func hasTitle(body string, spec phonePageSpec) bool {
	return strings.Contains(body, "<h1>"+html.EscapeString(spec.title)+"</h1>")
}

func callbackFor(hostport string, q url.Values) string {
	return "http://" + hostport + "/callback?" + q.Encode()
}

func nextEvent(t *testing.T, p *PhoneLink) PhoneEvent {
	t.Helper()
	select {
	case ev, ok := <-p.Events():
		if !ok {
			t.Fatal("Events closed while waiting for an event")
		}
		return ev
	case <-time.After(5 * time.Second):
		t.Fatal("no event within 5s")
		return PhoneEvent{}
	}
}

func expectEvent(t *testing.T, p *PhoneLink, kind PhoneEventKind) PhoneEvent {
	t.Helper()
	ev := nextEvent(t, p)
	if ev.Kind != kind {
		t.Fatalf("event kind = %d, want %d (%+v)", ev.Kind, kind, ev)
	}
	return ev
}

func expectNoEvent(t *testing.T, p *PhoneLink) {
	t.Helper()
	select {
	case ev := <-p.Events():
		t.Fatalf("unexpected event %+v", ev)
	default:
	}
}

func expectHeaders(t *testing.T, resp *http.Response) {
	t.Helper()
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
	if got := resp.Header.Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q", got)
	}
	if resp.StatusCode != http.StatusFound {
		if got := resp.Header.Get("Content-Type"); got != "text/html; charset=utf-8" {
			t.Errorf("Content-Type = %q", got)
		}
	}
}

// /link redirects to Spotify with our client, the site redirect and a state
// that binds the nonce to the advertised host:port. It is not consumed: a
// second GET redirects again; only the first GET is a scan; HEAD is a look.
func TestPhoneLink_LinkRedirectsToSpotify(t *testing.T) {
	ts := newTokenServer(t, okToken)
	m := newPhoneManager(t, ts.URL)
	p := startTestLink(t, m, newFakeClock())

	linkURL := p.LinkURL()
	hostport, nonce := linkParts(t, linkURL)
	if !strings.HasPrefix(hostport, "127.0.0.1:") {
		t.Fatalf("hostport = %q, want 127.0.0.1:<port>", hostport)
	}
	if len(nonce) != 22 || strings.ContainsAny(nonce, ".+/=") {
		t.Fatalf("nonce %q is not 22 chars of base64url", nonce)
	}
	if exp := p.ExpiresAt(); !exp.After(time.Unix(0, 0)) {
		t.Fatalf("ExpiresAt = %v", exp)
	}

	resp, _ := doGet(t, linkURL)
	expectHeaders(t, resp)
	q := scan(t, linkURL) // second GET: still 302
	if q.Get("client_id") != "cid" {
		t.Errorf("client_id = %q", q.Get("client_id"))
	}
	if q.Get("redirect_uri") != testSiteRedirect {
		t.Errorf("redirect_uri = %q, want SiteRedirect", q.Get("redirect_uri"))
	}
	if q.Get("scope") != "user-read-private streaming" {
		t.Errorf("scope = %q", q.Get("scope"))
	}
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		t.Errorf("PKCE fields missing: %v", q)
	}
	if want := nonce + "." + hostport; q.Get("state") != want {
		t.Errorf("state = %q, want %q", q.Get("state"), want)
	}

	expectEvent(t, p, PhoneScanned)
	expectNoEvent(t, p) // two GETs, one scan

	req, _ := http.NewRequest(http.MethodHead, linkURL, nil)
	hresp, err := noRedirect.Do(req)
	if err != nil {
		t.Fatalf("HEAD: %v", err)
	}
	hresp.Body.Close()
	if hresp.StatusCode != http.StatusFound {
		t.Errorf("HEAD = %d, want 302", hresp.StatusCode)
	}
	expectNoEvent(t, p)

	// Unknown nonce → expired page, no event.
	eresp, body := doGet(t, "http://"+hostport+"/link/AAAAAAAAAAAAAAAAAAAAAA")
	if eresp.StatusCode != http.StatusGone || !hasTitle(body, phonePageExpired) {
		t.Errorf("unknown nonce = %d %q", eresp.StatusCode, body)
	}
	expectNoEvent(t, p)

	// Anything else is the mux's 404.
	oresp, _ := doGet(t, "http://"+hostport+"/")
	if oresp.StatusCode != http.StatusNotFound {
		t.Errorf("GET / = %d, want 404", oresp.StatusCode)
	}
}

// A valid callback exchanges the code against the site redirect with the
// verifier minted for that nonce, installs the token once, and answers a
// replay with 409 without a second exchange.
func TestPhoneLink_CallbackInstallsOnce(t *testing.T) {
	ts := newTokenServer(t, okToken)
	m := newPhoneManager(t, ts.URL)
	p := startTestLink(t, m, newFakeClock())

	linkURL := p.LinkURL()
	hostport, _ := linkParts(t, linkURL)
	aq := scan(t, linkURL)
	expectEvent(t, p, PhoneScanned)

	cb := callbackFor(hostport, url.Values{"code": {"C1"}, "state": {aq.Get("state")}})
	resp, body := doGet(t, cb)
	expectHeaders(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "Done.") {
		t.Fatalf("callback = %d %q", resp.StatusCode, body)
	}
	expectEvent(t, p, PhoneLinked)

	form := <-ts.forms
	if form.Get("grant_type") != "authorization_code" || form.Get("code") != "C1" {
		t.Errorf("exchange form = %v", form)
	}
	if form.Get("redirect_uri") != testSiteRedirect {
		t.Errorf("redirect_uri = %q, want SiteRedirect", form.Get("redirect_uri"))
	}
	if challengeFor(form.Get("code_verifier")) != aq.Get("code_challenge") {
		t.Error("code_verifier does not hash to the code_challenge from /link")
	}
	if !m.IsSignedIn() {
		t.Error("token not installed")
	}
	if saved, err := m.store.load(); err != nil || saved.RefreshToken != "RT" {
		t.Errorf("stored = %+v, %v", saved, err)
	}

	resp2, body2 := doGet(t, cb)
	if resp2.StatusCode != http.StatusConflict || !hasTitle(body2, phonePageUsed) {
		t.Errorf("replay = %d %q, want 409 used page", resp2.StatusCode, body2)
	}
	if ts.hits.Load() != 1 {
		t.Errorf("token endpoint hits = %d, want 1", ts.hits.Load())
	}
	expectNoEvent(t, p)
}

// A state whose nonce is ours but whose host:port is not is a stranger's
// redirect: 400, no exchange, and the nonce is still live afterwards.
func TestPhoneLink_CallbackRejectsForeignHostport(t *testing.T) {
	ts := newTokenServer(t, okToken)
	m := newPhoneManager(t, ts.URL)
	p := startTestLink(t, m, newFakeClock())

	linkURL := p.LinkURL()
	hostport, nonce := linkParts(t, linkURL)

	resp, body := doGet(t, callbackFor(hostport, url.Values{"code": {"C"}, "state": {nonce + ".10.0.0.9:1"}}))
	if resp.StatusCode != http.StatusBadRequest || !hasTitle(body, phonePageBadRequest) {
		t.Fatalf("foreign hostport = %d %q, want 400", resp.StatusCode, body)
	}
	// Missing hostport half entirely.
	resp, _ = doGet(t, callbackFor(hostport, url.Values{"code": {"C"}, "state": {nonce}}))
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bare nonce state = %d, want 400", resp.StatusCode)
	}
	// Unknown nonce.
	resp, _ = doGet(t, callbackFor(hostport, url.Values{"code": {"C"}, "state": {"AAAAAAAAAAAAAAAAAAAAAA." + hostport}}))
	if resp.StatusCode != http.StatusGone {
		t.Fatalf("unknown nonce = %d, want 410", resp.StatusCode)
	}
	if ts.hits.Load() != 0 {
		t.Errorf("token endpoint hits = %d, want 0", ts.hits.Load())
	}
	expectNoEvent(t, p)
	if m.IsSignedIn() {
		t.Error("token installed from a rejected callback")
	}

	// Nonce not consumed: the real flow still completes.
	aq := scan(t, linkURL)
	expectEvent(t, p, PhoneScanned)
	resp, _ = doGet(t, callbackFor(hostport, url.Values{"code": {"C"}, "state": {aq.Get("state")}}))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("callback after rejected foreign attempt = %d, want 200", resp.StatusCode)
	}
	expectEvent(t, p, PhoneLinked)
}

// Spotify's ?error= on the phone: the denied page, a PhoneFailed carrying
// ErrConsentDenied, and a rotated link so the QR is fresh.
func TestPhoneLink_CallbackDenied(t *testing.T) {
	ts := newTokenServer(t, okToken)
	m := newPhoneManager(t, ts.URL)
	p := startTestLink(t, m, newFakeClock())

	linkURL := p.LinkURL()
	hostport, _ := linkParts(t, linkURL)
	aq := scan(t, linkURL)
	expectEvent(t, p, PhoneScanned)

	resp, body := doGet(t, callbackFor(hostport, url.Values{"error": {"access_denied"}, "state": {aq.Get("state")}}))
	if resp.StatusCode != http.StatusOK || !hasTitle(body, phonePageDenied) {
		t.Fatalf("denied = %d %q", resp.StatusCode, body)
	}
	ev := expectEvent(t, p, PhoneFailed)
	if !errors.Is(ev.Err, ErrConsentDenied) {
		t.Fatalf("Err = %v, want ErrConsentDenied", ev.Err)
	}
	if ev.Err.Error() != "auth: spotify denied: access_denied" {
		t.Errorf("rendered = %q", ev.Err.Error())
	}
	if ev.LinkURL == linkURL {
		t.Error("link not rotated after denial")
	}
	if ev.LinkURL != p.LinkURL() {
		t.Errorf("event LinkURL %q != LinkURL() %q", ev.LinkURL, p.LinkURL())
	}
	if ev.ExpiresAt.IsZero() {
		t.Error("ExpiresAt unset on PhoneFailed")
	}
	if ts.hits.Load() != 0 {
		t.Errorf("token endpoint hits = %d on denial, want 0", ts.hits.Load())
	}

	// The denied nonce was consumed: replaying it is 409.
	resp, _ = doGet(t, callbackFor(hostport, url.Values{"code": {"C"}, "state": {aq.Get("state")}}))
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("replay after denial = %d, want 409", resp.StatusCode)
	}

	// A callback with neither code nor error is also a failure, not a hang.
	aq2 := scan(t, p.LinkURL())
	expectEvent(t, p, PhoneScanned)
	resp, _ = doGet(t, callbackFor(hostport, url.Values{"state": {aq2.Get("state")}}))
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("no code, no error = %d, want 400", resp.StatusCode)
	}
	ev = expectEvent(t, p, PhoneFailed)
	if !errors.Is(ev.Err, ErrMissingCode) {
		t.Errorf("Err = %v, want ErrMissingCode", ev.Err)
	}
}

// A 400 invalid_grant on the phone's code exchange is a bad code, not a dead
// refresh token: the event carries ErrCodeExchangeRejected and must NOT
// satisfy errors.Is(_, ErrRefreshTokenRevoked), or app would sign out.
func TestPhoneLink_ExchangeRejectedIsNotRevocation(t *testing.T) {
	ts := newTokenServer(t, func(url.Values) (int, string) {
		return http.StatusBadRequest, `{"error":"invalid_grant","error_description":"Invalid authorization code"}`
	})
	m := newPhoneManager(t, ts.URL)
	p := startTestLink(t, m, newFakeClock())

	linkURL := p.LinkURL()
	hostport, _ := linkParts(t, linkURL)
	aq := scan(t, linkURL)
	expectEvent(t, p, PhoneScanned)

	resp, body := doGet(t, callbackFor(hostport, url.Values{"code": {"bad"}, "state": {aq.Get("state")}}))
	if resp.StatusCode != http.StatusBadGateway || !hasTitle(body, phonePageExchangeFailed) {
		t.Fatalf("exchange failure = %d %q, want 502", resp.StatusCode, body)
	}
	ev := expectEvent(t, p, PhoneFailed)
	if !errors.Is(ev.Err, ErrCodeExchangeRejected) {
		t.Fatalf("Err = %v, want ErrCodeExchangeRejected", ev.Err)
	}
	if errors.Is(ev.Err, ErrRefreshTokenRevoked) {
		t.Fatal("ErrRefreshTokenRevoked leaked into the phone exchange error chain")
	}
	if ev.LinkURL == linkURL || ev.LinkURL != p.LinkURL() {
		t.Error("link not rotated after exchange failure")
	}
	if m.IsSignedIn() {
		t.Error("token installed after a rejected exchange")
	}
}

// The previous nonce stays valid until its own issued+TTL, is refused after,
// and a nonce two rotations old is refused even inside its TTL.
func TestPhoneLink_RotationAndGrace(t *testing.T) {
	ts := newTokenServer(t, okToken)
	m := newPhoneManager(t, ts.URL)
	clock := newFakeClock()
	t0 := clock.Now()
	p := startTestLink(t, m, clock)

	hostport, nonce0 := linkParts(t, p.LinkURL())
	link := func(nonce string) string { return "http://" + hostport + "/link/" + nonce }
	if want := t0.Add(phoneRotateEvery); !p.ExpiresAt().Equal(want) {
		t.Errorf("ExpiresAt = %v, want %v", p.ExpiresAt(), want)
	}

	clock.Set(t0.Add(time.Minute))
	p.Rotate()
	ev := expectEvent(t, p, PhoneRotated)
	_, nonce1 := linkParts(t, ev.LinkURL)
	if nonce1 == nonce0 || ev.LinkURL != p.LinkURL() {
		t.Fatalf("Rotate did not mint a new link: %+v", ev)
	}
	if want := t0.Add(time.Minute + phoneRotateEvery); !ev.ExpiresAt.Equal(want) {
		t.Errorf("rotated ExpiresAt = %v, want %v", ev.ExpiresAt, want)
	}

	// Inside nonce0's TTL: still accepted.
	resp, _ := doGet(t, link(nonce0))
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("previous nonce inside TTL = %d, want 302", resp.StatusCode)
	}
	expectEvent(t, p, PhoneScanned)

	// At issued+TTL: gone. The current nonce is unaffected.
	clock.Set(t0.Add(phoneNonceTTL))
	resp, body := doGet(t, link(nonce0))
	if resp.StatusCode != http.StatusGone || !hasTitle(body, phonePageExpired) {
		t.Fatalf("previous nonce at TTL = %d %q, want 410", resp.StatusCode, body)
	}
	resp, _ = doGet(t, link(nonce1))
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("current nonce = %d, want 302", resp.StatusCode)
	}
	expectEvent(t, p, PhoneScanned)

	// Two rotations old: refused even when the clock says it would be live.
	p.rotateTick()
	ev = expectEvent(t, p, PhoneRotated)
	_, nonce2 := linkParts(t, ev.LinkURL)
	if nonce2 == nonce1 {
		t.Fatal("rotateTick did not rotate")
	}
	clock.Set(t0.Add(2 * time.Minute))
	resp, _ = doGet(t, link(nonce0))
	if resp.StatusCode != http.StatusGone {
		t.Errorf("nonce two rotations old = %d, want 410", resp.StatusCode)
	}
	resp, _ = doGet(t, link(nonce1))
	if resp.StatusCode != http.StatusFound {
		t.Errorf("previous nonce after rotateTick = %d, want 302", resp.StatusCode)
	}
	// The callback for the old (previous) nonce still binds to its own pair.
	aq := scan(t, link(nonce1))
	if want := nonce1 + "." + hostport; aq.Get("state") != want {
		t.Errorf("state = %q, want %q", aq.Get("state"), want)
	}
	expectNoEvent(t, p) // nonce1 was already scanned
}

// No /callback within the reach timeout: PhoneUnreachable with a fresh link.
// A nonce that has been redeemed reports nothing.
func TestPhoneLink_ReachTimeout(t *testing.T) {
	ts := newTokenServer(t, okToken)
	m := newPhoneManager(t, ts.URL)
	p := startTestLink(t, m, newFakeClock())

	linkURL := p.LinkURL()
	hostport, nonce0 := linkParts(t, linkURL)
	scan(t, linkURL)
	expectEvent(t, p, PhoneScanned)

	p.reachTick(nonce0)
	ev := expectEvent(t, p, PhoneUnreachable)
	if ev.LinkURL == linkURL || ev.LinkURL != p.LinkURL() {
		t.Errorf("unreachable did not rotate: event %q, LinkURL() %q, old %q", ev.LinkURL, p.LinkURL(), linkURL)
	}
	if ev.ExpiresAt.IsZero() {
		t.Error("ExpiresAt unset on PhoneUnreachable")
	}

	// nonce0 is now previous and still live; a late callback still links.
	aq := scan(t, linkURL)
	expectNoEvent(t, p) // already scanned once
	resp, _ := doGet(t, callbackFor(hostport, url.Values{"code": {"C"}, "state": {aq.Get("state")}}))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("late callback on timed-out nonce = %d, want 200", resp.StatusCode)
	}
	expectEvent(t, p, PhoneLinked)

	// Redeemed: the timer is a no-op. Unknown: also a no-op.
	p.reachTick(nonce0)
	p.reachTick("nope")
	expectNoEvent(t, p)

	// A previous-slot timeout does not rotate the current nonce.
	cur := p.LinkURL()
	_, curNonce := linkParts(t, cur)
	p.Rotate()
	expectEvent(t, p, PhoneRotated)
	scan(t, cur)
	expectEvent(t, p, PhoneScanned)
	after := p.LinkURL()
	p.reachTick(curNonce)
	ev = expectEvent(t, p, PhoneUnreachable)
	if ev.LinkURL != after || p.LinkURL() != after {
		t.Errorf("previous-slot timeout rotated the current nonce")
	}
}

// Close during an exchange: returns within the grace bound, aborts the
// exchange so no token lands, frees the port, closes Events, and a second
// Close is a no-op.
func TestPhoneLink_CloseIsIdempotentAndJoins(t *testing.T) {
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	ts := newTokenServer(t, func(url.Values) (int, string) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		return http.StatusOK, okTokenBody
	})
	t.Cleanup(func() { close(release) })
	m := newPhoneManager(t, ts.URL)
	p := startTestLink(t, m, newFakeClock())

	linkURL := p.LinkURL()
	hostport, _ := linkParts(t, linkURL)
	aq := scan(t, linkURL)
	expectEvent(t, p, PhoneScanned)

	cbDone := make(chan int, 1)
	go func() {
		resp, err := noRedirect.Get(callbackFor(hostport, url.Values{"code": {"C"}, "state": {aq.Get("state")}}))
		if err != nil {
			cbDone <- -1
			return
		}
		resp.Body.Close()
		cbDone <- resp.StatusCode
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("exchange never reached the token server")
	}

	t0 := time.Now()
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if d := time.Since(t0); d > phoneShutdownGrace+time.Second {
		t.Fatalf("Close took %v", d)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}

	select {
	case status := <-cbDone:
		if status != http.StatusBadGateway && status != -1 {
			t.Errorf("aborted callback = %d, want 502 or a closed connection", status)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("callback request did not finish after Close")
	}
	if m.IsSignedIn() {
		t.Error("token installed after Close")
	}
	if c, err := net.DialTimeout("tcp", hostport, time.Second); err == nil {
		c.Close()
		t.Errorf("listener %s still accepting after Close", hostport)
	}
	select {
	case _, ok := <-p.Events():
		if ok {
			// Drain anything buffered; the channel must end closed.
			for range p.Events() {
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Events not closed after Close")
	}
	p.Rotate() // no panic, no event after Close
}

// No advertisable address → ErrNoLANAddress with nothing bound; a busy bind
// → wrapped ErrBind.
func TestPhoneLink_NoLANAddress(t *testing.T) {
	m := newPhoneManager(t, "http://unused.invalid")

	prev := pickLANIPv4
	pickLANIPv4 = func() net.IP { return nil }
	t.Cleanup(func() { pickLANIPv4 = prev })

	p, err := m.StartPhoneLink(context.Background(), PhoneLinkOptions{Bind: "127.0.0.1:0"})
	if !errors.Is(err, ErrNoLANAddress) {
		t.Fatalf("StartPhoneLink with no LAN = %v, %v; want ErrNoLANAddress", p, err)
	}

	busy, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	p, err = m.StartPhoneLink(context.Background(), PhoneLinkOptions{
		Bind:        busy.Addr().String(),
		AdvertiseIP: net.IPv4(127, 0, 0, 1),
	})
	if !errors.Is(err, ErrBind) {
		t.Fatalf("StartPhoneLink on a busy port = %v, %v; want ErrBind", p, err)
	}
	if !strings.HasPrefix(err.Error(), "auth: bind "+busy.Addr().String()+": ") {
		t.Errorf("rendered = %q", err.Error())
	}

	// A cancelled parent context closes the link.
	ctx, cancel := context.WithCancel(context.Background())
	p, err = m.StartPhoneLink(ctx, PhoneLinkOptions{Bind: "127.0.0.1:0", AdvertiseIP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatalf("StartPhoneLink: %v", err)
	}
	hostport, _ := linkParts(t, p.LinkURL())
	cancel()
	select {
	case _, ok := <-p.Events():
		if ok {
			t.Fatal("unexpected event")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Events not closed after parent ctx cancel")
	}
	if c, err := net.DialTimeout("tcp", hostport, time.Second); err == nil {
		c.Close()
		t.Errorf("listener %s still accepting after parent ctx cancel", hostport)
	}
}

// Every phone page escapes what it renders and carries the wordmark; the
// copy stays free of protocol vocabulary.
func TestPhonePage_Escapes(t *testing.T) {
	page := phonePage(`<b>x</b> & "y"`, `<script>alert(1)</script>`)
	for _, raw := range []string{"<b>", "<script>", `"y"`} {
		if strings.Contains(page, raw) {
			t.Errorf("raw %q in page:\n%s", raw, page)
		}
	}
	for _, esc := range []string{"&lt;b&gt;x&lt;/b&gt; &amp; &#34;y&#34;", "&lt;script&gt;alert(1)&lt;/script&gt;"} {
		if !strings.Contains(page, esc) {
			t.Errorf("escaped %q missing from page:\n%s", esc, page)
		}
	}
	if !strings.Contains(page, `aria<span style="color:hsl(350 80% 60%)">.fm</span>`) {
		t.Errorf("wordmark missing:\n%s", page)
	}

	specs := map[string]phonePageSpec{
		"done": phonePageDone, "denied": phonePageDenied, "expired": phonePageExpired,
		"used": phonePageUsed, "bad": phonePageBadRequest, "exchange": phonePageExchangeFailed,
	}
	for name, s := range specs {
		text := strings.ToLower(s.title + " " + s.body)
		for _, banned := range []string{"oauth", "state", "redirect", "callback"} {
			if strings.Contains(text, banned) {
				t.Errorf("%s page copy contains %q", name, banned)
			}
		}
		if !strings.Contains(phonePage(s.title, s.body), html.EscapeString(s.body)) {
			t.Errorf("%s body not rendered", name)
		}
	}
	if phonePageExpired.status != http.StatusGone || phonePageUsed.status != http.StatusConflict ||
		phonePageBadRequest.status != http.StatusBadRequest || phonePageExchangeFailed.status != http.StatusBadGateway ||
		phonePageDone.status != http.StatusOK || phonePageDenied.status != http.StatusOK {
		t.Error("page status codes drifted from the contract")
	}
}

// acceptLANIPv4 admits exactly RFC 1918 IPv4 on up, running, non-loopback
// interfaces — the set the site page agrees to navigate to.
func TestCandidateIPv4s_Filter(t *testing.T) {
	up := net.FlagUp | net.FlagRunning
	ipnet := func(s string) net.Addr {
		_, n, err := net.ParseCIDR(s)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	cases := []struct {
		name  string
		flags net.Flags
		addr  net.Addr
		want  string
	}{
		{"10/8", up, ipnet("10.1.2.3/8"), "10.0.0.0"},
		{"172.16/12", up, ipnet("172.20.0.5/12"), "172.16.0.0"},
		{"192.168/16", up, ipnet("192.168.1.24/24"), "192.168.1.0"},
		{"IPAddr form", up, &net.IPAddr{IP: net.IPv4(192, 168, 7, 7)}, "192.168.7.7"},
		{"public", up, ipnet("8.8.8.8/32"), ""},
		{"link-local", up, ipnet("169.254.1.1/16"), ""},
		{"shared 100.64", up, ipnet("100.64.0.1/10"), ""},
		{"loopback addr", up, ipnet("127.0.0.1/8"), ""},
		{"ipv6 ula", up, ipnet("fd00::1/64"), ""},
		{"down", net.FlagRunning, ipnet("192.168.1.1/24"), ""},
		{"not running", net.FlagUp, ipnet("192.168.1.1/24"), ""},
		{"loopback iface", up | net.FlagLoopback, ipnet("192.168.1.1/24"), ""},
		{"not an IP addr", up, &net.TCPAddr{IP: net.IPv4(192, 168, 1, 1), Port: 1}, ""},
	}
	for _, tc := range cases {
		got := acceptLANIPv4(tc.flags, tc.addr)
		switch {
		case tc.want == "" && got != nil:
			t.Errorf("%s: accepted %v", tc.name, got)
		case tc.want != "" && (got == nil || got.String() != tc.want):
			t.Errorf("%s: got %v, want %s", tc.name, got, tc.want)
		}
	}

	// Whatever the host has, the live enumeration only yields RFC 1918 IPv4.
	for _, ip := range candidateIPv4s() {
		if ip.To4() == nil || !ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLoopback() {
			t.Errorf("candidateIPv4s yielded %v", ip)
		}
	}
	// lanIPv4 yields the default route's address — which must also be
	// RFC 1918, not merely non-loopback: a VPN default route answering
	// with a public address would advertise something the site page
	// refuses (aria.fm-xzbk.2).
	if ip := lanIPv4(); ip != nil &&
		(ip.To4() == nil || !ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) {
		t.Errorf("lanIPv4 yielded %v", ip)
	}
}
