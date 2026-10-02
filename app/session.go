package app

import (
	"errors"
	"log"
	"os"
	"strings"
	"time"

	"aria.fm/internal/cache"
	"aria.fm/internal/librespot"
	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
	"aria.fm/provider/spotify/auth"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

// Session lifecycle: sign-in, sign-out, the async librespot session bring-up,
// the pre-flight account check, and the reconnect backoff schedule.
//
// The reconnect schedule is clock-injected (aria.fm-ymmw) and asserted by
// reconnect_test.go / reconnect_lifecycle_test.go; those tests already point
// at this code, they just had to reach into app.go to find it.
//
// Split out of app.go by aria.fm-q2w8. Moved verbatim.

// signInPoll is how often SignIn asks the provider whether the listener has
// finished a consent.
const signInPoll = 250 * time.Millisecond

// SignIn runs the provider's sign-in through the host (plan D3): it opens
// each consent page the provider hands out — the first from BeginSignIn, any
// further one from a poll — and polls until the account is signed in. Blocks
// on the browser handshake; the frontend awaits the returned promise. Safe
// to call when already signed in (replaces the grants). On success, kicks
// off the librespot playback session in the background so Aria becomes the
// active Connect device without any further user gesture.
//
// Spotify needs two consents, one per grant, one after the other; the
// provider runs them in that order (aria.fm-lf48.2).
func (a *App) SignIn() error {
	log.Printf("aria: SignIn invoked from frontend")
	if a.signIn == nil {
		return errors.New("no sign-in provider")
	}
	begin, err := a.signIn.BeginSignIn(a.ctx, &sdk.BeginSignInRequest{Method: sdk.AuthMethod_AUTH_METHOD_OAUTH_BROWSER})
	if err != nil {
		log.Printf("aria: SignIn failed: %v", err)
		return err
	}
	if err := a.openConsent(begin.GetOpenUrl()); err != nil {
		return err
	}
poll:
	for {
		select {
		case <-a.ctx.Done():
			return a.ctx.Err()
		case <-time.After(signInPoll):
		}
		resp, err := a.signIn.CompleteSignIn(a.ctx, &sdk.CompleteSignInRequest{
			FlowId: begin.GetFlowId(),
			Result: &sdk.CompleteSignInRequest_Poll{Poll: true},
		})
		if err != nil {
			log.Printf("aria: SignIn failed: %v", err)
			return err
		}
		if resp.GetAccount() != nil {
			break poll
		}
		if next := resp.GetOpenUrl(); next != "" {
			log.Printf("aria: SignIn: first consent done, opening the next")
			if err := a.openConsent(next); err != nil {
				return err
			}
		}
	}
	log.Printf("aria: SignIn succeeded")
	if a.librespot != nil {
		// Fresh sign-in resets reconnect bookkeeping so any in-flight
		// backoff from a previous session can't fire stale.
		a.resetReconnect()
		go a.startSessionAsync()
	}
	return nil
}

// openConsent opens a consent page in the system browser, in the
// background: browser.OpenURL shells out to xdg-open, which on some Linux
// desktops blocks until the browser exits. The URL is logged so the user
// can open it by hand if the launch fails. An empty URL means the host
// cleared the page (it wasn't on the provider's declared domains), which is
// a failed sign-in, not one to wait on.
func (a *App) openConsent(u string) error {
	if u == "" {
		return errors.New("sign-in: the provider's consent page was refused")
	}
	log.Printf("aria: SignIn: awaiting consent — if no browser opens, visit:\n%s", u)
	go func() {
		if err := a.openURL(u); err != nil {
			log.Printf("aria: SignIn: open browser failed (open the URL above manually): %v", err)
		}
	}()
	return nil
}

// startSessionAsync brings up the controller-mode librespot session and
// drives the session lifecycle: transitions to connecting before calling into
// the FFI; on a start error (auth refresh failure, FFI already-running, etc.)
// hands off to the reconnect scheduler. Safe to call multiple times — the
// Rust side rejects re-entry with LRS_ERR_ALREADY_RUNNING which we treat as
// benign.
//
// Two ways in, tried in this order (aria.fm-xzbk.3):
//
//	stored credential  kept from an earlier session; logs in by itself, so
//	                   the second consent screen and the token refresh behind
//	                   it are both skipped. This is the path from the second
//	                   launch onwards.
//	OAuth grant        librespot's own client-id, minted through a browser
//	                   consent. The first launch, and the fallback whenever a
//	                   credential is missing, unusable, or refused.
//
// The order is not a preference between equals: replaying a credential asks
// the user for nothing, and asking again for something already granted is the
// defect this exists to remove.
func (a *App) startSessionAsync() {
	a.setSessionState(SessionConnecting, 0, 0)

	credentials := a.storedSessionCredentials()

	// The token is only fetched when it will actually be used. On a machine
	// signed in by credential alone the librespot grant may not exist at
	// all, and a refresh nothing consumes is a round-trip the user waits on.
	var token string
	if credentials == "" {
		var ok bool
		if token, ok = a.librespotGrantToken(); !ok {
			return
		}
	}

	// Pre-flight account gate (aria.fm-i31, aria.fm-089). Runs before
	// librespot because a Free account makes the FFI abort the whole
	// process — an uncatchable crash — so a free account must never reach
	// either start call. /v1/me needs only the WEB API token and returns
	// both the block signals: a 403 "not registered" (unallowlisted dev-app
	// user) and the `product` field (free vs premium). Cached per session
	// so reconnects skip the round-trip; cleared on sign-out.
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

	// Seed the autoplay preference before connecting: librespot reads it
	// when it builds the Session, so setting it afterwards would not take
	// until the session after this one (aria.fm-bq4w).
	//
	// Nil-guarded like every other settings read in this file. A nil store is
	// a supported state — cmd/aria-server logs "preferences will not persist"
	// and carries on — and this call site was the one that would have
	// panicked on that machine, on the first reconnect. Found by driving the
	// reconnect lifecycle from a test (aria.fm-ymmw).
	a.applyAutoplay(a.autoplayPreference())

	if credentials != "" {
		switch a.startFromCredentials(credentials) {
		case credentialStartOK:
			return
		case credentialStartHandled:
			return
		case credentialStartFallback:
			// The credential could not be used at all (rejected by the FFI,
			// or this cdylib predates the call). It has already been
			// discarded; ask for the grant the old way rather than leaving
			// the user with no device.
			var ok bool
			if token, ok = a.librespotGrantToken(); !ok {
				return
			}
		}
	}

	if err := a.librespot.StartWithToken(connectDeviceName(), token, a.cacheRoot,
		a.audioCacheLimit(), a.normalisationPreference()); err != nil {
		log.Printf("aria: startSession: %v", err)
		if errors.Is(err, librespot.ErrAlreadyRunning) {
			// A session is already live (e.g. SignIn called again while
			// connected). It won't re-emit SESSION_CONNECTED, so reflect
			// the connected state now instead of leaving the banner stuck
			// at "connecting". If it later drops, the PLAYBACK_ENDED path
			// drives the reconnect.
			a.setSessionState(SessionConnected, 0, 0)
			return
		}
		// Reconnect quietly — the banner shows the state.
		a.scheduleReconnect()
	}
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
// including in errors — librespot.StartWithCredentials keeps it out of its
// own messages for the same reason.
func (a *App) startFromCredentials(credentials string) credentialStartOutcome {
	err := a.librespot.StartWithCredentials(connectDeviceName(), credentials, a.cacheRoot,
		a.audioCacheLimit(), a.normalisationPreference())
	switch {
	case err == nil:
		// Accepted locally. The Access Point has NOT weighed in yet: a
		// revoked credential returns OK here and is refused later, on the
		// event channel.
		a.noteCredentialStartUnproven(true)
		log.Println("aria: startSession: using stored librespot credentials — no consent needed")
		return credentialStartOK

	case errors.Is(err, librespot.ErrAlreadyRunning):
		a.setSessionState(SessionConnected, 0, 0)
		return credentialStartHandled

	case errors.Is(err, librespot.ErrCredentialsUnsupported):
		// A cdylib older than the credential path. Keep the blob — the FFI
		// pin is what is old here, not the credential — and use the grant.
		log.Println("aria: startSession: this librespot-ffi cannot replay stored credentials — using the OAuth grant")
		return credentialStartFallback

	case errors.Is(err, librespot.ErrInvalidArgument):
		// The FFI refused to parse it. It will refuse every time, so
		// keeping it would mean a silent, permanent fallback with a dead
		// secret sitting in the keyring.
		log.Println("aria: startSession: stored librespot credentials rejected as malformed")
		a.discardSessionCredentials("malformed")
		return credentialStartFallback

	default:
		log.Printf("aria: startSession: %v", err)
		a.scheduleReconnect()
		return credentialStartHandled
	}
}

// librespotGrantToken returns an access token for the librespot grant,
// collecting the consent first if this install has never given it. The bool
// is false when the caller must simply stop: every such path has already set
// the lifecycle state, told the user, or scheduled a reconnect.
//
// Split out of startSessionAsync because there are now two places that need a
// token — the ordinary path, and the fallback after a stored credential turns
// out to be unusable (aria.fm-xzbk.3).
func (a *App) librespotGrantToken() (string, bool) {
	// Migration path: an install that signed in before the split has the
	// Web API grant and no librespot grant. Collect it now rather than
	// failing the session — the browser consent is the only way to get it,
	// and the alternative is a device that silently never appears.
	// TODO(ux): the frontend should own this prompt; an unannounced tab is
	// a poor substitute for a "finish connecting" affordance.
	if !a.sessionAuth.IsSignedIn() {
		log.Printf("aria: startSession: no librespot grant yet — opening consent")
		if err := a.sessionAuth.SignIn(a.ctx); err != nil {
			log.Printf("aria: startSession: librespot grant sign-in failed: %v", err)
			a.setSessionState(SessionIdle, 0, 0)
			a.emitEvent("connect:revoked", "aria.fm needs one more Spotify permission to play audio — please sign in again.")
			return "", false
		}
	}

	// The librespot grant, NOT the Web API one — spclient 403s the latter.
	token, err := a.sessionAuth.GetAccessToken(a.ctx)
	if err != nil {
		if errors.Is(err, auth.ErrRefreshTokenRevoked) {
			// Dead refresh token — retrying/reconnecting can't recover it.
			// Clear it and prompt a fresh sign-in instead of looping.
			log.Printf("aria: startSession: refresh token revoked — signing out for re-auth")
			_ = a.auth.SignOut()
			_ = a.sessionAuth.SignOut()
			a.resetReconnect()
			a.setSessionState(SessionIdle, 0, 0)
			a.emitEvent("connect:revoked", "Your Spotify session expired — please sign in again.")
			return "", false
		}
		// Transient (5xx / 429 / network — postToken already retried). Let
		// the reconnect backoff handle it; the ConnectionBanner conveys the
		// reconnecting/disconnected state, so no alarming toast for a blip.
		log.Printf("aria: startSession: get access token: %v", err)
		a.scheduleReconnect()
		return "", false
	}
	if token == "" {
		// Defence in depth behind the auth guards (aria.fm-9est): a blank
		// grant handed to spirc authenticates as nobody and the session
		// fails in a way that reads like a network blip.
		log.Printf("aria: startSession: empty librespot access token")
		a.scheduleReconnect()
		return "", false
	}
	return token, true
}

// preflightAccount checks the account can actually use aria before
// librespot is started. Returns (Connecting, true) to proceed, or a
// terminal state + false to stop. Transient errors (network / 5xx / 429)
// proceed optimistically — a flaky /v1/me shouldn't wall a valid user out
// of playback; if the account is genuinely free, StartWithToken's abort is
// the backstop, and a real 403 recurs on the next reconnect's check.
func (a *App) preflightAccount() (SessionLifecycle, bool) {
	me, err := a.api.GetCurrentUser(a.ctx)
	if err != nil {
		var apiErr *webapi.APIError
		if errors.As(err, &apiErr) && apiErr.Status == 403 &&
			strings.Contains(strings.ToLower(apiErr.Message), "not registered") {
			log.Printf("aria: preflight: account not registered for this Spotify app")
			return SessionNotRegistered, false
		}
		// Any other error (network, 5xx, 429, unexpected): don't block.
		log.Printf("aria: preflight: /v1/me check inconclusive, proceeding: %v", err)
		return SessionConnecting, true
	}
	a.cacheUserProfile(me)
	if !strings.EqualFold(me.Product, "premium") {
		log.Printf("aria: preflight: account product=%q — aria requires premium", me.Product)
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

	// Tear down the live Connect session so a later sign-in starts a
	// fresh spirc_task. Without this the session keeps running and the
	// next SignIn's StartWithToken returns ErrAlreadyRunning, leaving the
	// lifecycle stuck at "connecting" (a still-connected session never
	// re-emits SESSION_CONNECTED). The EventPlaybackEnded this triggers
	// won't kick a reconnect: scheduleReconnect early-returns once the
	// token is cleared just below.
	if a.librespot != nil {
		if err := a.librespot.Stop(); err != nil {
			log.Printf("aria: SignOut: librespot.Stop: %v", err)
		}
	}

	// Through the provider when one is connected: it clears both grants
	// and the stored credential. An App built without one (tests, tools)
	// signs out its grants directly.
	var err error
	if a.signIn != nil {
		_, err = a.signIn.SignOut(a.ctx, &sdk.SignOutRequest{})
	} else {
		err = a.auth.SignOut()
		if serr := a.sessionAuth.SignOut(); serr != nil && err == nil {
			err = serr
		}
	}
	// The stored credential outlives both grants — it is not a token and
	// nothing expires it — so signing out without clearing it would leave a
	// working key to the account behind after the user asked to be signed
	// out (aria.fm-xzbk.3).
	a.discardSessionCredentials("signed out")
	a.noteCredentialStartUnproven(false)
	a.resetReconnect()
	a.setSessionState(SessionIdle, 0, 0)
	a.mu.Lock()
	a.signingOut = false
	a.spotifyUserID = ""      // forget the cached ID so a different user signing in re-fetches
	a.accountVerified = false // re-run the pre-flight gate for the next account
	a.spotifyUserCountry = ""
	a.mu.Unlock()
	return err
}

// RetryConnect is the frontend escape hatch for the disconnected state.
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
	go a.startSessionAsync()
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
// It also snapshots what is playing, so the new session resumes the track at
// its position through the same device-gated path a reconnect uses. A restart
// the user asked for is still an interruption; it should not also be a stop.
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
	// Refuse to START a teardown that is already known to hang.
	//
	// Run 4 of aria.fm-a8t: the network was blackholed, then Apply was
	// pressed 45s in. librespot.Stop() stopped the player — CallbackSink::stop
	// and player:paused are both in the log — and then spirc_task never
	// completed. 175 seconds later there was still no connect:ended, no
	// session:state and nothing on screen. A teardown needs the access point
	// as much as a bring-up does, so during an outage this is a control that
	// returns HTTP 200 and then does nothing, forever, without saying so.
	//
	// This does not rescue a teardown already in flight — that is spirc
	// blocking inside the FFI and belongs to aria.fm-l4h5. It stops the app
	// walking into it, which is the half the user can actually see, and it is
	// AGENTS.md standing constraint 5 applied to the same signal that made
	// the outage visible in the first place.
	if a.GetReachState().State == ReachLost {
		return errors.New("can't reach Spotify right now — the session can't be restarted until the connection is back")
	}
	a.mu.Lock()
	a.pendingApplyRestart = true
	if withClear {
		a.pendingClearAudio = true
	}
	// A restart we asked for has to come back to where playback was, exactly
	// as a restart the network forced on us does. This is the half that was
	// missing: fastRestart skips scheduleReconnect, and scheduleReconnect was
	// the only place a snapshot was ever taken, so every Apply, Clear cache,
	// autoplay and normalisation toggle stopped the music dead and left the
	// user to press Play (aria.fm-hk2b).
	//
	// Captured here rather than when the stop lands, because by then the
	// teardown has had a chance to move lastState — EventPlayerStopped
	// freezes it, and a poll can answer in between.
	captured := a.captureResumeLocked()
	a.mu.Unlock()
	if err := a.librespot.Stop(); err != nil {
		log.Printf("aria: requestSessionRestart: librespot.Stop: %v", err)
		a.mu.Lock()
		a.pendingApplyRestart = false
		a.pendingClearAudio = false
		// No restart is coming, so the snapshot has no consumer. Leaving it
		// armed would hand a stale track and position to whatever reconnect
		// happens next, minutes later.
		if captured {
			a.resumeOnReconnect = nil
		}
		a.mu.Unlock()
		return err
	}
	return nil
}

// captureResumeLocked records what is playing right now so the session that
// replaces this one can pick it up. Returns whether it set the snapshot: an
// existing one is never overwritten, because it was taken closer to the
// moment playback actually stopped and a later read is the staler of the two.
//
// Callers must hold a.mu.
func (a *App) captureResumeLocked() bool {
	if a.resumeOnReconnect != nil || a.lastState == nil || a.lastState.Item == nil {
		return false
	}
	a.resumeOnReconnect = &resumeSnapshot{
		trackURI:   a.lastState.Item.URI,
		positionMs: a.lastState.ProgressMs,
		wasPlaying: a.lastState.IsPlaying,
		context:    a.lastState.Context,
	}
	return true
}

// GetSessionState returns a snapshot of the current session lifecycle.
// Frontend uses this on mount to sync state — session:state events emitted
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

// resumeSnapshot holds the playback state to restore after a session
// reconnect. Captured on first scheduleReconnect (so the snapshot
// reflects the moment of disconnect, not a stale state from later
// failed retries). The aggressive read-ahead in librespot-ffi means
// the audio chunks for trackURI are typically already on disk by the
// time playback was interrupted, so the resume is effectively
// instant.
type resumeSnapshot struct {
	trackURI   string
	positionMs int
	wasPlaying bool
	context    *types.PlaybackContext
}

// resumeOptions builds the Play body that restarts a track after an
// interruption (session reconnect, frozen stop). With an offsettable
// context we restart IN context so next/previous keep walking the
// original list; artist contexts reject offsets and a nil context has
// nothing to offset into — both fall back to a bare single-track play.
func resumeOptions(trackURI string, positionMs int, pc *types.PlaybackContext) webapi.PlayOptions {
	if pc != nil && pc.URI != "" &&
		(pc.Type == "album" || pc.Type == "playlist" || pc.Type == "collection") {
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
// from EventSessionConnected. Waits briefly for the device ID to land
// so the play targets Aria specifically — without this gate the play
// would either fail (no active device yet) or trigger an unwanted
// transfer prompt.
func (a *App) resumeAfterReconnect() {
	a.mu.Lock()
	snap := a.resumeOnReconnect
	a.resumeOnReconnect = nil
	a.mu.Unlock()
	if snap == nil || !snap.wasPlaying || snap.trackURI == "" {
		return
	}
	if id := a.waitForDevice(3 * time.Second); id == "" {
		log.Printf("aria: resume after reconnect: no active device after 3s, skipping")
		return
	}
	opts := resumeOptions(snap.trackURI, snap.positionMs, snap.context)
	opts.DeviceID = a.deviceID()
	// Through playWithRetry, not a bare api.Play. waitForDevice above returns
	// the CACHED id the moment it exists, and that cache is deliberately never
	// cleared — librespot derives the Connect id from the device name, so a
	// deregistered device comes back with the id already held (aria.fm-siet).
	// The id being right is therefore not the same as the device being
	// registered, and a resume is always issued into exactly that window.
	// playWithRecovery is what handles it: ErrDeviceNotFound waits for the
	// re-register and replays, ErrNoActiveDevice transfers and replays.
	//
	// It also clears playerStopped before the request, which closes the window
	// where a poll lands between the PUT and the event and reads the new track
	// as an exhausted list (aria.fm-bq4w), and it logs who asked. Every other
	// play in the app goes through it; this one said it did and did not.
	if err := a.playWithRetry(opts); err != nil {
		log.Printf("aria: resume after reconnect: %v", err)
		return
	}
	log.Printf("aria: resume after reconnect: %s @ %dms", snap.trackURI, snap.positionMs)
}

// === session lifecycle helpers ===

// setSessionState mutates sessionState and broadcasts session:state to
// the frontend. attempt + nextRetryInMs are populated for reconnecting.
func (a *App) setSessionState(state SessionLifecycle, attempt int, nextRetryInMs int64) {
	a.mu.Lock()
	a.sessionState = state
	a.mu.Unlock()
	a.emitEvent("session:state", SessionStatePayload{
		State:         state,
		Attempt:       attempt,
		MaxAttempts:   len(reconnectBackoff),
		NextRetryInMs: nextRetryInMs,
	})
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
			log.Printf("aria: fastRestart: remove %q: %v", audioDir, err)
		}
		if _, err := cache.Resolve(); err != nil {
			log.Printf("aria: fastRestart: recreate cache dirs: %v", err)
		}
		// The same clear, on the path taken when a session was live. A
		// "Clear cache" that emptied different things depending on whether
		// music happened to be playing would be worse than one that emptied
		// too little (aria.fm-5eld).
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

// resetReconnect bumps the reconnect generation (so any in-flight backoff
// goroutine no-ops) and clears the attempt counter.
func (a *App) resetReconnect() {
	a.mu.Lock()
	a.reconnectGen++
	a.reconnectAttempt = 0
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
	attempt := a.reconnectAttempt
	a.reconnectAttempt++
	gen := a.reconnectGen
	// Snapshot playback at the first detected drop only — subsequent
	// retries within the same disconnect would overwrite with a stale
	// progress value. resumeOnReconnect is cleared on a successful
	// connect, so a fresh disconnect always re-captures.
	if attempt == 0 {
		a.captureResumeLocked()
	}
	a.mu.Unlock()

	delay, keepTrying := reconnectDelay(attempt)
	if !keepTrying {
		a.setSessionState(SessionDisconnected, attempt, 0)
		return
	}
	a.setSessionState(SessionReconnecting, attempt+1, delay.Milliseconds())
	log.Printf("aria: reconnect attempt %d/%d in %s", attempt+1, len(reconnectBackoff), delay)

	go func() {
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
	}()
}
