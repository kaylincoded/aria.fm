package app

import (
	"context"
	"errors"
	"log"
	"net"
	"net/url"
	"strings"
	"time"

	"aria.fm/internal/auth"
	"aria.fm/internal/webapi"

	"github.com/pkg/browser"
)

// === Sign-in stage: one snapshot, derived phase (aria.fm-xzbk) ===
//
// The signed-out stage renders from exactly one value, SignInState, carried
// by every auth:state event and returned by GetSignInState. The three delta
// events the brief sketched (auth:step, auth:url, auth:phone-linked) were
// rejected: wshub drops frames for a slow client and a reconnect replays
// nothing, so a UI assembled from deltas can land in a state the backend
// never held. A snapshot cannot. The frontend keeps the newest (epoch, seq)
// and renders from it alone; every emission is complete.
//
// The phase is never stored. It is derived inside snapshotLocked from the
// authoritative inputs (both grants' IsSignedIn, the live attempt, the
// pre-flight result), so it cannot drift from them.

// SignInPhase is where the sign-in stands. Derived, never stored.
type SignInPhase string

const (
	SignInIdle    SignInPhase = "idle"    // no attempt live; grants say what is held
	SignInStep1   SignInPhase = "step-1"  // attempt waiting on the Web API consent (library)
	SignInStep2   SignInPhase = "step-2"  // attempt waiting on the playback consent (librespot)
	SignInBlocked SignInPhase = "blocked" // grant 1 held, account cannot use aria (Free / not allowlisted)
	SignInDone    SignInPhase = "done"    // both grants held, account ok — the stage unfolds
)

// SignInGrants reports which of the two refresh tokens is held.
type SignInGrants struct {
	WebAPI bool `json:"web_api"` // a.auth.IsSignedIn()
	// Session is a.sessionAuth.IsSignedIn() today. Phase 3 (aria.fm-xzbk.3)
	// widens it to "any reusable session credential" without renaming.
	Session bool `json:"session"`
}

// SignInAttemptInfo describes the live browser attempt.
type SignInAttemptInfo struct {
	URL         string `json:"url"`    // authorize URL for Copy link; "" until the listener is bound
	Source      string `json:"source"` // "browser"
	StartedAtMs int64  `json:"started_at_ms"`
}

// PhoneLinkStatus is the phone door's state.
type PhoneLinkStatus string

const (
	PhoneStatusOff         PhoneLinkStatus = "off"         // not started, or closed because grant 1 landed
	PhoneStatusUnavailable PhoneLinkStatus = "unavailable" // no private IPv4 / bind failed; door hidden
	PhoneStatusWaiting     PhoneLinkStatus = "waiting"     // QR live
	PhoneStatusScanned     PhoneLinkStatus = "scanned"     // /link hit, waiting for /callback
	PhoneStatusLinked      PhoneLinkStatus = "linked"      // grant 1 installed from the phone
	PhoneStatusUnreachable PhoneLinkStatus = "unreachable" // scanned, no /callback within the reach timeout
)

// Phone-door reasons for PhoneStatusUnavailable.
const (
	phoneReasonNoLAN      = "no-lan"
	phoneReasonBindFailed = "bind-failed"
)

// PhoneLinkState is the phone door (aria.fm-xzbk.2). Orthogonal to the
// phase: phase 3 adds a `discovery` field beside `status`, so both a live
// QR and mDNS advertising can be expressed at once.
type PhoneLinkState struct {
	Status      PhoneLinkStatus `json:"status"`
	LinkURL     string          `json:"link_url,omitempty"`      // http://<ip>:<port>/link/<nonce>
	ExpiresAtMs int64           `json:"expires_at_ms,omitempty"` // when the QR redraws; display only
	Reason      string          `json:"reason,omitempty"`        // unavailable: "no-lan" | "bind-failed"
}

// SignInAccount is what the pre-flight /v1/me answered.
type SignInAccount struct {
	DisplayName string `json:"display_name"`      // "" until /v1/me answers
	Product     string `json:"product"`           // "premium" | "free" | "open" | ""
	Blocked     string `json:"blocked,omitempty"` // "" | "premium-required" | "not-registered"
}

// SignInErrorCode classifies a failed attempt for the frontend.
type SignInErrorCode string

const (
	SignInErrDenied   SignInErrorCode = "denied"              // Spotify ?error=
	SignInErrExchange SignInErrorCode = "token_exchange"      // token endpoint refused / unreachable
	SignInErrKeyring  SignInErrorCode = "keyring_unavailable" // auth.ErrKeyringUnavailable on persist
	SignInErrListener SignInErrorCode = "listener"            // bind failed or callback server died
	SignInErrInternal SignInErrorCode = "internal"
)

// SignInError is the inline error under the stage's CTA. Cleared when the
// next attempt starts.
type SignInError struct {
	Code    SignInErrorCode `json:"code"`
	Step    int             `json:"step"`    // 1 | 2; 0 for phone-side failures
	Source  string          `json:"source"`  // "browser" | "phone"
	Message string          `json:"message"` // user-facing sentence in the app's register
}

// SignInState is the whole truth about sign-in at one instant: the payload
// of every auth:state event and the return value of GetSignInState,
// StartPhoneLink and RotatePhoneLink. The frontend keeps the newest one
// (epoch, seq) and renders from it alone. Mirrored by hand in
// frontend/src/types/ui.ts.
type SignInState struct {
	// Epoch is the process start in unix ms. Seq alone was rejected: a
	// restarted sidecar starts at 0 and the frontend would drop every
	// snapshot from the new process as stale.
	Epoch   int64              `json:"epoch"`
	Seq     uint64             `json:"seq"`
	Phase   SignInPhase        `json:"phase"`
	Grants  SignInGrants       `json:"grants"`
	Attempt *SignInAttemptInfo `json:"attempt,omitempty"` // non-nil iff phase is step-1|step-2
	Phone   PhoneLinkState     `json:"phone"`
	Account *SignInAccount     `json:"account,omitempty"` // non-nil once pre-flight has run
	Error   *SignInError       `json:"error,omitempty"`   // cleared when the next attempt starts
}

// Sentinels returned over /api.
var (
	// ErrPhoneLinkNotRunning is RotatePhoneLink with no live link.
	ErrPhoneLinkNotRunning = errors.New("app: phone link not running")
	// ErrURLNotAllowed is OpenURL outside the https://aria.fm/ allowlist.
	ErrURLNotAllowed = errors.New("app: url not allowed")
	// errAuthUnavailable is SignIn on an App built without auth managers
	// (headless tests, or a wiring bug). Never reachable from aria-server.
	errAuthUnavailable = errors.New("app: auth unavailable")
)

// cancelJoinTimeout bounds how long CancelSignIn, SignOut and Shutdown wait
// for the attempt goroutine after cancelling its context. The goroutine
// normally returns within a few ms (the listener closes synchronously in
// auth.SignInAttempt.Wait); the bound only keeps a wedged exchange from
// hanging an RPC.
const cancelJoinTimeout = 5 * time.Second

// openURLAllowPrefix is the only destination OpenURL will hand to the
// system browser. The Electron preload exposes no openExternal, and a plain
// <a> inside the app would navigate the window away, so the stage's
// footer link goes through here (aria.fm-xzbk).
const openURLAllowPrefix = "https://aria.fm/"

// openURL launches the system browser. A package variable so tests can
// count launches without a browser on the test host (aria.fm-xzbk).
var openURL = browser.OpenURL

// --- test seams (aria.fm-xzbk) ---
//
// The two auth managers are held behind small interfaces so the sign-in
// machine can be driven by fakes whose Wait blocks on a channel. The
// alternative — a real Manager against an httptest token endpoint — cannot
// be constructed from outside package auth without exporting test hooks on
// auth.Config, which was rejected.

// grantManager is the slice of *auth.Manager the sign-in machine uses.
type grantManager interface {
	IsSignedIn() bool
	BeginSignIn(ctx context.Context) (signInAttempt, error)
	SignOut() error
	GetAccessToken(ctx context.Context) (string, error)
	StartPhoneLink(ctx context.Context, opts auth.PhoneLinkOptions) (phoneLink, error)
}

// signInAttempt is one bound-and-waiting browser authorization.
type signInAttempt interface {
	AuthorizeURL() string
	Wait(ctx context.Context) error
}

// phoneLink is one live LAN listener for the phone door.
type phoneLink interface {
	LinkURL() string
	ExpiresAt() time.Time
	Rotate()
	Events() <-chan auth.PhoneEvent
	Close() error
}

// authGrant adapts *auth.Manager to grantManager. Two methods wrap the
// concrete return types; everything else is promoted. A nil *PhoneLink or
// *SignInAttempt is returned as a nil interface, never as a typed nil.
type authGrant struct{ *auth.Manager }

func (g authGrant) BeginSignIn(ctx context.Context) (signInAttempt, error) {
	att, err := g.Manager.BeginSignIn(ctx)
	if err != nil {
		return nil, err
	}
	return att, nil
}

func (g authGrant) StartPhoneLink(ctx context.Context, opts auth.PhoneLinkOptions) (phoneLink, error) {
	pl, err := g.Manager.StartPhoneLink(ctx, opts)
	if err != nil {
		return nil, err
	}
	return pl, nil
}

// signInRun is one live attempt. gen is compared against a.signInGen so a
// goroutine whose attempt was superseded (phone won, SignOut, Cancel) can
// tell and exit silently — the reconnectGen idiom.
type signInRun struct {
	gen       uint64
	step      int // 1 | 2
	url       string
	startedAt time.Time
	cancel    context.CancelFunc
	done      chan struct{} // closed when runSignIn returns
}

// SignIn starts the interactive sign-in and returns immediately. It publishes
// the step snapshot (attempt.url == "" until the listener binds), then a
// goroutine binds, publishes the URL, opens the browser and waits. Every
// failure — including a busy port 8888/5588 — is asynchronous and lands in
// SignInState.Error, so the stage shows it inline. No-op (nil) while an
// attempt is live or phase is done/blocked.
func (a *App) SignIn() error {
	if a.auth == nil || a.sessionAuth == nil {
		return errAuthUnavailable
	}
	a.signInMu.Lock()
	if a.attempt != nil {
		a.signInMu.Unlock()
		return nil
	}
	snap := a.snapshotLocked()
	if snap.Phase == SignInDone || snap.Phase == SignInBlocked {
		a.signInMu.Unlock()
		return nil
	}
	a.signInErr = nil
	step := 1
	if snap.Grants.WebAPI {
		step = 2
	}
	run, ctx := a.startAttemptLocked(step)
	a.signInMu.Unlock()

	log.Printf("aria: SignIn: starting at step %d", step)
	a.publishSignIn()
	go a.runSignIn(run, ctx)
	return nil
}

// CancelSignIn cancels the live attempt's context (the loopback listener
// closes synchronously inside auth.SignInAttempt.Wait), joins the goroutine
// for up to cancelJoinTimeout, and publishes. Cancel is not an error: Error
// stays nil and installed grants stay. Nil when idle.
func (a *App) CancelSignIn() error {
	a.signInMu.Lock()
	live := a.attempt != nil
	a.signInMu.Unlock()
	if !live {
		return nil
	}
	a.cancelAttemptAndJoin()
	a.publishSignIn()
	return nil
}

// GetSignInState is the mount-time snapshot for auth:state, exactly as
// GetSessionState is for session:state: the ws hub has no replay.
func (a *App) GetSignInState() SignInState {
	a.signInMu.Lock()
	defer a.signInMu.Unlock()
	return a.snapshotLocked()
}

// OpenURL opens rawURL in the system browser. Allowlist: prefix "https://aria.fm/".
// The Electron preload exposes no openExternal, and a plain <a> would navigate the app window away.
func (a *App) OpenURL(rawURL string) error {
	if !strings.HasPrefix(rawURL, openURLAllowPrefix) {
		return ErrURLNotAllowed
	}
	// Belt and braces over the prefix: a parse failure or a host that is
	// not literally aria.fm (userinfo tricks, backslashes) is refused too.
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host != "aria.fm" || u.User != nil {
		return ErrURLNotAllowed
	}
	return openURL(rawURL)
}

// --- internals ---

// snapshotLocked derives the SignInState from the authoritative inputs.
// Requires signInMu. Nil managers (headless tests) read as "not held".
//
// Order matters: a live attempt outranks everything; blocked outranks done
// so a boot-path pre-flight on a Free account folds the stage back in even
// though both grants are held.
func (a *App) snapshotLocked() SignInState {
	web := a.auth != nil && a.auth.IsSignedIn()
	sess := a.sessionAuth != nil && a.sessionAuth.IsSignedIn()
	s := SignInState{
		Epoch:  a.signInEpoch,
		Seq:    a.signInSeq,
		Grants: SignInGrants{WebAPI: web, Session: sess},
		Phone:  a.phoneState,
	}
	if s.Phone.Status == "" {
		s.Phone.Status = PhoneStatusOff
	}
	if a.account != nil {
		acct := *a.account
		s.Account = &acct
	}
	if a.signInErr != nil {
		e := *a.signInErr
		s.Error = &e
	}
	switch {
	case a.attempt != nil:
		s.Phase = SignInStep1
		if a.attempt.step == 2 {
			s.Phase = SignInStep2
		}
		s.Attempt = &SignInAttemptInfo{
			URL:         a.attempt.url,
			Source:      "browser",
			StartedAtMs: a.attempt.startedAt.UnixMilli(),
		}
	case web && a.account != nil && a.account.Blocked != "":
		s.Phase = SignInBlocked
	case web && sess:
		s.Phase = SignInDone
	default:
		s.Phase = SignInIdle
	}
	return s
}

// publishSignIn bumps seq, snapshots under signInMu and emits auth:state
// with the lock released — the setSessionState convention. Two goroutines
// may therefore emit out of seq order; the frontend's (epoch, seq) guard
// drops the stale one and GetSignInState always returns the newest.
// Returns the snapshot it emitted so RPCs can hand back the same frame.
func (a *App) publishSignIn() SignInState {
	a.signInMu.Lock()
	a.signInSeq++
	snap := a.snapshotLocked()
	a.signInMu.Unlock()
	a.emitEvent("auth:state", snap)
	return snap
}

// startAttemptLocked installs a new live attempt at step and returns it with
// the context runSignIn must use. Requires signInMu.
func (a *App) startAttemptLocked(step int) (*signInRun, context.Context) {
	a.signInGen++
	ctx, cancel := context.WithCancel(a.ctx)
	run := &signInRun{
		gen:       a.signInGen,
		step:      step,
		startedAt: time.Now(),
		cancel:    cancel,
		done:      make(chan struct{}),
	}
	a.attempt = run
	return run, ctx
}

// ownsLocked reports whether run is still the live attempt. Requires
// signInMu. False once Cancel/SignOut cleared it or the phone superseded it.
func (a *App) ownsLocked(run *signInRun) bool {
	return a.attempt == run && run.gen == a.signInGen
}

// stale is ownsLocked with its own lock, for the goroutine's checkpoints.
func (a *App) stale(run *signInRun) bool {
	a.signInMu.Lock()
	defer a.signInMu.Unlock()
	return !a.ownsLocked(run)
}

// runSignIn drives one attempt to completion: step 1 (Web API grant) then
// step 2 (librespot grant), or step 2 alone when grant 1 is already held.
// One goroutine per attempt; every exit path either publishes a terminal
// snapshot or, when the attempt was superseded, exits silently because the
// superseder already published.
//
// An attempt that has been begun MUST be waited on — Wait owns the loopback
// listener and closes it on every path — so a stale check never skips a
// Wait, only what happens after it.
func (a *App) runSignIn(run *signInRun, ctx context.Context) {
	defer close(run.done)

	if run.step == 1 {
		att, err := a.auth.BeginSignIn(ctx)
		if err != nil {
			a.finishAttempt(run, err, 1)
			return
		}
		a.announceURL(run, att.AuthorizeURL())
		err = att.Wait(ctx)
		if a.stale(run) {
			return
		}
		if err != nil {
			a.finishAttempt(run, err, 1)
			return
		}
		// Grant 1 installed by the browser. The phone listener has no job
		// left (its whole purpose was grant 1), so it goes now — a dead QR
		// on screen would invite a scan that can only fail.
		log.Printf("aria: SignIn: web api grant installed (browser)")
		a.signInMu.Lock()
		if !a.ownsLocked(run) {
			// Superseded between Wait and here (Cancel, SignOut, a phone win
			// racing the browser): leave the phone door and the next snapshot
			// to the successor.
			a.signInMu.Unlock()
			return
		}
		pl := a.closePhoneLocked()
		run.step = 2
		run.url = ""
		a.signInMu.Unlock()
		if pl != nil {
			_ = pl.Close()
		}
		a.publishSignIn()
	}

	// Step 2. Pre-flight first, right after grant 1 (rejected: only in
	// startSessionAsync) — a Free account must not be asked for a second
	// consent it can never use, and the stage needs the display name.
	a.signInMu.Lock()
	owned := a.ownsLocked(run)
	needPreflight := owned && a.account == nil
	a.signInMu.Unlock()
	if !owned {
		return
	}
	if needPreflight {
		blocked := a.preflightForSignIn(ctx)
		if a.stale(run) {
			return
		}
		if blocked != "" {
			a.signInMu.Lock()
			if a.ownsLocked(run) {
				a.attempt = nil
			}
			a.signInMu.Unlock()
			a.publishSignIn()
			return
		}
	}

	att2, err := a.sessionAuth.BeginSignIn(ctx)
	if err != nil {
		a.finishAttempt(run, err, 2)
		return
	}
	a.announceURL(run, att2.AuthorizeURL())
	err = att2.Wait(ctx)
	if a.stale(run) {
		return
	}
	if err != nil {
		a.finishAttempt(run, err, 2)
		return
	}
	log.Printf("aria: SignIn: librespot grant installed (browser)")
	a.signInMu.Lock()
	if a.ownsLocked(run) {
		a.attempt = nil
	}
	a.signInMu.Unlock()
	a.publishSignIn()
	if a.librespot != nil {
		// Fresh sign-in resets reconnect bookkeeping so any in-flight
		// backoff from a previous session can't fire stale.
		a.resetReconnect()
		go a.startSessionAsync()
	}
}

// announceURL records the attempt's authorize URL (Copy link enables),
// publishes, and opens the browser in the background. browser.OpenURL
// shells out to xdg-open, which on some desktops blocks until the browser
// exits; waiting on it here would stall Wait and the redirect would hit a
// bound-but-unserved socket.
func (a *App) announceURL(run *signInRun, authURL string) {
	a.signInMu.Lock()
	owned := a.ownsLocked(run)
	if owned {
		run.url = authURL
	}
	a.signInMu.Unlock()
	if !owned {
		return
	}
	a.publishSignIn()
	log.Printf("aria: SignIn: awaiting browser — if no tab opens, visit:\n%s", authURL)
	// Read the seam synchronously; the goroutine must not observe a later
	// reassignment (tests swap it back when they finish).
	open := openURL
	go func() {
		if err := open(authURL); err != nil {
			log.Printf("aria: SignIn: open browser failed (use Copy link): %v", err)
		}
	}()
}

// finishAttempt ends run with err: clears the attempt, records the mapped
// error (a cancel maps to nothing and leaves Error nil) and publishes.
func (a *App) finishAttempt(run *signInRun, err error, step int) {
	if err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("aria: SignIn: step %d failed: %v", step, err)
	}
	a.signInMu.Lock()
	if a.ownsLocked(run) {
		a.attempt = nil
		if e := mapSignInError(err, step, "browser"); e != nil {
			a.signInErr = e
		}
	}
	a.signInMu.Unlock()
	// rollback takes signInMu itself, so it runs outside the lock above
	// (aria.fm-xzbk.2).
	a.rollbackInMemoryGrant(step, err)
	a.publishSignIn()
}

// rollbackInMemoryGrant unwinds a grant that the failing attempt could not
// persist. When the OS keyring is unavailable the grant still lands in the
// manager's memory — and the snapshot would then claim it (grants.web_api or
// grants.session true) right below a "can't store your sign-in" error, a
// contradiction the frontend has no honest rendering for. The grant is
// useless anyway: it evaporates at shutdown, and the phone door exists only
// to produce grant 1, so step 1 closes it and both branches sign the affected
// manager out (aria.fm-xzbk.2).
func (a *App) rollbackInMemoryGrant(step int, err error) {
	if !errors.Is(err, auth.ErrKeyringUnavailable) {
		return
	}
	if step == 2 {
		// Step 2 produced the session grant; the phone door is already gone
		// (it closed when step 2 began).
		if a.sessionAuth != nil {
			_ = a.sessionAuth.SignOut()
		}
		return
	}
	// Step 1, or a pre-step-1 phone failure (step 0): the web grant.
	a.signInMu.Lock()
	pl := a.closePhoneLocked()
	a.signInMu.Unlock()
	if pl != nil {
		_ = pl.Close()
	}
	if a.auth != nil {
		_ = a.auth.SignOut()
	}
}

// cancelAttemptAndJoin cancels the live attempt (if any), bumps the
// generation so its goroutine exits silently, and waits for that goroutine
// for up to cancelJoinTimeout. Joining, not just cancelling, is what makes
// SignOut safe: a Wait that had already exchanged the code could otherwise
// install a token after the keyring was cleared (rejected: trusting
// auth.authGen, which protects refreshes, not a late install).
func (a *App) cancelAttemptAndJoin() {
	a.signInMu.Lock()
	run := a.attempt
	if run == nil {
		a.signInMu.Unlock()
		return
	}
	a.attempt = nil
	a.signInGen++
	run.cancel()
	a.signInMu.Unlock()

	select {
	case <-run.done:
	case <-time.After(cancelJoinTimeout):
		log.Printf("aria: SignIn: attempt goroutine did not exit within %s after cancel", cancelJoinTimeout)
	}
}

// preflightForSignIn runs the account pre-flight and records the result
// into a.account for the stage, alongside the existing session-side
// bookkeeping: accountVerified on success, the terminal session:state on a
// block. Returns "" or the block reason ("premium-required" |
// "not-registered"). Shared by runSignIn (right after grant 1) and
// startSessionAsync (boot path) so both publish the same account.
//
// ctx is the caller's own context (an active attempt's, or the app's), so a
// cancelled attempt aborts the /v1/me lookup instead of sailing to a free
// lunch on a.ctx — and a cancelled ctx never writes a.account, which would
// otherwise shadow the successor's gate (aria.fm-xzbk.2).
func (a *App) preflightForSignIn(ctx context.Context) (blocked string) {
	if ctx.Err() != nil {
		return ""
	}
	me, state, ok := a.preflightAccount(ctx)
	acct := &SignInAccount{}
	if me != nil {
		acct.DisplayName = me.DisplayName
		acct.Product = me.Product
	}
	if ok {
		a.mu.Lock()
		a.accountVerified = true
		a.mu.Unlock()
	} else {
		blocked = string(state)
		acct.Blocked = blocked
		// Terminal: explain and stop. No reconnect — neither state
		// recovers by retrying.
		a.resetReconnect()
		a.setSessionState(state, 0, 0)
	}
	// The lookup above also aborts on ctx — then ok=true (the inconclusive
	// branch "proceeds") and blocked is "", which is fine only because this
	// guard stops the stale account from being recorded at all.
	if ctx.Err() != nil {
		return ""
	}
	a.signInMu.Lock()
	a.account = acct
	a.signInMu.Unlock()
	return blocked
}

// mapSignInError turns an attempt's error into the inline SignInError, or
// nil for a cancellation (not an error). Classification is errors.Is on the
// exported auth sentinels only — matching rendered text was rejected
// because a reworded log line would silently downgrade a "denied" into
// "internal". The code and port are the only text lifted out, and only
// to decorate the sentence.
func mapSignInError(err error, step int, source string) *SignInError {
	if err == nil || errors.Is(err, context.Canceled) {
		return nil
	}
	e := &SignInError{Step: step, Source: source}
	switch {
	case errors.Is(err, auth.ErrConsentDenied):
		e.Code = SignInErrDenied
		e.Message = "Spotify didn't grant access."
		if code := consentErrorCode(err); code != "" && code != "access_denied" {
			e.Message = "Spotify didn't grant access (" + code + ")."
		}
	case errors.Is(err, auth.ErrStateMismatch), errors.Is(err, auth.ErrMissingCode):
		e.Code = SignInErrInternal
		e.Message = "The sign-in reply didn't match this request. Try again."
	case errors.Is(err, auth.ErrKeyringUnavailable):
		e.Code = SignInErrKeyring
		e.Message = "aria.fm can't store your sign-in: no keyring is available in this session."
	case errors.Is(err, auth.ErrCodeExchangeRejected),
		errors.Is(err, auth.ErrRefreshTokenRevoked),
		errors.Is(err, auth.ErrTokenExchange):
		e.Code = SignInErrExchange
		e.Message = "Spotify didn't accept the sign-in. Try again."
	case errors.Is(err, auth.ErrBind):
		e.Code = SignInErrListener
		e.Message = "Couldn't open the sign-in listener on this computer."
		if port := bindErrorPort(err); port != "" {
			e.Message = "Couldn't open the sign-in listener on this computer (port " + port + " is busy)."
		}
	case errors.Is(err, auth.ErrCallbackExited):
		e.Code = SignInErrListener
		e.Message = "The sign-in listener stopped before Spotify answered. Try again."
	default:
		e.Code = SignInErrInternal
		e.Message = "Couldn't finish signing in."
	}
	return e
}

// consentErrorCode lifts Spotify's error code out of a wrapped
// ErrConsentDenied ("auth: spotify denied: <code>"). "" when absent.
func consentErrorCode(err error) string {
	prefix := auth.ErrConsentDenied.Error() + ": "
	msg := err.Error()
	i := strings.Index(msg, prefix)
	if i < 0 {
		return ""
	}
	code := msg[i+len(prefix):]
	if j := strings.IndexAny(code, " :"); j >= 0 {
		code = code[:j]
	}
	return code
}

// bindErrorPort lifts the port out of a wrapped ErrBind
// ("auth: bind <host>:<port>: <cause>"). "" when it cannot be read.
func bindErrorPort(err error) string {
	prefix := auth.ErrBind.Error() + " "
	msg := err.Error()
	i := strings.Index(msg, prefix)
	if i < 0 {
		return ""
	}
	rest := msg[i+len(prefix):]
	if j := strings.Index(rest, ": "); j >= 0 {
		rest = rest[:j]
	}
	_, port, err := net.SplitHostPort(rest)
	if err != nil {
		return ""
	}
	return port
}

// currentUser is the /v1/me lookup the pre-flight uses. A field on App
// (set from a.api in New) so app tests can script Free / not-registered /
// premium answers without an HTTP client (aria.fm-xzbk).
type currentUserFunc func(ctx context.Context) (*webapi.CurrentUser, error)
