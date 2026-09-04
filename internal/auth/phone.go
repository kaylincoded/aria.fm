package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Phone link (aria.fm-xzbk.2): an ephemeral LAN listener that lets the phone
// complete the Web API grant for this desktop.
//
//	desktop QR  →  phone GET /link/<nonce>  →  302 Spotify consent
//	Spotify     →  https://aria.fm/auth/callback?code&state
//	site page   →  phone GET http://<lan-ip>:<port>/callback?code&state
//	desktop     →  exchange (PKCE verifier never left this process) → install
//
// One nonce is live at a time and rotates every RotateEvery; the previous
// one stays valid until its own TTL so a phone that scanned just before a
// rotation is not told its code expired mid-consent. Each nonce is minted
// together with its PKCE verifier and redeemed at most once on /callback.

// Timing constants. All timers live here, in Go, so a frontend reconnect
// cannot reset one clock and not the other.
const (
	// phoneRotateEvery is how often the QR redraws with a fresh nonce.
	phoneRotateEvery = 5 * time.Minute
	// phoneNonceTTL is how long a nonce is accepted after it was issued —
	// one rotation plus enough grace for a ReachTimeout that straddles a
	// rotation: a scan on the previous nonce may still be awaiting /callback
	// up to phoneReachTimeout after /link, so the previous nonce must outlive
	// the swap by at least that much.
	phoneNonceTTL = 7*time.Minute + 30*time.Second
	// phoneReachTimeout runs from the first /link GET on a nonce. Password
	// plus 2FA on a phone takes up to ~90 s; 120 s keeps that from reading
	// as "couldn't reach this computer".
	phoneReachTimeout = 120 * time.Second
	// phoneExchangeTimeout bounds the token round-trip in /callback.
	phoneExchangeTimeout = 60 * time.Second
	// phoneHeaderTimeout is http.Server.ReadHeaderTimeout (gosec G112).
	phoneHeaderTimeout = 5 * time.Second
	// phoneMaxHeaderBytes caps request headers; the two routes carry a URL
	// and nothing else.
	phoneMaxHeaderBytes = 8 << 10
	// phoneShutdownGrace is how long Close lets an in-flight response
	// finish before it forces the socket shut.
	phoneShutdownGrace = 2 * time.Second
	// phoneEventBuffer is the Events channel depth.
	phoneEventBuffer = 16
)

// PhoneLinkOptions configures StartPhoneLink. The zero value is production;
// tests bind loopback and inject the clock.
type PhoneLinkOptions struct {
	Bind         string           // "" → "0.0.0.0:0"; tests "127.0.0.1:0"
	AdvertiseIP  net.IP           // nil → the default route's private IPv4; tests 127.0.0.1
	SiteRedirect string           // "" → PhoneRedirectURI
	RotateEvery  time.Duration    // 0 → phoneRotateEvery
	NonceTTL     time.Duration    // 0 → phoneNonceTTL
	ReachTimeout time.Duration    // 0 → phoneReachTimeout
	Now          func() time.Time // nil → time.Now
}

func (o PhoneLinkOptions) withDefaults() PhoneLinkOptions {
	if o.Bind == "" {
		// 0.0.0.0 rather than the advertised IP: a DHCP renew mid-stage
		// would orphan a socket bound to the old address, while a wildcard
		// bind keeps serving and only the QR's host needs to be right.
		o.Bind = "0.0.0.0:0"
	}
	if o.SiteRedirect == "" {
		o.SiteRedirect = PhoneRedirectURI
	}
	if o.RotateEvery <= 0 {
		o.RotateEvery = phoneRotateEvery
	}
	if o.NonceTTL <= 0 {
		o.NonceTTL = phoneNonceTTL
	}
	if o.ReachTimeout <= 0 {
		o.ReachTimeout = phoneReachTimeout
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return o
}

// PhoneEventKind names what a PhoneEvent reports.
type PhoneEventKind int

const (
	// PhoneRotated: a new nonce is live. LinkURL and ExpiresAt are set.
	// Emitted by Rotate and the rotation timer only; rotations that
	// accompany a failure or timeout ride inside that event instead.
	PhoneRotated PhoneEventKind = iota + 1
	// PhoneScanned: first GET on /link for a live nonce.
	PhoneScanned
	// PhoneLinked: the token is installed. The link has no further job;
	// the consumer closes it.
	PhoneLinked
	// PhoneUnreachable: no /callback within ReachTimeout of the scan. The
	// link has already rotated; LinkURL and ExpiresAt are the new pair.
	PhoneUnreachable
	// PhoneFailed: the phone reached /callback but the sign-in did not
	// complete. Err is set; the link has already rotated.
	PhoneFailed
)

// PhoneEvent is one step of the phone flow, delivered on Events.
type PhoneEvent struct {
	Kind      PhoneEventKind
	LinkURL   string
	ExpiresAt time.Time
	Err       error
}

// phoneNonce is one nonce+verifier pair and what has happened to it.
type phoneNonce struct {
	nonce     string
	verifier  string
	issuedAt  time.Time
	scannedAt time.Time   // zero until the first /link GET
	used      bool        // set by /callback before anything slow
	reach     *time.Timer // started on scan; fires reachTick(nonce)
}

// live reports whether the nonce exists and is inside its TTL.
func (n *phoneNonce) live(now time.Time, ttl time.Duration) bool {
	return n.nonce != "" && now.Before(n.issuedAt.Add(ttl))
}

// PhoneLink is a running phone-link listener. Create with
// Manager.StartPhoneLink; always Close it.
type PhoneLink struct {
	m        *Manager
	opts     PhoneLinkOptions
	hostport string // advertised "ip:port", bound into every state
	ln       net.Listener
	srv      *http.Server
	// serveDone is closed when the Serve goroutine returns. Close joins it
	// after closing ln directly: srv.Shutdown only closes listeners Serve
	// has registered, so a Close that beats the goroutine to trackListener
	// would otherwise return with the port still bound.
	serveDone  chan struct{}
	ctx        context.Context
	cancel     context.CancelFunc
	stopParent func() bool
	events     chan PhoneEvent

	mu          sync.Mutex
	cur, prev   phoneNonce
	rotateTimer *time.Timer
	closed      bool
	// wg counts handlers in flight. Add happens under mu and only while
	// !closed; Wait happens after closed is set, so the two are ordered
	// and Close genuinely joins every handler.
	wg sync.WaitGroup

	closeOnce sync.Once
	closeErr  error
}

// StartPhoneLink binds the LAN listener and mints the first nonce. It
// returns ErrNoLANAddress when the host has no private IPv4 to advertise
// and a wrapped ErrBind when the bind fails; both are normal conditions
// the caller renders, not faults. The link dies with ctx or with Close,
// whichever comes first.
func (m *Manager) StartPhoneLink(ctx context.Context, opts PhoneLinkOptions) (*PhoneLink, error) {
	opts = opts.withDefaults()
	ip := opts.AdvertiseIP
	if ip == nil {
		ip = pickLANIPv4()
	}
	if ip == nil {
		return nil, ErrNoLANAddress
	}
	ln, err := net.Listen("tcp4", opts.Bind)
	if err != nil {
		return nil, fmt.Errorf("%w %s: %w", ErrBind, opts.Bind, err)
	}
	port := ln.Addr().(*net.TCPAddr).Port

	p := &PhoneLink{
		m:         m,
		opts:      opts,
		hostport:  net.JoinHostPort(ip.String(), strconv.Itoa(port)),
		ln:        ln,
		serveDone: make(chan struct{}),
		events:    make(chan PhoneEvent, phoneEventBuffer),
	}
	p.ctx, p.cancel = context.WithCancel(ctx)

	// Go 1.22 patterns: "GET" also matches HEAD, which link-preview bots
	// send; handleLink treats HEAD as a look, not a scan.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /link/{nonce}", p.handleLink)
	mux.HandleFunc("GET /callback", p.handleCallback)
	p.srv = &http.Server{
		Handler:           p.track(mux),
		ReadHeaderTimeout: phoneHeaderTimeout,
		MaxHeaderBytes:    phoneMaxHeaderBytes,
	}

	p.mu.Lock()
	err = p.rotateLocked()
	p.mu.Unlock()
	if err != nil {
		_ = ln.Close()
		p.cancel()
		return nil, err
	}

	go func() {
		err := p.srv.Serve(ln)
		// Signal before the self-Close below: Close joins serveDone, and
		// this goroutine is the one that closes it.
		close(p.serveDone)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("auth: phone link: serve: %v", err)
			_ = p.Close()
		}
	}()
	// stopParent is touched both here and by the self-Close path above (a
	// Serve error fires Close while StartPhoneLink is still assigning the
	// stop func — and an already-done ctx makes AfterFunc run the callback
	// in its own goroutine immediately), so both the write and the later
	// read in Close go under p.mu (aria.fm-xzbk.2).
	p.mu.Lock()
	p.stopParent = context.AfterFunc(ctx, func() { _ = p.Close() })
	p.mu.Unlock()
	log.Printf("auth: phone link: listening on %s (advertising %s)", ln.Addr(), p.hostport)
	return p, nil
}

// LinkURL is what the QR encodes. It changes on every rotation.
func (p *PhoneLink) LinkURL() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.linkURLLocked()
}

// ExpiresAt is when the current nonce rotates out of the QR. Display only:
// the nonce itself stays accepted until issued + NonceTTL.
func (p *PhoneLink) ExpiresAt() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.expiresAtLocked()
}

// Events delivers the flow's steps. Buffered; closed by Close.
func (p *PhoneLink) Events() <-chan PhoneEvent { return p.events }

// Rotate mints a new nonce+verifier now ("New code"). The previous pair is
// kept until its own TTL. Emits PhoneRotated.
func (p *PhoneLink) Rotate() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	if err := p.rotateLocked(); err != nil {
		log.Printf("auth: phone link: rotate: %v", err)
		return
	}
	p.emitLocked(PhoneEvent{Kind: PhoneRotated, LinkURL: p.linkURLLocked(), ExpiresAt: p.expiresAtLocked()})
}

// Close stops the listener and joins every handler. Idempotent. A handler
// mid-exchange is aborted through p.ctx, and install is refused once closed
// (checked under mu), so no token can land after Close returns — which is
// what lets SignOut clear tokens without racing a late phone callback.
func (p *PhoneLink) Close() error {
	p.closeOnce.Do(func() {
		// Read stopParent under mu: StartPhoneLink may still be assigning it
		// while a Serve error fires this Close (aria.fm-xzbk.2). Call stop
		// outside the lock — it returns false fast when the caller has
		// already fired, so dropping mu first cannot cause an extra Close.
		p.mu.Lock()
		stop := p.stopParent
		p.mu.Unlock()
		if stop != nil {
			stop()
		}
		// Cancel first: a handler blocked in emitLocked or in the token
		// POST wakes on ctx and releases mu before we take it.
		p.cancel()

		p.mu.Lock()
		p.closed = true
		if p.rotateTimer != nil {
			p.rotateTimer.Stop()
		}
		for _, n := range []*phoneNonce{&p.cur, &p.prev} {
			if n.reach != nil {
				n.reach.Stop()
			}
		}
		p.mu.Unlock()

		// Graceful: the phone's "Done." page is being written by the very
		// handler whose PhoneLinked event made the app call Close. A hard
		// Close would truncate it; Shutdown lets it flush, then forces.
		ctx, cancel := context.WithTimeout(context.Background(), phoneShutdownGrace)
		err := p.srv.Shutdown(ctx)
		cancel()
		if err != nil {
			_ = p.srv.Close()
			if !errors.Is(err, http.ErrServerClosed) {
				p.closeErr = fmt.Errorf("auth: phone link: shutdown: %w", err)
			}
		}
		// The port is provably free when Close returns, whatever the Serve
		// goroutine's scheduling: close the listener ourselves and join
		// Serve (see serveDone). Idempotent over Shutdown's own close.
		_ = p.ln.Close()
		<-p.serveDone
		p.wg.Wait()

		p.mu.Lock()
		close(p.events)
		p.mu.Unlock()
	})
	return p.closeErr
}

// --- internals; every *Locked method requires p.mu ---

func (p *PhoneLink) linkURLLocked() string {
	return "http://" + p.hostport + "/link/" + p.cur.nonce
}

func (p *PhoneLink) expiresAtLocked() time.Time {
	return p.cur.issuedAt.Add(p.opts.RotateEvery)
}

// emitLocked delivers ev unless the link is closed. The send waits for the
// consumer rather than dropping — a dropped PhoneLinked would leave the app
// waiting on a grant that is already installed — and escapes on p.ctx so
// Close, which cancels before locking, can never deadlock against it.
func (p *PhoneLink) emitLocked(ev PhoneEvent) {
	if p.closed {
		return
	}
	select {
	case p.events <- ev:
	case <-p.ctx.Done():
	}
}

// rotateLocked mints a fresh pair and makes it current. Both values are
// generated before either is swapped in so a rand failure leaves the old
// pair intact. The dropped pair's reach timer is stopped; the rotation
// timer restarts from now.
func (p *PhoneLink) rotateLocked() error {
	nonce, err := generateState()
	if err != nil {
		return err
	}
	verifier, err := generateVerifier()
	if err != nil {
		return err
	}
	if p.prev.reach != nil {
		p.prev.reach.Stop()
	}
	p.prev = p.cur
	p.cur = phoneNonce{nonce: nonce, verifier: verifier, issuedAt: p.opts.Now()}
	if p.rotateTimer != nil {
		p.rotateTimer.Stop()
	}
	p.rotateTimer = time.AfterFunc(p.opts.RotateEvery, p.rotateTick)
	return nil
}

// failLocked records a failed redemption: rotate silently and report the
// failure with the new link so the QR is already fresh when the app renders
// the error.
func (p *PhoneLink) failLocked(err error) {
	if rerr := p.rotateLocked(); rerr != nil {
		log.Printf("auth: phone link: rotate after failure: %v", rerr)
	}
	log.Printf("auth: phone link: %v", err)
	p.emitLocked(PhoneEvent{Kind: PhoneFailed, LinkURL: p.linkURLLocked(), ExpiresAt: p.expiresAtLocked(), Err: err})
}

// rotateTick is the rotation timer's callback.
func (p *PhoneLink) rotateTick() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	if err := p.rotateLocked(); err != nil {
		log.Printf("auth: phone link: rotate: %v", err)
		return
	}
	p.emitLocked(PhoneEvent{Kind: PhoneRotated, LinkURL: p.linkURLLocked(), ExpiresAt: p.expiresAtLocked()})
}

// reachTick fires ReachTimeout after nonce was first scanned. If /callback
// has not redeemed it by then the phone finished with Spotify but could not
// reach this host (different Wi-Fi, firewall prompt denied). The current
// nonce is rotated so the QR is fresh; a nonce already demoted to previous
// is left alone because the current one is untouched. The timed-out nonce
// stays accepted until its TTL — a slow phone that does arrive still links.
func (p *PhoneLink) reachTick(nonce string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	var n *phoneNonce
	switch {
	case nonce != "" && nonce == p.cur.nonce:
		n = &p.cur
	case nonce != "" && nonce == p.prev.nonce:
		n = &p.prev
	default:
		return // two rotations old; nothing to report
	}
	if n.used {
		return // /callback arrived
	}
	if n == &p.cur {
		if err := p.rotateLocked(); err != nil {
			log.Printf("auth: phone link: rotate after timeout: %v", err)
		}
	}
	p.emitLocked(PhoneEvent{Kind: PhoneUnreachable, LinkURL: p.linkURLLocked(), ExpiresAt: p.expiresAtLocked()})
}

// lookupLocked finds a live nonce. Both slots are always compared, in
// constant time, so a response's timing does not say which slot matched.
func (p *PhoneLink) lookupLocked(nonce string) *phoneNonce {
	now := p.opts.Now()
	var found *phoneNonce
	for _, n := range []*phoneNonce{&p.cur, &p.prev} {
		match := subtle.ConstantTimeCompare([]byte(nonce), []byte(n.nonce)) == 1
		if match && n.live(now, p.opts.NonceTTL) {
			found = n
		}
	}
	return found
}

// track wraps the mux: refuses requests once closed, counts the rest in wg
// so Close can join them, and stamps the headers every response carries.
func (p *PhoneLink) track(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			writePhonePage(w, phonePageUsed)
			return
		}
		p.wg.Add(1)
		p.mu.Unlock()
		defer p.wg.Done()

		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// handleLink is GET /link/{nonce}: the QR's target. A live nonce redirects
// to Spotify with state = nonce.ip:port; the nonce is NOT consumed here —
// camera apps and messengers prefetch links, and consuming on the prefetch
// would burn the code before the phone ever reaches Spotify. A GET (not a
// HEAD from a preview bot) records the scan once and starts the reach timer.
func (p *PhoneLink) handleLink(w http.ResponseWriter, r *http.Request) {
	got := r.PathValue("nonce")

	p.mu.Lock()
	n := p.lookupLocked(got)
	if n == nil || n.used {
		p.mu.Unlock()
		writePhonePage(w, phonePageExpired)
		return
	}
	if r.Method == http.MethodGet && n.scannedAt.IsZero() {
		n.scannedAt = p.opts.Now()
		nonce := n.nonce
		n.reach = time.AfterFunc(p.opts.ReachTimeout, func() { p.reachTick(nonce) })
		p.emitLocked(PhoneEvent{Kind: PhoneScanned, LinkURL: p.linkURLLocked(), ExpiresAt: p.expiresAtLocked()})
	}
	target := authorizeURL(p.m.cfg.ClientID, p.opts.SiteRedirect, p.m.cfg.Scopes, n.verifier, n.nonce+"."+p.hostport)
	p.mu.Unlock()

	http.Redirect(w, r, target, http.StatusFound)
}

// handleCallback is GET /callback: the site page's bounce. Checks run
// cheapest-first and nothing is consumed until the whole state has proven
// itself ours: a stranger's redirect with a real nonce and a foreign
// host:port gets 400 and burns nothing.
func (p *PhoneLink) handleCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	state := q.Get("state")
	nonceHalf := state
	if i := strings.IndexByte(state, '.'); i >= 0 {
		nonceHalf = state[:i]
	}

	p.mu.Lock()
	n := p.lookupLocked(nonceHalf)
	if n == nil {
		p.mu.Unlock()
		writePhonePage(w, phonePageExpired)
		return
	}
	if subtle.ConstantTimeCompare([]byte(state), []byte(n.nonce+"."+p.hostport)) != 1 {
		p.mu.Unlock()
		writePhonePage(w, phonePageBadRequest)
		return
	}
	if n.used {
		p.mu.Unlock()
		writePhonePage(w, phonePageUsed)
		return
	}
	// Mark used before anything slow: a replay during the exchange must
	// see 409, not start a second exchange with the same code.
	n.used = true
	if n.reach != nil {
		n.reach.Stop()
	}
	verifier := n.verifier

	if errCode := q.Get("error"); errCode != "" {
		p.failLocked(fmt.Errorf("%w: %s", ErrConsentDenied, errCode))
		p.mu.Unlock()
		writePhonePage(w, phonePageDenied)
		return
	}
	code := q.Get("code")
	if code == "" {
		// Neither code nor error: the desktop would otherwise sit in
		// "scanned" for good, because the used flag also silences the
		// reach timer. Report it so the stage returns to waiting.
		p.failLocked(ErrMissingCode)
		p.mu.Unlock()
		writePhonePage(w, phonePageBadRequest)
		return
	}
	p.mu.Unlock()

	// Bounded by p.ctx, not the request's: Close must be able to abort
	// this, and the phone closing its tab must not.
	ctx, cancel := context.WithTimeout(p.ctx, phoneExchangeTimeout)
	tok, err := p.m.exchangeCodeAt(ctx, code, verifier, p.opts.SiteRedirect)
	cancel()
	if err != nil {
		if errors.Is(err, ErrRefreshTokenRevoked) {
			// %v, not %w: the revoked sentinel must NOT stay in the chain.
			err = fmt.Errorf("%w: %v", ErrCodeExchangeRejected, err)
		}
		if p.ctx.Err() == nil {
			// Same classification wrapper as the browser flow (Wait), so
			// app renders one "Spotify didn't accept the sign-in" sentence
			// for either source. A Close-aborted exchange is left bare:
			// the link is going away and nothing will render it.
			err = fmt.Errorf("%w: %w", ErrTokenExchange, err)
		}
		p.mu.Lock()
		p.failLocked(err)
		p.mu.Unlock()
		writePhonePage(w, phonePageExchangeFailed)
		return
	}

	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		writePhonePage(w, phonePageUsed)
		return
	}
	if err := p.m.install(tok); err != nil {
		p.failLocked(err)
		p.mu.Unlock()
		writePhonePage(w, phonePageExchangeFailed)
		return
	}
	p.mu.Unlock()

	// Page first, then the event: the consumer closes the link on
	// PhoneLinked, and Close's graceful Shutdown lets this response flush.
	writePhonePage(w, phonePageDone)
	log.Printf("auth: phone link: token installed from phone")
	p.mu.Lock()
	p.emitLocked(PhoneEvent{Kind: PhoneLinked})
	p.mu.Unlock()
}
