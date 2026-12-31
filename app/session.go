package app

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"aria.fm/internal/cache"
	"aria.fm/internal/librespot"
	"aria.fm/internal/webapi"
	"aria.fm/internal/work"
	"aria.fm/pkg/types"
	"aria.fm/provider/spotify/auth"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

// Session lifecycle: sign-in, sign-out, the async librespot session bring-up,
// the pre-flight account check, and the reconnect backoff schedule.

// signInPoll is how often SignIn asks the provider whether the listener has
// finished a consent.
const signInPoll = 250 * time.Millisecond

// SignIn runs the provider's sign-in through the host (plan D3), opening each
// consent page it hands out until the account is signed in, then starts the
// playback session in the background. Blocks on the browser handshake. Safe
// to call when already signed in; it replaces the grants. Spotify's two
// consents run one after the other (aria.fm-lf48.2).
func (a *App) SignIn() error {
	sessionLog.Info("SignIn invoked")
	if a.signIn == nil {
		return errors.New("no sign-in provider")
	}
	ctx, done := a.beginSignIn()
	defer done()
	if own, ok := a.auth.(clientIDSetter); ok {
		own.SetClientID(a.OwnClientID())
	}
	begin, err := a.signIn.BeginSignIn(a.ctx, &sdk.BeginSignInRequest{Method: sdk.AuthMethod_AUTH_METHOD_OAUTH_BROWSER})
	if err != nil {
		sessionLog.Warn("SignIn failed", "err", err)
		return err
	}
	if err := a.openConsent(begin.GetOpenUrl()); err != nil {
		return err
	}
	// The first consent's grant is what being signed in is read from, so it
	// says when the first of the two is done. Over a grant already held it
	// can't, and the steps stay at the first.
	step := !a.auth.IsSignedIn()
	a.emitEvent(SignInStepped{0})
poll:
	for {
		select {
		case <-ctx.Done():
			return a.signInStopped()
		case <-time.After(signInPoll):
		}
		resp, err := a.signIn.CompleteSignIn(a.ctx, &sdk.CompleteSignInRequest{
			FlowId: begin.GetFlowId(),
			Result: &sdk.CompleteSignInRequest_Poll{Poll: true},
		})
		if err != nil {
			sessionLog.Warn("SignIn failed", "err", err)
			var away interface{ NotRegistered() bool }
			var unpaid interface{ NeedsPremium() bool }
			switch {
			case errors.As(err, &away) && away.NotRegistered():
				err = ErrNotRegistered
			case errors.As(err, &unpaid) && unpaid.NeedsPremium():
				err = ErrNeedsPremium
			default:
				return err
			}
			// Its first grant is in, and good for nothing.
			if _, err := a.signIn.SignOut(a.ctx, &sdk.SignOutRequest{}); err != nil {
				sessionLog.Warn("turned-away sign-in: clearing its grant", "err", err)
			}
			return err
		}
		if resp.GetAccount() != nil {
			break poll
		}
		if step && a.auth.IsSignedIn() {
			step = false
			a.emitEvent(SignInStepped{1})
		}
		if next := resp.GetOpenUrl(); next != "" {
			// The browser goes on to it by itself unless its tab was closed.
			sessionLog.Info("SignIn: first consent done, opening the next")
			if err := a.openConsent(next); err != nil {
				return err
			}
		}
	}
	sessionLog.Info("SignIn succeeded")
	if a.librespot != nil {
		// Fresh sign-in resets reconnect bookkeeping so any in-flight
		// backoff from a previous session can't fire stale.
		a.resetReconnect()
		a.lockedEpisodes.Clear()
		work.Go(sessionLog, "startSessionAsync", a.startSessionAsync)
	}
	return nil
}

// openConsent opens a consent page in the background: xdg-open blocks until
// the browser exits on some Linux desktops. An empty URL means the host
// refused the page (not on the provider's declared domains), so the sign-in
// fails rather than waits.
func (a *App) openConsent(u string) error {
	if u == "" {
		return errors.New("sign-in: the provider's consent page was refused")
	}
	sessionLog.Info("SignIn: awaiting consent — if no browser opens, visit the url", "url", u)
	work.Go(sessionLog, "openConsent", func() {
		if err := a.openURL(u); err != nil {
			sessionLog.Warn("SignIn: open browser failed (open the url above manually)", "err", err)
		}
	})
	return nil
}

// startSessionAsync brings up the librespot session and hands start failures
// to the reconnect scheduler. Safe to call repeatedly: the FFI rejects
// re-entry with ErrAlreadyRunning, which is treated as connected.
//
// A stored credential is tried before the OAuth grant (aria.fm-xzbk.3)
// because it logs in without a consent screen. The grant covers the first
// launch and any credential that is missing or refused.
func (a *App) startSessionAsync() {
	a.setSessionState(SessionConnecting, 0, 0)
	a.seedAudioKeys()

	credentials := a.storedSessionCredentials()

	// Fetched only when used: a credential-only install may have no
	// librespot grant, and an unused refresh is a round-trip the user waits on.
	var token string
	if credentials == "" {
		var ok bool
		if token, ok = a.librespotGrantToken(); !ok {
			return
		}
	}

	// Pre-flight account gate (aria.fm-i31, aria.fm-089). A Free account
	// makes the FFI abort the whole process, so one must never reach either
	// start call. Cached per session; cleared on sign-out.
	a.mu.Lock()
	verified := a.accountVerified
	a.mu.Unlock()
	if !verified {
		if state, ok := a.preflightAccount(); !ok {
			// Terminal: explain and stop. No reconnect — neither state
			// recovers by retrying.
			a.resetReconnect()
			a.setSessionState(state, 0, 0)
			return
		}
		a.mu.Lock()
		a.accountVerified = true
		a.mu.Unlock()
	}

	// Before connecting: librespot reads autoplay only when it builds the
	// Session (aria.fm-bq4w). A nil settings store is supported (aria.fm-ymmw).
	a.applyAutoplay(a.autoplayPreference())
	if a.soloistWanted() && a.Soloist().Stage != SoloistFailed {
		a.hideEngine(true) // or it is listed until Soloist starts
	}

	if credentials != "" {
		switch a.startFromCredentials(credentials) {
		case credentialStartOK:
			return
		case credentialStartHandled:
			return
		case credentialStartFallback:
			// The credential is unusable (rejected, or the cdylib predates
			// the call); fall back to the grant rather than leave no device.
			var ok bool
			if token, ok = a.librespotGrantToken(); !ok {
				return
			}
		}
	}

	limit := a.audioCacheLimit()
	logSessionCap(limit)
	if err := a.librespot.StartWithToken(connectDeviceName(), token, a.cacheRoot,
		limit, a.normalisationPreference()); err != nil {
		sessionLog.Warn("startSession", "err", err)
		if errors.Is(err, librespot.ErrAlreadyRunning) {
			// A live session won't re-emit SESSION_CONNECTED, so reflect it
			// now instead of leaving the banner stuck at "connecting".
			a.setSessionState(SessionConnected, 0, 0)
			return
		}
		// Reconnect quietly — the banner shows the state.
		a.scheduleReconnect()
	}
}

// logSessionCap says which audio-cache cap a session is being started
// under: the cache-capacity rig's witness that a restart after Apply came
// up under the new cap, not just that settings.json changed
// (aria.fm-i24e.12). The rig greps aria.log for this line
// (liveproof.CapMarker).
func logSessionCap(limit uint64) {
	sessionLog.Info("startSession: audio cache cap", "bytes", limit)
}

// credentialStartOutcome says what the caller should do after a
// stored-credential start attempt.
type credentialStartOutcome int

const (
	// credentialStartOK: the FFI accepted the credential and the session is
	// coming up. Acceptance by the ACCESS POINT is still pending and arrives
	// as an event — see noteCredentialStartUnproven.
	credentialStartOK credentialStartOutcome = iota
	// credentialStartHandled: nothing more to do here (a session was already
	// running, or the failure has been handed to the reconnect scheduler).
	credentialStartHandled
	// credentialStartFallback: the credential is gone; get a token instead.
	credentialStartFallback
)

// startFromCredentials replays a stored credential. The blob is never logged,
// including in errors.
func (a *App) startFromCredentials(credentials string) credentialStartOutcome {
	limit := a.audioCacheLimit()
	logSessionCap(limit)
	err := a.librespot.StartWithCredentials(connectDeviceName(), credentials, a.cacheRoot,
		limit, a.normalisationPreference())
	switch {
	case err == nil:
		// Accepted locally. The Access Point has NOT weighed in yet: a
		// revoked credential returns OK here and is refused later, on the
		// event channel.
		a.noteCredentialStartUnproven(true)
		sessionLog.Info("startSession: using stored librespot credentials — no consent needed")
		return credentialStartOK

	case errors.Is(err, librespot.ErrAlreadyRunning):
		a.setSessionState(SessionConnected, 0, 0)
		return credentialStartHandled

	case errors.Is(err, librespot.ErrCredentialsUnsupported):
		// The cdylib is too old, not the credential: keep the blob.
		sessionLog.Info("startSession: this librespot-ffi cannot replay stored credentials — using the OAuth grant")
		return credentialStartFallback

	case errors.Is(err, librespot.ErrInvalidArgument):
		// Unparseable every time; keeping it leaves a dead secret in the
		// keyring and a permanent silent fallback.
		sessionLog.Warn("startSession: stored librespot credentials rejected as malformed")
		a.discardSessionCredentials("malformed")
		return credentialStartFallback

	default:
		sessionLog.Warn("startSession", "err", err)
		a.scheduleReconnect()
		return credentialStartHandled
	}
}

// librespotGrantToken returns an access token for the librespot grant,
// collecting the consent first if this install has never given it. The bool
// is false when the caller must simply stop: every such path has already set
// the lifecycle state, told the user, or scheduled a reconnect.
func (a *App) librespotGrantToken() (string, bool) {
	// Installs that signed in before the grant split have no librespot
	// grant. Collect it now, or the device silently never appears.
	// TODO(ux): the UI should own this prompt, not an unannounced tab.
	if !a.sessionAuth.IsSignedIn() {
		sessionLog.Info("startSession: no librespot grant yet — opening consent")
		if err := a.sessionAuth.SignIn(a.ctx); err != nil {
			sessionLog.Warn("startSession: librespot grant sign-in failed", "err", err)
			a.setSessionState(SessionIdle, 0, 0)
			a.emitEvent(SessionRevoked{"aria.fm needs one more Spotify permission to play audio — please sign in again."})
			return "", false
		}
	}

	// The librespot grant, NOT the Web API one: spclient 403s the latter.
	token, err := a.sessionAuth.GetAccessToken(a.ctx)
	if err != nil {
		if errors.Is(err, auth.ErrRefreshTokenRevoked) {
			// Retrying can't recover a dead refresh token; prompt a fresh
			// sign-in instead of looping.
			sessionLog.Warn("startSession: refresh token revoked — signing out for re-auth")
			_ = a.auth.SignOut()
			_ = a.sessionAuth.SignOut()
			a.resetReconnect()
			a.setSessionState(SessionIdle, 0, 0)
			a.emitEvent(SessionRevoked{"Your Spotify session expired — please sign in again."})
			return "", false
		}
		// Transient (postToken already retried). The ConnectionBanner shows
		// the reconnect, so no toast for a blip.
		sessionLog.Warn("startSession: get access token", "err", err)
		a.scheduleReconnect()
		return "", false
	}
	if token == "" {
		// Defense in depth behind the auth guards (aria.fm-9est): a blank
		// grant handed to spirc authenticates as nobody and the session
		// fails in a way that reads like a network blip.
		sessionLog.Warn("startSession: empty librespot access token")
		a.scheduleReconnect()
		return "", false
	}
	return token, true
}

// preflightAccount checks the account can use aria.fm before the engine
// starts. Returns (Connecting, true) to proceed, or a terminal state and
// false. Transient errors proceed: a flaky /v1/me shouldn't lock out a valid
// user, and a real 403 recurs on the next reconnect's check.
func (a *App) preflightAccount() (SessionLifecycle, bool) {
	me, err := a.currentUser()
	if err != nil {
		var apiErr *webapi.APIError
		if errors.As(err, &apiErr) && apiErr.Status == 403 {
			switch said := strings.ToLower(apiErr.Message); {
			case strings.Contains(said, "not registered"):
				sessionLog.Warn("preflight: account not registered for this Spotify app")
				return SessionNotRegistered, false
			case strings.Contains(said, "premium subscription required"):
				sessionLog.Warn("preflight: the owner of the Client ID has no Premium")
				return SessionOwnerNotPremium, false
			}
		}
		sessionLog.Warn("preflight: /v1/me check inconclusive, proceeding", "err", err)
		return SessionConnecting, true
	}
	a.cacheUserProfile(me)
	if me.Product == "" {
		sessionLog.Warn("preflight: the account's plan is unknown, proceeding")
		return SessionConnecting, true
	}
	if !strings.EqualFold(me.Product, "premium") {
		sessionLog.Warn("preflight: aria.fm requires premium", "product", me.Product)
		return SessionPremiumRequired, false
	}
	return SessionConnecting, true
}

// SignOut clears the persisted refresh token from the OS keyring. Sets the
// signingOut sentinel so the next EventPlaybackEnded (which fires when the
// librespot session winds down) doesn't kick a reconnect.
func (a *App) SignOut() error {
	a.mu.Lock()
	a.signingOut = true
	a.mu.Unlock()

	// Stop the live session so the next SignIn starts fresh; otherwise its
	// StartWithToken gets ErrAlreadyRunning and the banner sticks at
	// "connecting".
	a.forgetSoloist()
	if a.librespot != nil {
		if err := a.librespot.Stop(); err != nil {
			sessionLog.Warn("SignOut: librespot.Stop", "err", err)
		}
	}
	// Kept audio keys leave with the account (aria.fm-dpa4.9).
	a.clearAudioKeys()

	// An App built without a provider (tests, tools) signs out its grants
	// directly.
	var err error
	if a.signIn != nil {
		_, err = a.signIn.SignOut(a.ctx, &sdk.SignOutRequest{})
	} else {
		err = a.auth.SignOut()
		if serr := a.sessionAuth.SignOut(); serr != nil && err == nil {
			err = serr
		}
	}
	// The stored credential never expires; left behind, it is a working key
	// to the account after sign-out (aria.fm-xzbk.3).
	a.discardSessionCredentials("signed out")
	a.noteCredentialStartUnproven(false)
	a.resetReconnect()
	a.setSessionState(SessionIdle, 0, 0)
	a.mu.Lock()
	a.signingOut = false
	a.spotifyUserID = ""      // forget the cached ID so a different user signing in re-fetches
	a.accountVerified = false // re-run the pre-flight gate for the next account
	a.spotifyUserCountry = ""
	a.quotaUntil = time.Time{}
	a.mu.Unlock()
	if c, ok := a.api.(interface{ ForgetQuota() }); ok {
		c.ForgetQuota()
	}
	// Whoever signs in next is listening nowhere yet (aria.fm-0hrx.5).
	a.setElsewhere(nil)
	return err
}

// RetryConnect is the UI's escape hatch for the disconnected state.
// Resets backoff and re-runs startSessionAsync. No-op if not signed in or
// already connecting/connected.
func (a *App) RetryConnect() error {
	if !a.auth.IsSignedIn() {
		return errors.New("not signed in")
	}
	if a.librespot == nil {
		return errors.New("librespot unavailable")
	}
	a.mu.RLock()
	st := a.sessionState
	a.mu.RUnlock()
	if st == SessionConnecting || st == SessionConnected {
		return nil
	}
	a.resetReconnect()
	work.Go(sessionLog, "startSessionAsync", a.startSessionAsync)
	return nil
}

// IsSignedIn reports whether a refresh token is loaded. Cheap; safe to
// poll from the UI.
func (a *App) IsSignedIn() bool {
	return a.auth.IsSignedIn()
}

// hasLiveSession reports whether a librespot session is currently
// connecting or connected. Reconnecting/disconnected/idle don't count —
// the FFI side has already torn down spirc_task in those states.
func (a *App) hasLiveSession() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.sessionState == SessionConnecting || a.sessionState == SessionConnected
}

// requestSessionRestart arms the pending-apply sentinel and asks the
// FFI to stop the live Spirc. The session-ended event handler then
// transitions through fastRestart (skipping the reconnect backoff). If
// no session is live this is a no-op.
//
// It also snapshots what is playing so the new session resumes it, as a
// reconnect does.
//
// withClear=true additionally wipes the audio dir between Stop and the
// next Start.
func (a *App) requestSessionRestart(withClear bool) error {
	if a.librespot == nil {
		return nil
	}
	if !a.hasLiveSession() {
		// Nothing to restart; the new cap (or cleared cache) takes
		// effect on the next sign-in / RetryConnect.
		return nil
	}
	// Teardown needs the access point too: during an outage spirc_task never
	// completes and the restart silently does nothing (aria.fm-a8t). A
	// teardown already in flight is aria.fm-l4h5.
	if a.GetReachState().State == ReachLost {
		return errors.New("can't reach Spotify right now — the session can't be restarted until the connection is back")
	}
	a.mu.Lock()
	a.pendingApplyRestart = true
	if withClear {
		a.pendingClearAudio = true
	}
	// fastRestart skips scheduleReconnect, the other snapshot site, so take
	// it here or the restart stops playback (aria.fm-hk2b). Now, not when
	// the stop lands: by then EventPlayerStopped may have moved lastState.
	captured := a.captureResumeLocked()
	a.mu.Unlock()
	if err := a.librespot.Stop(); err != nil {
		sessionLog.Warn("requestSessionRestart: librespot.Stop", "err", err)
		a.mu.Lock()
		a.pendingApplyRestart = false
		a.pendingClearAudio = false
		// No restart is coming; an armed snapshot would hand a stale track
		// to the next unrelated reconnect.
		if captured {
			a.resumeOnReconnect = nil
		}
		a.mu.Unlock()
		return err
	}
	return nil
}

// captureResumeLocked records what is playing right now so the session that
// replaces this one can pick it up. Returns whether it set the snapshot. An
// existing one is never overwritten: it is closer to when playback stopped.
//
// Callers must hold a.mu.
func (a *App) captureResumeLocked() bool {
	// Soloist plays on whatever becomes of the engine's session
	// (aria.fm-hlxw.8).
	if a.resumeOnReconnect != nil || a.standIn() != nil {
		return false
	}
	// A play issued moments ago that never started is what the listener is
	// waiting for, and the poll can't know it: the session died loading it,
	// and the bar shows it paused (aria.fm-llxm.2). An older one isn't: the
	// paused bar has been in front of them since.
	if p := a.unplayed; p != nil {
		a.unplayed = nil
		if a.now().Sub(p.at) <= lostPlayWindow {
			opts := p.opts
			a.resumeOnReconnect = &resumeSnapshot{replay: &opts, wasPlaying: true}
			return true
		}
	}
	if a.lastState == nil || a.lastState.Item == nil {
		return false
	}
	a.resumeOnReconnect = &resumeSnapshot{
		trackURI:   a.lastState.Item.URI,
		positionMs: a.lastState.ProgressMs,
		wasPlaying: a.lastState.IsPlaying,
		context:    resumeContext(a.lastState),
	}
	return true
}

// GetSessionState returns a snapshot of the current session lifecycle.
// The UI uses this at startup to sync state — session:state events emitted
// during Startup would otherwise be lost before the listener attaches.
func (a *App) GetSessionState() SessionStatePayload {
	a.mu.RLock()
	st := a.sessionState
	attempt := a.reconnectAttempt
	a.mu.RUnlock()
	return SessionStatePayload{
		State:       st,
		Attempt:     attempt,
		MaxAttempts: len(reconnectBackoff),
	}
}

// resumeSnapshot is the playback to restore once a replacement session
// connects; see captureResumeLocked.
type resumeSnapshot struct {
	trackURI   string
	positionMs int
	wasPlaying bool
	context    *types.PlaybackContext
	// replay, when set, is a play the dropped session never started, sent
	// again as it was asked (aria.fm-llxm.2).
	replay *webapi.PlayOptions
}

// issuedPlay is a play request and when it went out.
type issuedPlay struct {
	opts webapi.PlayOptions
	at   time.Time
}

// notePlaybackStarted retires the pending play: it started, so from here a
// drop is the poll snapshot's business.
func (a *App) notePlaybackStarted() {
	a.mu.Lock()
	a.unplayed = nil
	a.mu.Unlock()
}

// lostPlayWindow is how long before a drop a play that hadn't started yet
// is still the one the listener is waiting for. The Mac case: clicked
// 17:42:09, session gone 17:42:10.
const lostPlayWindow = 20 * time.Second

// resumeContext is the list to resume what plays in. The service goes on
// naming an album as the context of the similar songs it adds after it, and
// a play that asks the album for one of those starts the album over, so such
// a song is resumed in its own album (aria.fm-hlxw.6). Playlists have the
// same trouble, but the state does not say what is on one; see resumeSong.
func resumeContext(st *types.PlaybackState) *types.PlaybackContext {
	pc := st.Context
	if pc == nil || pc.Type != "album" || st.Item == nil {
		return pc
	}
	if own := st.Item.Album.URI; own != "" && own != pc.URI {
		return &types.PlaybackContext{Type: "album", URI: own}
	}
	return pc
}

// resumeOptions builds the Play body that restarts a track after an
// interruption (session reconnect, frozen stop). With an offsettable
// context we restart IN context so next/previous keep walking the
// original list. Artist contexts reject offsets, so they and a nil context
// fall back to a single-track play.
func resumeOptions(trackURI string, positionMs int, pc *types.PlaybackContext) webapi.PlayOptions {
	if pc != nil && pc.URI != "" &&
		(pc.Type == "album" || pc.Type == "playlist" || pc.Type == "collection" || pc.Type == "show") {
		return webapi.PlayOptions{
			ContextURI: pc.URI,
			Offset:     &webapi.PlayOffset{URI: trackURI},
			PositionMs: positionMs,
		}
	}
	return webapi.PlayOptions{URIs: []string{trackURI}, PositionMs: positionMs}
}

// resumeAfterReconnect consumes a pending resumeSnapshot (if any) by
// re-issuing Play to Spotify with the saved track + position. Called
// from EventSessionConnected. Waits briefly for the device ID so the play
// targets this device instead of failing or prompting a transfer.
func (a *App) resumeAfterReconnect() {
	a.mu.Lock()
	snap := a.resumeOnReconnect
	a.resumeOnReconnect = nil
	a.mu.Unlock()
	if snap == nil || a.standIn() != nil || !snap.wasPlaying || (snap.trackURI == "" && snap.replay == nil) {
		return
	}
	if id := a.waitForDevice(3 * time.Second); id == "" {
		sessionLog.Info("resume after reconnect: no active device after 3s, skipping")
		return
	}
	opts := resumeOptions(snap.trackURI, snap.positionMs, snap.context)
	what := fmt.Sprintf("%s @ %dms", snap.trackURI, snap.positionMs)
	if snap.replay != nil {
		opts = *snap.replay
		what = fmt.Sprintf("the play the drop interrupted (context=%q uris=%d)", opts.ContextURI, len(opts.URIs))
	}
	opts.DeviceID = a.deviceID()
	// playWithRetry, not api.Play: the cached device id outlives
	// deregistration (aria.fm-siet), so a resume can target a device that
	// isn't registered yet, which playWithRecovery waits out. It also clears
	// playerStopped before the request (aria.fm-bq4w).
	play := a.resumeSong
	if snap.replay != nil {
		play = a.playWithRetry
	}
	if err := play(opts); err != nil {
		sessionLog.Warn("resume after reconnect", "err", err)
		return
	}
	sessionLog.Info("resume after reconnect", "did", what)
}

// === session lifecycle helpers ===

// setSessionState mutates sessionState and broadcasts session:state to
// the UI. attempt + nextRetryInMs are populated for reconnecting.
func (a *App) setSessionState(state SessionLifecycle, attempt int, nextRetryInMs int64) {
	a.mu.Lock()
	a.sessionState = state
	a.mu.Unlock()
	a.emitEvent(SessionChanged{SessionStatePayload{
		State:         state,
		Attempt:       attempt,
		MaxAttempts:   len(reconnectBackoff),
		NextRetryInMs: nextRetryInMs,
	}})
}

// fastRestart is the user-initiated counterpart to scheduleReconnect.
// Runs after a Preferences-driven librespot.Stop has flushed through
// EventPlaybackEnded. Optionally wipes + recreates the audio cache dir
// before re-establishing the Connect session. No backoff: the
// ConnectionBanner blinks through "connecting" → "ready" once.
func (a *App) fastRestart(clearAudio bool) {
	if clearAudio && a.cacheRoot != "" {
		audioDir := cache.AudioDir(a.cacheRoot)
		if err := os.RemoveAll(audioDir); err != nil {
			sessionLog.Warn("fastRestart: remove", "dir", audioDir, "err", err)
		}
		if _, err := cache.Resolve(); err != nil {
			sessionLog.Warn("fastRestart: recreate cache dirs", "err", err)
		}
		// Same clear as the live-session path, so "Clear cache" empties the
		// same things whether or not music was playing (aria.fm-5eld).
		a.clearNonAudioCaches()
	}
	if !a.auth.IsSignedIn() {
		// Sign-out raced the apply path. Settle into idle and let the
		// next sign-in pick up the new cap naturally.
		a.setSessionState(SessionIdle, 0, 0)
		return
	}
	a.resetReconnect()
	a.startSessionAsync()
}

// steadyAfter is how long a session has to last for the next drop to start
// the reconnect schedule over.
const steadyAfter = 30 * time.Second

// noteConnected stops a retry still waiting, and leaves it to how long this
// session lasts whether the schedule starts over (scheduleReconnect).
func (a *App) noteConnected() {
	a.mu.Lock()
	a.reconnectGen++
	a.connectedAt = a.now()
	a.mu.Unlock()
}

// resetReconnect bumps the reconnect generation (so any in-flight backoff
// goroutine no-ops) and clears the attempt counter.
func (a *App) resetReconnect() {
	a.mu.Lock()
	a.reconnectGen++
	a.reconnectAttempt = 0
	a.connectedAt = time.Time{}
	a.mu.Unlock()
}

// scheduleReconnect handles a session-drop signal. No-op if signing out or
// signed out. Otherwise transitions to reconnecting and arms a timer for
// the next backoff slot; falls through to disconnected once the schedule
// is exhausted.
func (a *App) scheduleReconnect() {
	if a.librespot == nil {
		return
	}
	a.mu.Lock()
	if a.signingOut || !a.auth.IsSignedIn() {
		a.mu.Unlock()
		return
	}
	// A session that ended as soon as it was up is one more failed attempt:
	// the service can take an account's sign-in and then refuse it, and
	// starting the schedule over each time would never stop (aria.fm-gwa7).
	// What was found out about the account may be why, so it is asked again.
	wasUp := !a.connectedAt.IsZero()
	if wasUp {
		if a.now().Sub(a.connectedAt) >= steadyAfter {
			a.reconnectAttempt = 0
		} else {
			a.accountVerified = false
		}
		a.connectedAt = time.Time{}
	}
	attempt := a.reconnectAttempt
	a.reconnectAttempt++
	gen := a.reconnectGen
	// The drop itself only: later retries in the same disconnect would
	// capture a stale position.
	if attempt == 0 || wasUp {
		a.captureResumeLocked()
	}
	a.mu.Unlock()

	delay, keepTrying := reconnectDelay(attempt)
	if !keepTrying {
		a.setSessionState(SessionDisconnected, attempt, 0)
		return
	}
	a.setSessionState(SessionReconnecting, attempt+1, delay.Milliseconds())
	sessionLog.Info("reconnect attempt", "n", attempt+1, "of", len(reconnectBackoff), "in", delay)

	work.Go(sessionLog, "reconnect attempt", func() {
		select {
		case <-a.ctx.Done():
			return
		case <-a.after(delay):
		}
		a.mu.RLock()
		stale := a.reconnectGen != gen || a.signingOut || !a.auth.IsSignedIn()
		a.mu.RUnlock()
		if stale {
			return
		}
		a.startSessionAsync()
	})
}
