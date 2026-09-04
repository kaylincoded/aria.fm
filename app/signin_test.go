package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"aria.fm/internal/auth"
	"aria.fm/internal/webapi"
)

// Sign-in machine tests (aria.fm-xzbk, aria.fm-xzbk.2). The App is built
// with nil subsystems (whatsnew_test.go pattern) and the two grant seams
// replaced by fakes whose Wait blocks on a channel, so every ordering the
// contract cares about — non-blocking SignIn, join-before-clear, phone beats
// browser — is driven deterministically without a browser, a keyring or a
// port.

const awaitTimeout = 3 * time.Second

// eventLog is a shared ordered record of side effects across fakes, so a
// test can assert "Wait returned before SignOut cleared the token".
type eventLog struct {
	mu      sync.Mutex
	entries []string
}

func (l *eventLog) add(s string) {
	l.mu.Lock()
	l.entries = append(l.entries, s)
	l.mu.Unlock()
}

func (l *eventLog) index(s string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, e := range l.entries {
		if e == s {
			return i
		}
	}
	return -1
}

func (l *eventLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.entries...)
}

// fakeAttempt is one bound-and-waiting authorization whose outcome the test
// decides by sending on release. A nil error installs the grant.
type fakeAttempt struct {
	g       *fakeGrant
	url     string
	release chan error
	waited  chan struct{} // closed when Wait returns
	waitErr error
}

func (f *fakeAttempt) AuthorizeURL() string { return f.url }

func (f *fakeAttempt) Wait(ctx context.Context) error {
	defer close(f.waited)
	select {
	case err := <-f.release:
		if err == nil {
			f.g.setSignedIn(true)
		}
		f.waitErr = err
		f.g.log.add("wait-returned:" + f.g.name)
		return err
	case <-ctx.Done():
		f.waitErr = ctx.Err()
		f.g.log.add("wait-cancelled:" + f.g.name)
		return ctx.Err()
	}
}

// fakeGrant stands in for one auth.Manager.
type fakeGrant struct {
	name string
	log  *eventLog

	mu       sync.Mutex
	signedIn bool
	beginErr error
	begins   int
	began    chan *fakeAttempt
	tokenErr error

	phoneErr     error
	phone        *fakePhone
	phoneFactory func() *fakePhone // when set, StartPhoneLink yields a fresh link each call
	phoneStarts  int
	signOuts     int
}

func newFakeGrant(name string, log *eventLog) *fakeGrant {
	return &fakeGrant{name: name, log: log, began: make(chan *fakeAttempt, 8)}
}

func (g *fakeGrant) setSignedIn(v bool) {
	g.mu.Lock()
	g.signedIn = v
	g.mu.Unlock()
}

func (g *fakeGrant) IsSignedIn() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.signedIn
}

func (g *fakeGrant) BeginSignIn(ctx context.Context) (signInAttempt, error) {
	g.mu.Lock()
	g.begins++
	n := g.begins
	err := g.beginErr
	g.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	att := &fakeAttempt{
		g:       g,
		url:     fmt.Sprintf("https://accounts.example/%s/%d", g.name, n),
		release: make(chan error, 1),
		waited:  make(chan struct{}),
	}
	g.began <- att
	return att, nil
}

func (g *fakeGrant) SignOut() error {
	g.mu.Lock()
	g.signedIn = false
	g.signOuts++
	g.mu.Unlock()
	g.log.add("signout:" + g.name)
	return nil
}

func (g *fakeGrant) GetAccessToken(context.Context) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.tokenErr != nil {
		return "", g.tokenErr
	}
	if !g.signedIn {
		return "", auth.ErrNotSignedIn
	}
	return "tok", nil
}

func (g *fakeGrant) StartPhoneLink(context.Context, auth.PhoneLinkOptions) (phoneLink, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.phoneStarts++
	if g.phoneErr != nil {
		return nil, g.phoneErr
	}
	if g.phoneFactory != nil {
		return g.phoneFactory(), nil
	}
	if g.phone == nil {
		return nil, errors.New("fake: no phone configured")
	}
	return g.phone, nil
}

func (g *fakeGrant) beginCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.begins
}

// awaitBegin waits for the next BeginSignIn on g.
func (g *fakeGrant) awaitBegin(t *testing.T) *fakeAttempt {
	t.Helper()
	select {
	case att := <-g.began:
		return att
	case <-time.After(awaitTimeout):
		t.Fatalf("%s: BeginSignIn not called within %s", g.name, awaitTimeout)
		return nil
	}
}

// fakePhone stands in for one auth.PhoneLink. Tests push events directly.
type fakePhone struct {
	log *eventLog

	mu      sync.Mutex
	url     string
	expires time.Time
	rotates int
	closes  int
	events  chan auth.PhoneEvent
	once    sync.Once
}

func newFakePhone(log *eventLog) *fakePhone {
	return &fakePhone{
		log:     log,
		url:     "http://10.0.0.5:41987/link/n1",
		expires: time.Date(2026, 9, 4, 12, 5, 0, 0, time.UTC),
		events:  make(chan auth.PhoneEvent, 16),
	}
}

func (p *fakePhone) LinkURL() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.url
}

func (p *fakePhone) ExpiresAt() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.expires
}

func (p *fakePhone) Rotate() {
	p.mu.Lock()
	p.rotates++
	p.url = fmt.Sprintf("http://10.0.0.5:41987/link/n%d", p.rotates+1)
	p.expires = p.expires.Add(5 * time.Minute)
	ev := auth.PhoneEvent{Kind: auth.PhoneRotated, LinkURL: p.url, ExpiresAt: p.expires}
	p.mu.Unlock()
	p.events <- ev
}

func (p *fakePhone) Events() <-chan auth.PhoneEvent { return p.events }

func (p *fakePhone) Close() error {
	p.once.Do(func() {
		p.mu.Lock()
		p.closes++
		p.mu.Unlock()
		p.log.add("phone-close")
		close(p.events)
	})
	return nil
}

func (p *fakePhone) closeCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closes
}

// recEmitter records every emitted event in order and streams them so a
// test can wait for the snapshot it expects.
type emitted struct {
	name string
	data any
}

type recEmitter struct {
	mu     sync.Mutex
	events []emitted
	ch     chan emitted
}

func newRecEmitter() *recEmitter { return &recEmitter{ch: make(chan emitted, 1024)} }

func (r *recEmitter) Emit(name string, data any) {
	e := emitted{name, data}
	r.mu.Lock()
	r.events = append(r.events, e)
	r.mu.Unlock()
	r.ch <- e
}

func (r *recEmitter) all() []emitted {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]emitted(nil), r.events...)
}

func (r *recEmitter) count(name string) int {
	n := 0
	for _, e := range r.all() {
		if e.name == name {
			n++
		}
	}
	return n
}

// awaitAuth consumes emissions until an auth:state satisfying pred arrives.
// Non-matching frames are consumed (the test asserts on the stream, so a
// later await never sees an earlier frame).
func (r *recEmitter) awaitAuth(t *testing.T, what string, pred func(SignInState) bool) SignInState {
	t.Helper()
	deadline := time.After(awaitTimeout)
	for {
		select {
		case e := <-r.ch:
			if e.name != "auth:state" {
				continue
			}
			s := e.data.(SignInState)
			if pred(s) {
				return s
			}
		case <-deadline:
			t.Fatalf("no auth:state %s within %s; saw %s", what, awaitTimeout, describe(r.all()))
		}
	}
}

// awaitEvent consumes emissions until one named name arrives.
func (r *recEmitter) awaitEvent(t *testing.T, name string) emitted {
	t.Helper()
	deadline := time.After(awaitTimeout)
	for {
		select {
		case e := <-r.ch:
			if e.name == name {
				return e
			}
		case <-deadline:
			t.Fatalf("no %s within %s; saw %s", name, awaitTimeout, describe(r.all()))
		}
	}
}

func describe(evs []emitted) string {
	var b strings.Builder
	for _, e := range evs {
		switch d := e.data.(type) {
		case SignInState:
			url := ""
			if d.Attempt != nil {
				url = d.Attempt.URL
			}
			fmt.Fprintf(&b, "[%s seq=%d %s url=%q phone=%s err=%v] ", e.name, d.Seq, d.Phase, url, d.Phone.Status, d.Error)
		case SessionStatePayload:
			fmt.Fprintf(&b, "[%s %s] ", e.name, d.State)
		default:
			fmt.Fprintf(&b, "[%s] ", e.name)
		}
	}
	return b.String()
}

func phaseIs(p SignInPhase) func(SignInState) bool {
	return func(s SignInState) bool { return s.Phase == p }
}

func phaseURL(p SignInPhase, url string) func(SignInState) bool {
	return func(s SignInState) bool {
		return s.Phase == p && s.Attempt != nil && s.Attempt.URL == url
	}
}

// harness is one App wired to fakes.
type harness struct {
	a    *App
	web  *fakeGrant
	sess *fakeGrant
	rec  *recEmitter
	log  *eventLog
	// opens counts openURL launches.
	opens *atomic.Int32
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	log := &eventLog{}
	h := &harness{
		web:   newFakeGrant("web", log),
		sess:  newFakeGrant("sess", log),
		rec:   newRecEmitter(),
		log:   log,
		opens: &atomic.Int32{},
	}
	h.a = New(nil, nil, nil, nil, nil, "", nil)
	h.a.auth = h.web
	h.a.sessionAuth = h.sess
	h.a.SetEmitter(h.rec)
	h.a.currentUser = func(context.Context) (*webapi.CurrentUser, error) {
		return &webapi.CurrentUser{ID: "u1", DisplayName: "Robin", Product: "premium"}, nil
	}
	old := openURL
	openURL = func(string) error { h.opens.Add(1); return nil }
	t.Cleanup(func() {
		// Join everything the App may still be running before the stub is
		// restored: a live attempt goroutine that outlived the test once
		// read the restored openURL and launched a real browser.
		h.a.cancelAttemptAndJoin()
		_ = h.a.StopPhoneLink()
		h.a.cancel()
		openURL = old
	})
	return h
}

// SignIn returns before the browser handshake and publishes a complete
// snapshot at every step; seq is strictly increasing and GetSignInState
// matches the last emission at every stable point.
func TestSignIn_NonBlockingSnapshotSequence(t *testing.T) {
	h := newHarness(t)

	start := time.Now()
	if err := h.a.SignIn(); err != nil {
		t.Fatalf("SignIn = %v", err)
	}
	if took := time.Since(start); took > 200*time.Millisecond {
		t.Fatalf("SignIn blocked for %s; must return before the browser handshake", took)
	}

	s1 := h.rec.awaitAuth(t, "step-1 with empty url", phaseURL(SignInStep1, ""))
	att1 := h.web.awaitBegin(t)
	s2 := h.rec.awaitAuth(t, "step-1 with url", phaseURL(SignInStep1, att1.url))
	if got := h.a.GetSignInState(); !reflect.DeepEqual(got, s2) {
		t.Errorf("GetSignInState = %+v, want last emission %+v", got, s2)
	}
	select {
	case <-att1.waited:
		t.Fatal("Wait returned before the test released it")
	default:
	}

	att1.release <- nil
	s3 := h.rec.awaitAuth(t, "step-2 with empty url", phaseURL(SignInStep2, ""))
	att2 := h.sess.awaitBegin(t)
	s4 := h.rec.awaitAuth(t, "step-2 with url", phaseURL(SignInStep2, att2.url))
	if got := h.a.GetSignInState(); !reflect.DeepEqual(got, s4) {
		t.Errorf("GetSignInState = %+v, want last emission %+v", got, s4)
	}
	if !s4.Grants.WebAPI || s4.Grants.Session {
		t.Errorf("step-2 grants = %+v, want web_api only", s4.Grants)
	}
	if s4.Account == nil || s4.Account.DisplayName != "Robin" {
		t.Errorf("account after pre-flight = %+v, want Robin", s4.Account)
	}

	att2.release <- nil
	s5 := h.rec.awaitAuth(t, "done", phaseIs(SignInDone))
	if got := h.a.GetSignInState(); !reflect.DeepEqual(got, s5) {
		t.Errorf("GetSignInState = %+v, want last emission %+v", got, s5)
	}
	if s5.Attempt != nil || s5.Error != nil || !s5.Grants.Session {
		t.Errorf("done snapshot = %+v", s5)
	}

	seqs := []uint64{s1.Seq, s2.Seq, s3.Seq, s4.Seq, s5.Seq}
	for i := 1; i < len(seqs); i++ {
		if seqs[i] <= seqs[i-1] {
			t.Errorf("seq not strictly increasing: %v", seqs)
		}
	}
	if h.rec.count("auth:state") != 5 {
		t.Errorf("auth:state emissions = %d, want exactly 5: %s", h.rec.count("auth:state"), describe(h.rec.all()))
	}
	// The browser launch is deliberately fire-and-forget (xdg-open can
	// block), so give the two goroutines a moment to land.
	deadline := time.Now().Add(awaitTimeout)
	for h.opens.Load() != 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if h.opens.Load() != 2 {
		t.Errorf("openURL launches = %d, want 2 (one per consent)", h.opens.Load())
	}
}

// A second SignIn while an attempt is live is a nil no-op: one listener,
// one browser tab, no extra frame.
func TestSignIn_IdempotentWhileLive(t *testing.T) {
	h := newHarness(t)
	if err := h.a.SignIn(); err != nil {
		t.Fatal(err)
	}
	att := h.web.awaitBegin(t)
	h.rec.awaitAuth(t, "step-1 with url", phaseURL(SignInStep1, att.url))
	before := h.rec.count("auth:state")

	if err := h.a.SignIn(); err != nil {
		t.Fatalf("second SignIn = %v, want nil", err)
	}
	time.Sleep(20 * time.Millisecond)
	if h.web.beginCount() != 1 {
		t.Errorf("BeginSignIn calls = %d, want 1", h.web.beginCount())
	}
	if after := h.rec.count("auth:state"); after != before {
		t.Errorf("no-op SignIn emitted %d frames", after-before)
	}
}

// Grant 1 already held (half-signed install): SignIn starts at step 2 and
// never asks for the Web API consent again.
func TestSignIn_StartsAtStep2WhenGrant1Held(t *testing.T) {
	h := newHarness(t)
	h.web.setSignedIn(true)

	if err := h.a.SignIn(); err != nil {
		t.Fatal(err)
	}
	h.rec.awaitAuth(t, "step-2 with empty url", phaseURL(SignInStep2, ""))
	att := h.sess.awaitBegin(t)
	h.rec.awaitAuth(t, "step-2 with url", phaseURL(SignInStep2, att.url))
	att.release <- nil
	h.rec.awaitAuth(t, "done", phaseIs(SignInDone))
	if h.web.beginCount() != 0 {
		t.Errorf("web BeginSignIn calls = %d, want 0", h.web.beginCount())
	}
}

// Cancel at step 1: the attempt is joined, the snapshot is idle with no
// error and nothing installed.
func TestCancelSignIn_Step1(t *testing.T) {
	h := newHarness(t)
	if err := h.a.SignIn(); err != nil {
		t.Fatal(err)
	}
	att := h.web.awaitBegin(t)
	h.rec.awaitAuth(t, "step-1 with url", phaseURL(SignInStep1, att.url))

	if err := h.a.CancelSignIn(); err != nil {
		t.Fatalf("CancelSignIn = %v", err)
	}
	select {
	case <-att.waited:
	default:
		t.Fatal("CancelSignIn returned before the attempt goroutine was joined")
	}
	if !errors.Is(att.waitErr, context.Canceled) {
		t.Errorf("Wait returned %v, want context.Canceled", att.waitErr)
	}
	s := h.rec.awaitAuth(t, "idle", phaseIs(SignInIdle))
	if s.Error != nil {
		t.Errorf("cancel produced error %+v; cancel is not an error", s.Error)
	}
	if s.Grants.WebAPI || s.Attempt != nil {
		t.Errorf("post-cancel snapshot = %+v", s)
	}
	if err := h.a.CancelSignIn(); err != nil {
		t.Errorf("CancelSignIn when idle = %v, want nil", err)
	}
}

// Cancel at step 2 keeps grant 1: the snapshot is idle with web_api held,
// which the stage renders as "One more: Spotify asks to allow playback."
func TestCancelSignIn_Step2KeepsGrant1(t *testing.T) {
	h := newHarness(t)
	if err := h.a.SignIn(); err != nil {
		t.Fatal(err)
	}
	att1 := h.web.awaitBegin(t)
	att1.release <- nil
	att2 := h.sess.awaitBegin(t)
	h.rec.awaitAuth(t, "step-2 with url", phaseURL(SignInStep2, att2.url))

	if err := h.a.CancelSignIn(); err != nil {
		t.Fatal(err)
	}
	s := h.rec.awaitAuth(t, "idle", phaseIs(SignInIdle))
	if !s.Grants.WebAPI || s.Grants.Session {
		t.Errorf("grants after step-2 cancel = %+v, want web_api only", s.Grants)
	}
	if s.Error != nil {
		t.Errorf("error = %+v, want nil", s.Error)
	}
}

// Denied at step 2 lands as an inline error {denied, 2, browser}; the next
// SignIn clears it in its very first frame.
func TestSignIn_DeniedAtStep2(t *testing.T) {
	h := newHarness(t)
	h.web.setSignedIn(true)
	if err := h.a.SignIn(); err != nil {
		t.Fatal(err)
	}
	att := h.sess.awaitBegin(t)
	h.rec.awaitAuth(t, "step-2 with url", phaseURL(SignInStep2, att.url))
	att.release <- fmt.Errorf("%w: %s", auth.ErrConsentDenied, "access_denied")

	s := h.rec.awaitAuth(t, "idle", phaseIs(SignInIdle))
	want := &SignInError{Code: SignInErrDenied, Step: 2, Source: "browser", Message: "Spotify didn't grant access."}
	if !reflect.DeepEqual(s.Error, want) {
		t.Errorf("error = %+v, want %+v", s.Error, want)
	}

	if err := h.a.SignIn(); err != nil {
		t.Fatal(err)
	}
	s2 := h.rec.awaitAuth(t, "step-2 again", phaseIs(SignInStep2))
	if s2.Error != nil {
		t.Errorf("next SignIn kept error %+v", s2.Error)
	}
}

// A busy port is not a synchronous RPC error: SignIn returns nil and the
// failure lands asynchronously as error.code=listener naming the port.
func TestSignIn_BindErrorIsAsyncListenerError(t *testing.T) {
	h := newHarness(t)
	h.web.beginErr = fmt.Errorf("%w %s: %w", auth.ErrBind, "127.0.0.1:8888",
		errors.New("listen tcp 127.0.0.1:8888: bind: address already in use"))

	if err := h.a.SignIn(); err != nil {
		t.Fatalf("SignIn = %v, want nil (bind errors are async)", err)
	}
	s := h.rec.awaitAuth(t, "idle with error", func(s SignInState) bool {
		return s.Phase == SignInIdle && s.Error != nil
	})
	if s.Error.Code != SignInErrListener || s.Error.Step != 1 || s.Error.Source != "browser" {
		t.Errorf("error = %+v", s.Error)
	}
	if !strings.Contains(s.Error.Message, "port 8888") {
		t.Errorf("message %q does not name the port", s.Error.Message)
	}
}

// Free account: the pre-flight after grant 1 blocks BEFORE step 2 — the
// second consent is never requested — and the session lifecycle still
// emits its terminal premium-required for the sidebar.
func TestSignIn_PreflightFreeBlocksBeforeStep2(t *testing.T) {
	h := newHarness(t)
	h.a.currentUser = func(context.Context) (*webapi.CurrentUser, error) {
		return &webapi.CurrentUser{ID: "u2", DisplayName: "Robin", Product: "free"}, nil
	}
	if err := h.a.SignIn(); err != nil {
		t.Fatal(err)
	}
	att := h.web.awaitBegin(t)
	att.release <- nil

	ev := h.rec.awaitEvent(t, "session:state")
	for ev.data.(SessionStatePayload).State != SessionPremiumRequired {
		ev = h.rec.awaitEvent(t, "session:state")
	}
	s := h.rec.awaitAuth(t, "blocked", phaseIs(SignInBlocked))
	if s.Account == nil || s.Account.Blocked != "premium-required" || s.Account.DisplayName != "Robin" || s.Account.Product != "free" {
		t.Errorf("account = %+v", s.Account)
	}
	if s.Attempt != nil {
		t.Errorf("attempt still live in blocked: %+v", s.Attempt)
	}
	if h.sess.beginCount() != 0 {
		t.Errorf("sessionAuth.BeginSignIn calls = %d, want 0", h.sess.beginCount())
	}
	// Blocked is terminal for SignIn: no new attempt.
	if err := h.a.SignIn(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if h.web.beginCount() != 1 || h.sess.beginCount() != 0 {
		t.Errorf("SignIn while blocked started an attempt: web=%d sess=%d", h.web.beginCount(), h.sess.beginCount())
	}
}

// SignOut mid-flow joins the attempt goroutine before clearing tokens, so a
// Wait that had already exchanged its code cannot install afterwards.
func TestSignOut_MidFlowJoinsAttemptBeforeClearing(t *testing.T) {
	h := newHarness(t)
	if err := h.a.SignIn(); err != nil {
		t.Fatal(err)
	}
	att := h.web.awaitBegin(t)
	h.rec.awaitAuth(t, "step-1 with url", phaseURL(SignInStep1, att.url))

	if err := h.a.SignOut(); err != nil {
		t.Fatalf("SignOut = %v", err)
	}
	select {
	case <-att.waited:
	default:
		t.Fatal("SignOut returned before the attempt goroutine exited")
	}
	wait, out := h.log.index("wait-cancelled:web"), h.log.index("signout:web")
	if wait < 0 || out < 0 || wait > out {
		t.Errorf("order = %v; want the attempt joined before the token was cleared", h.log.all())
	}
	s := h.a.GetSignInState()
	if s.Phase != SignInIdle || s.Attempt != nil || s.Error != nil || s.Grants.WebAPI {
		t.Errorf("post-SignOut snapshot = %+v", s)
	}
	if h.rec.count("auth:state") == 0 {
		t.Error("SignOut published no auth:state")
	}
}

// startSessionAsync with grant 1 but no grant 2 never opens a browser: it
// settles the session at idle and publishes the half-signed snapshot for the
// stage to render.
func TestStartSessionAsync_NoGrant2DoesNotOpenBrowser(t *testing.T) {
	h := newHarness(t)
	h.web.setSignedIn(true)

	h.a.startSessionAsync()

	if h.sess.beginCount() != 0 || h.web.beginCount() != 0 {
		t.Errorf("BeginSignIn calls web=%d sess=%d, want 0", h.web.beginCount(), h.sess.beginCount())
	}
	if h.opens.Load() != 0 {
		t.Errorf("openURL launches = %d, want 0", h.opens.Load())
	}
	var states []SessionLifecycle
	auths := 0
	for _, e := range h.rec.all() {
		switch d := e.data.(type) {
		case SessionStatePayload:
			states = append(states, d.State)
		case SignInState:
			auths++
			if d.Phase != SignInIdle || !d.Grants.WebAPI || d.Grants.Session {
				t.Errorf("auth:state = %+v, want idle half-signed", d)
			}
		}
	}
	if len(states) == 0 || states[len(states)-1] != SessionIdle {
		t.Errorf("session states = %v, want ending in idle", states)
	}
	if auths == 0 {
		t.Error("no auth:state published")
	}
}

// A revoked refresh token publishes auth:state (idle, both grants gone)
// BEFORE connect:revoked, so the stage is already up when the toast lands.
func TestRevoked_PublishesAuthStateBeforeConnectRevoked(t *testing.T) {
	h := newHarness(t)
	h.web.setSignedIn(true)
	h.sess.setSignedIn(true)
	h.sess.tokenErr = auth.ErrRefreshTokenRevoked

	h.a.startSessionAsync()

	evs := h.rec.all()
	authIdx, revokedIdx := -1, -1
	for i, e := range evs {
		switch e.name {
		case "auth:state":
			if authIdx < 0 {
				authIdx = i
			}
		case "connect:revoked":
			revokedIdx = i
		}
	}
	if revokedIdx < 0 {
		t.Fatalf("connect:revoked not emitted: %s", describe(evs))
	}
	if authIdx < 0 || authIdx > revokedIdx {
		t.Errorf("auth:state index %d, connect:revoked index %d; want auth:state first: %s", authIdx, revokedIdx, describe(evs))
	}
	s := evs[authIdx].data.(SignInState)
	if s.Phase != SignInIdle || s.Grants.WebAPI || s.Grants.Session {
		t.Errorf("auth:state after revocation = %+v, want idle with no grants", s)
	}
}

// mapSignInError classifies with errors.Is on the auth sentinels only;
// the rendered sentence table is the contract's (aria.fm-xzbk §4.5).
func TestMapSignInError(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		step    int
		source  string
		want    *SignInError
		wantNil bool
	}{
		{"nil", nil, 1, "browser", nil, true},
		{"cancel", context.Canceled, 1, "browser", nil, true},
		{"wrapped cancel", fmt.Errorf("x: %w", context.Canceled), 2, "browser", nil, true},
		{"denied access_denied", fmt.Errorf("%w: %s", auth.ErrConsentDenied, "access_denied"), 1, "browser",
			&SignInError{SignInErrDenied, 1, "browser", "Spotify didn't grant access."}, false},
		{"denied other code", fmt.Errorf("%w: %s", auth.ErrConsentDenied, "server_error"), 0, "phone",
			&SignInError{SignInErrDenied, 0, "phone", "Spotify didn't grant access (server_error)."}, false},
		{"state mismatch", auth.ErrStateMismatch, 1, "browser",
			&SignInError{SignInErrInternal, 1, "browser", "The sign-in reply didn't match this request. Try again."}, false},
		{"missing code", auth.ErrMissingCode, 2, "browser",
			&SignInError{SignInErrInternal, 2, "browser", "The sign-in reply didn't match this request. Try again."}, false},
		{"keyring", fmt.Errorf("auth: persist token: %w", fmt.Errorf("%w: dbus", auth.ErrKeyringUnavailable)), 1, "browser",
			&SignInError{SignInErrKeyring, 1, "browser", "aria.fm can't store your sign-in: no keyring is available in this session."}, false},
		{"exchange rejected", fmt.Errorf("%w: %v", auth.ErrCodeExchangeRejected, "invalid_grant"), 0, "phone",
			&SignInError{SignInErrExchange, 0, "phone", "Spotify didn't accept the sign-in. Try again."}, false},
		{"revoked from exchange", auth.ErrRefreshTokenRevoked, 2, "browser",
			&SignInError{SignInErrExchange, 2, "browser", "Spotify didn't accept the sign-in. Try again."}, false},
		{"token endpoint 5xx", fmt.Errorf("%w: %w", auth.ErrTokenExchange, errors.New("auth: token endpoint 503: down")), 1, "browser",
			&SignInError{SignInErrExchange, 1, "browser", "Spotify didn't accept the sign-in. Try again."}, false},
		{"bind", fmt.Errorf("%w %s: %w", auth.ErrBind, "127.0.0.1:5588", errors.New("listen tcp 127.0.0.1:5588: bind: address already in use")), 2, "browser",
			&SignInError{SignInErrListener, 2, "browser", "Couldn't open the sign-in listener on this computer (port 5588 is busy)."}, false},
		{"callback exited", fmt.Errorf("%w: %w", auth.ErrCallbackExited, errors.New("accept: closed")), 1, "browser",
			&SignInError{SignInErrListener, 1, "browser", "The sign-in listener stopped before Spotify answered. Try again."}, false},
		{"anything else", errors.New("boom"), 1, "browser",
			&SignInError{SignInErrInternal, 1, "browser", "Couldn't finish signing in."}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := mapSignInError(c.err, c.step, c.source)
			if c.wantNil {
				if got != nil {
					t.Fatalf("mapSignInError = %+v, want nil", got)
				}
				return
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("mapSignInError = %+v, want %+v", got, c.want)
			}
		})
	}
}

// OpenURL hands only https://aria.fm/ URLs to the system browser.
func TestOpenURL_Allowlist(t *testing.T) {
	var opened []string
	old := openURL
	openURL = func(u string) error { opened = append(opened, u); return nil }
	t.Cleanup(func() { openURL = old })
	a := New(nil, nil, nil, nil, nil, "", nil)

	cases := []struct {
		url  string
		want error
	}{
		{"https://aria.fm/privacy", nil},
		{"https://aria.fm/", nil},
		{"https://aria.fm/auth/callback?x=1", nil},
		{"http://aria.fm/privacy", ErrURLNotAllowed},
		{"https://aria.fm.evil.example/", ErrURLNotAllowed},
		{"https://evil.example/https://aria.fm/", ErrURLNotAllowed},
		{"https://aria.fm@evil.example/", ErrURLNotAllowed},
		{"", ErrURLNotAllowed},
		{"file:///etc/passwd", ErrURLNotAllowed},
	}
	allowed := 0
	for _, c := range cases {
		err := a.OpenURL(c.url)
		if !errors.Is(err, c.want) {
			t.Errorf("OpenURL(%q) = %v, want %v", c.url, err, c.want)
		}
		if c.want == nil {
			allowed++
		}
	}
	if len(opened) != allowed {
		t.Errorf("browser opened %d times (%v), want %d", len(opened), opened, allowed)
	}
}

// epoch is constant for the process and seq is monotonic across concurrent
// publishes: 32 goroutines produce exactly the seqs 1..32, each once.
func TestSnapshotEpochAndSeq(t *testing.T) {
	h := newHarness(t)
	const n = 32
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.a.publishSignIn()
		}()
	}
	wg.Wait()

	var seqs []int
	for _, e := range h.rec.all() {
		s := e.data.(SignInState)
		if s.Epoch != h.a.signInEpoch || s.Epoch <= 0 {
			t.Errorf("epoch = %d, want %d", s.Epoch, h.a.signInEpoch)
		}
		seqs = append(seqs, int(s.Seq))
	}
	sort.Ints(seqs)
	if len(seqs) != n {
		t.Fatalf("emissions = %d, want %d", len(seqs), n)
	}
	for i, s := range seqs {
		if s != i+1 {
			t.Fatalf("seqs = %v, want 1..%d each once", seqs, n)
		}
	}
	if got := h.a.GetSignInState().Seq; got != n {
		t.Errorf("GetSignInState seq = %d, want %d (the newest)", got, n)
	}
}

// Phone and browser both live on step 1; the phone installs grant 1 first.
// The browser attempt is cancelled silently, the door shows linked, the
// listener closes, and step 2 starts on the desktop.
func TestPhoneWinsOverBrowserStep1(t *testing.T) {
	h := newHarness(t)
	p := newFakePhone(h.log)
	h.web.phone = p
	if _, err := h.a.StartPhoneLink(); err != nil {
		t.Fatal(err)
	}
	if err := h.a.SignIn(); err != nil {
		t.Fatal(err)
	}
	att1 := h.web.awaitBegin(t)
	h.rec.awaitAuth(t, "step-1 with url", func(s SignInState) bool {
		return s.Phase == SignInStep1 && s.Attempt.URL == att1.url && s.Phone.Status == PhoneStatusWaiting
	})

	// The phone's /callback installed grant 1.
	h.web.setSignedIn(true)
	p.events <- auth.PhoneEvent{Kind: auth.PhoneLinked}

	att2 := h.sess.awaitBegin(t)
	s := h.rec.awaitAuth(t, "step-2 linked", func(s SignInState) bool {
		return s.Phase == SignInStep2 && s.Attempt != nil && s.Attempt.URL == att2.url
	})
	if s.Phone.Status != PhoneStatusLinked {
		t.Errorf("phone.status = %s, want linked", s.Phone.Status)
	}
	select {
	case <-att1.waited:
	case <-time.After(awaitTimeout):
		t.Fatal("browser step-1 attempt was not cancelled")
	}
	if !errors.Is(att1.waitErr, context.Canceled) {
		t.Errorf("browser attempt Wait = %v, want context.Canceled", att1.waitErr)
	}
	if p.closeCount() != 1 {
		t.Errorf("phone Close calls = %d, want 1", p.closeCount())
	}
	if s.Error != nil {
		t.Errorf("error = %+v; the losing browser attempt must exit silently", s.Error)
	}
	// The cancelled goroutine must not have published an idle frame.
	for _, e := range h.rec.all() {
		if st, ok := e.data.(SignInState); ok && st.Phase == SignInIdle && st.Seq > 1 {
			t.Errorf("stale browser goroutine published idle: %s", describe(h.rec.all()))
			break
		}
	}
}

// Phone win with grant 2 already held: no second consent is requested; the
// pre-flight runs and the snapshot settles on done with the door linked.
func TestPhoneLinked_Grant2HeldSkipsStep2(t *testing.T) {
	h := newHarness(t)
	h.sess.setSignedIn(true)
	p := newFakePhone(h.log)
	h.web.phone = p
	if _, err := h.a.StartPhoneLink(); err != nil {
		t.Fatal(err)
	}
	h.web.setSignedIn(true)
	p.events <- auth.PhoneEvent{Kind: auth.PhoneLinked}

	s := h.rec.awaitAuth(t, "done", func(s SignInState) bool { return s.Phase == SignInDone && s.Account != nil })
	if s.Phone.Status != PhoneStatusLinked || s.Attempt != nil {
		t.Errorf("snapshot = %+v, want linked door and no attempt", s)
	}
	if h.sess.beginCount() != 0 {
		t.Errorf("sessionAuth.BeginSignIn calls = %d, want 0", h.sess.beginCount())
	}
	// A recovery-time StartPhoneLink during step 2 keeps the linked card.
	again, _ := h.a.StartPhoneLink()
	if again.Phone.Status != PhoneStatusLinked {
		t.Errorf("StartPhoneLink after link = %s, want linked kept", again.Phone.Status)
	}
}

// Grant 1 from the browser closes the phone listener: the door has no job
// left and a dead QR must not stay on screen.
func TestBrowserGrant1ClosesPhone(t *testing.T) {
	h := newHarness(t)
	p := newFakePhone(h.log)
	h.web.phone = p
	if _, err := h.a.StartPhoneLink(); err != nil {
		t.Fatal(err)
	}
	if err := h.a.SignIn(); err != nil {
		t.Fatal(err)
	}
	att := h.web.awaitBegin(t)
	att.release <- nil

	s := h.rec.awaitAuth(t, "step-2", phaseIs(SignInStep2))
	if s.Phone.Status != PhoneStatusOff || s.Phone.LinkURL != "" {
		t.Errorf("phone after browser grant 1 = %+v, want off", s.Phone)
	}
	if p.closeCount() != 1 {
		t.Errorf("phone Close calls = %d, want 1", p.closeCount())
	}
}

// No LAN is a payload state, not an error; a live link is returned as-is
// without binding a second listener.
func TestStartPhoneLink_IdempotentAndUnavailable(t *testing.T) {
	h := newHarness(t)
	h.web.phoneErr = auth.ErrNoLANAddress

	s, err := h.a.StartPhoneLink()
	if err != nil {
		t.Fatalf("StartPhoneLink with no LAN = %v, want nil", err)
	}
	if s.Phone.Status != PhoneStatusUnavailable || s.Phone.Reason != "no-lan" {
		t.Errorf("phone = %+v, want unavailable/no-lan", s.Phone)
	}
	if s.Phase != SignInIdle {
		t.Errorf("phase = %s, want idle", s.Phase)
	}

	h.web.mu.Lock()
	h.web.phoneErr = fmt.Errorf("%w %s: %w", auth.ErrBind, "0.0.0.0:0", errors.New("permission denied"))
	h.web.mu.Unlock()
	s, err = h.a.StartPhoneLink()
	if err != nil || s.Phone.Status != PhoneStatusUnavailable || s.Phone.Reason != "bind-failed" {
		t.Errorf("bind failure = %+v, %v; want unavailable/bind-failed, nil", s.Phone, err)
	}

	p := newFakePhone(h.log)
	h.web.mu.Lock()
	h.web.phoneErr = nil
	h.web.phone = p
	h.web.mu.Unlock()
	s, err = h.a.StartPhoneLink()
	if err != nil {
		t.Fatal(err)
	}
	if s.Phone.Status != PhoneStatusWaiting || s.Phone.LinkURL != p.LinkURL() || s.Phone.ExpiresAtMs != p.ExpiresAt().UnixMilli() {
		t.Errorf("phone = %+v, want waiting with %s", s.Phone, p.LinkURL())
	}
	again, err := h.a.StartPhoneLink()
	if err != nil {
		t.Fatal(err)
	}
	if again.Phone != s.Phone {
		t.Errorf("second StartPhoneLink phone = %+v, want unchanged %+v", again.Phone, s.Phone)
	}
	h.web.mu.Lock()
	starts := h.web.phoneStarts
	h.web.mu.Unlock()
	if starts != 3 {
		t.Errorf("auth.StartPhoneLink calls = %d, want 3 (two failures + one bind; the idempotent call binds nothing)", starts)
	}

	// Grant 1 held: the door is off and nothing binds.
	h.web.setSignedIn(true)
	if err := h.a.StopPhoneLink(); err != nil {
		t.Fatal(err)
	}
	s, _ = h.a.StartPhoneLink()
	if s.Phone.Status != PhoneStatusOff {
		t.Errorf("phone with grant 1 held = %+v, want off", s.Phone)
	}
}

// "New code" clears unreachable: the RPC rotates and sets waiting with the
// rotated URL; the event handler alone never clears it.
func TestRotatePhoneLink_ClearsUnreachable(t *testing.T) {
	h := newHarness(t)
	if _, err := h.a.RotatePhoneLink(); !errors.Is(err, ErrPhoneLinkNotRunning) {
		t.Fatalf("RotatePhoneLink with no link = %v, want ErrPhoneLinkNotRunning", err)
	}
	p := newFakePhone(h.log)
	h.web.phone = p
	if _, err := h.a.StartPhoneLink(); err != nil {
		t.Fatal(err)
	}
	h.rec.awaitAuth(t, "waiting", func(s SignInState) bool { return s.Phone.Status == PhoneStatusWaiting })

	exp := time.Date(2026, 9, 4, 12, 10, 0, 0, time.UTC)
	p.events <- auth.PhoneEvent{Kind: auth.PhoneUnreachable, LinkURL: "http://10.0.0.5:41987/link/timeout", ExpiresAt: exp}
	s := h.rec.awaitAuth(t, "unreachable", func(s SignInState) bool { return s.Phone.Status == PhoneStatusUnreachable })
	if s.Phone.LinkURL != "http://10.0.0.5:41987/link/timeout" || s.Phone.ExpiresAtMs != exp.UnixMilli() {
		t.Errorf("unreachable link = %+v, want the event's rotated pair", s.Phone)
	}

	// A timer rotation must not clear the warning.
	p.Rotate()
	s = h.rec.awaitAuth(t, "rotated", func(s SignInState) bool { return s.Phone.LinkURL == p.LinkURL() })
	if s.Phone.Status != PhoneStatusUnreachable {
		t.Errorf("status after timer rotation = %s, want unreachable kept", s.Phone.Status)
	}

	s, err := h.a.RotatePhoneLink()
	if err != nil {
		t.Fatal(err)
	}
	if s.Phone.Status != PhoneStatusWaiting || s.Phone.LinkURL != p.LinkURL() {
		t.Errorf("after RotatePhoneLink = %+v, want waiting with %s", s.Phone, p.LinkURL())
	}
	p.mu.Lock()
	rotates := p.rotates
	p.mu.Unlock()
	if rotates != 2 {
		t.Errorf("Rotate calls = %d, want 2 (timer + RPC)", rotates)
	}
}

// SignOut closes the phone listener before clearing tokens, so a phone
// callback in flight cannot install into an emptied keyring.
func TestSignOut_ClosesPhoneBeforeClearingTokens(t *testing.T) {
	h := newHarness(t)
	p := newFakePhone(h.log)
	h.web.phone = p
	if _, err := h.a.StartPhoneLink(); err != nil {
		t.Fatal(err)
	}
	if err := h.a.SignOut(); err != nil {
		t.Fatal(err)
	}
	closeIdx, outIdx := h.log.index("phone-close"), h.log.index("signout:web")
	if closeIdx < 0 || outIdx < 0 || closeIdx > outIdx {
		t.Errorf("order = %v; want phone closed before the token was cleared", h.log.all())
	}
	s := h.a.GetSignInState()
	if s.Phone.Status != PhoneStatusOff || s.Phase != SignInIdle {
		t.Errorf("post-SignOut snapshot = %+v", s)
	}
	if p.closeCount() != 1 {
		t.Errorf("phone Close calls = %d, want 1", p.closeCount())
	}
}

// The wire shape is the shared vocabulary (contract §1): exactly these keys,
// spelled exactly so, at every level. The frontend fixtures spell the same.
func TestSignInStateJSONKeys(t *testing.T) {
	full := SignInState{
		Epoch:   1,
		Seq:     2,
		Phase:   SignInStep2,
		Grants:  SignInGrants{WebAPI: true},
		Attempt: &SignInAttemptInfo{URL: "u", Source: "browser", StartedAtMs: 3},
		Phone:   PhoneLinkState{Status: PhoneStatusUnavailable, LinkURL: "l", ExpiresAtMs: 4, Reason: "no-lan"},
		Account: &SignInAccount{DisplayName: "Robin", Product: "free", Blocked: "premium-required"},
		Error:   &SignInError{Code: SignInErrDenied, Step: 1, Source: "browser", Message: "m"},
	}
	raw, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	keysOf := func(v any) []string {
		obj, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("not an object: %v", v)
		}
		ks := make([]string, 0, len(obj))
		for k := range obj {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		return ks
	}
	want := map[string][]string{
		"":        {"account", "attempt", "epoch", "error", "grants", "phase", "phone", "seq"},
		"grants":  {"session", "web_api"},
		"attempt": {"source", "started_at_ms", "url"},
		"phone":   {"expires_at_ms", "link_url", "reason", "status"},
		"account": {"blocked", "display_name", "product"},
		"error":   {"code", "message", "source", "step"},
	}
	for path, w := range want {
		v := any(m)
		if path != "" {
			v = m[path]
		}
		if got := keysOf(v); !reflect.DeepEqual(got, w) {
			t.Errorf("keys of %q = %v, want %v", path, got, w)
		}
	}
	if m["phase"] != "step-2" || m["phone"].(map[string]any)["status"] != "unavailable" || m["error"].(map[string]any)["code"] != "denied" {
		t.Errorf("enum spellings: %s", raw)
	}

	// Optional fields are absent, not null, in the minimal snapshot.
	minRaw, _ := json.Marshal(SignInState{Phase: SignInIdle, Phone: PhoneLinkState{Status: PhoneStatusOff}})
	var mm map[string]any
	_ = json.Unmarshal(minRaw, &mm)
	if got := keysOf(mm); !reflect.DeepEqual(got, []string{"epoch", "grants", "phase", "phone", "seq"}) {
		t.Errorf("minimal keys = %v; optional fields must be omitted", got)
	}
	if got := keysOf(mm["phone"]); !reflect.DeepEqual(got, []string{"status"}) {
		t.Errorf("minimal phone keys = %v, want status only", got)
	}
}

// PhoneScanned flips the door to scanned; a later refusal (Spotify declined
// on the phone) returns it to waiting with a phone-sourced error frame. The
// door stays up — a rescan is the recovery, so the listener must not teardown.
func TestPhoneEvent_ScannedAndFailed(t *testing.T) {
	h := newHarness(t)
	p := newFakePhone(h.log)
	h.web.phone = p
	if _, err := h.a.StartPhoneLink(); err != nil {
		t.Fatal(err)
	}
	h.rec.awaitAuth(t, "waiting", func(s SignInState) bool { return s.Phone.Status == PhoneStatusWaiting })

	p.events <- auth.PhoneEvent{Kind: auth.PhoneScanned, LinkURL: "http://10.0.0.5:41987/link/n2"}
	s := h.rec.awaitAuth(t, "scanned", func(s SignInState) bool { return s.Phone.Status == PhoneStatusScanned })
	if s.Phone.LinkURL != "http://10.0.0.5:41987/link/n2" {
		t.Errorf("scanned link = %+v, want the event's rotated URL", s.Phone)
	}
	if s.Phone.Status != PhoneStatusScanned || s.Error != nil {
		t.Errorf("scanned snapshot = %+v, want scanned and error-free", s)
	}

	p.events <- auth.PhoneEvent{Kind: auth.PhoneFailed, Err: auth.ErrConsentDenied}
	s = h.rec.awaitAuth(t, "waiting after refusal", func(s SignInState) bool {
		return s.Phone.Status == PhoneStatusWaiting && s.Error != nil
	})
	if s.Error.Code != SignInErrDenied || s.Error.Source != "phone" || s.Error.Step != 0 {
		t.Errorf("error = %+v, want denied/phone/step 0", s.Error)
	}
	if p.closeCount() != 0 {
		t.Errorf("phone Close calls = %d, want 0 (a refusal keeps the door up)", p.closeCount())
	}
}

// A keyring failure is the one failure that rolls the door back: the consent
// landed and the grant lives only in memory, so the attempt unwinds it (signs
// the web grant out) and closes the listener — the stage never shows a lit
// lamp beside a "can't store" error, and a rescan cannot loop through the
// same persist failure.
func TestPhoneEvent_FailedKeyringRollsBackGrant(t *testing.T) {
	h := newHarness(t)
	p := newFakePhone(h.log)
	h.web.phone = p
	if _, err := h.a.StartPhoneLink(); err != nil {
		t.Fatal(err)
	}
	h.rec.awaitAuth(t, "waiting", func(s SignInState) bool { return s.Phone.Status == PhoneStatusWaiting })

	// The persist step failed AFTER the consent landed, so the grant still
	// stands in the manager's memory — that is the rollback's "in-memory grant".
	h.web.setSignedIn(true)
	p.events <- auth.PhoneEvent{Kind: auth.PhoneFailed, Err: auth.ErrKeyringUnavailable}

	s := h.rec.awaitAuth(t, "off after keyring failure", func(s SignInState) bool {
		return s.Phone.Status == PhoneStatusOff && s.Error != nil && s.Error.Code == SignInErrKeyring
	})
	if s.Error.Source != "phone" || s.Error.Step != 0 {
		t.Errorf("error = %+v, want keyring/phone/step 0", s.Error)
	}
	if h.web.IsSignedIn() {
		t.Error("web grant still held after keyring rollback")
	}
	if p.closeCount() != 1 {
		t.Errorf("phone Close calls = %d, want 1 (the door rolls back with its grant)", p.closeCount())
	}
	if idx := h.log.index("signout:web"); idx < 0 {
		t.Errorf("no signout:web recorded: %s", h.log.all())
	}
}

// A phone link that closes on its own (real Serve dying idle) would strand
// the door on a dead QR if nobody noticed. watchPhone detaches it, publishes
// off, and restarts the listener while the app is alive — the stage gets a
// fresh link instead of a tombstone.
func TestWatchPhone_SelfDeathRestarts(t *testing.T) {
	h := newHarness(t)
	var made []*fakePhone
	h.web.phoneFactory = func() *fakePhone {
		p := newFakePhone(h.log)
		made = append(made, p)
		return p
	}
	if _, err := h.a.StartPhoneLink(); err != nil {
		t.Fatal(err)
	}
	h.rec.awaitAuth(t, "waiting", func(s SignInState) bool { return s.Phone.Status == PhoneStatusWaiting })

	// The listener falls over on its own: Close tears down the event channel
	// the App is watching, exactly as the real Serve-error path does.
	_ = made[0].Close()

	h.rec.awaitAuth(t, "off", func(s SignInState) bool { return s.Phone.Status == PhoneStatusOff })
	h.rec.awaitAuth(t, "restarted", func(s SignInState) bool { return s.Phone.Status == PhoneStatusWaiting })

	deadline := time.Now().Add(awaitTimeout)
	for len(made) < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if len(made) != 2 {
		t.Fatalf("phone links created = %d, want 2 (original + self-death restart)", len(made))
	}
	if made[0].closeCount() != 1 {
		t.Errorf("original link Close calls = %d, want 1", made[0].closeCount())
	}
	// The restarted door actually works.
	if _, err := h.a.RotatePhoneLink(); err != nil {
		t.Errorf("RotatePhoneLink on the restarted door = %v", err)
	}
}

// Shutdown joins the browser attempt BEFORE closing the phone listener: a
// Wait that returned with a successful exchange could otherwise install a
// grant into a keyring we are walking away from, in the same window the
// listener is torn down in.
func TestShutdown_JoinsAttemptBeforeClosingPhone(t *testing.T) {
	h := newHarness(t)
	p := newFakePhone(h.log)
	h.web.phone = p
	if _, err := h.a.StartPhoneLink(); err != nil {
		t.Fatal(err)
	}
	h.rec.awaitAuth(t, "waiting", func(s SignInState) bool { return s.Phone.Status == PhoneStatusWaiting })

	if err := h.a.SignIn(); err != nil {
		t.Fatal(err)
	}
	h.web.awaitBegin(t)
	h.rec.awaitAuth(t, "step-1", phaseIs(SignInStep1))

	h.a.Shutdown()

	waitIdx, closeIdx := h.log.index("wait-cancelled:web"), h.log.index("phone-close")
	if waitIdx < 0 {
		t.Fatalf("attempt was not joined (no wait-cancelled:web): %s", h.log.all())
	}
	if closeIdx < 0 {
		t.Fatalf("phone not closed: %s", h.log.all())
	}
	if waitIdx > closeIdx {
		t.Errorf("order = %s; want the attempt joined before the phone closes", h.log.all())
	}
}
