package app

import (
	"errors"
	"log"

	"aria.fm/internal/auth"
)

// === Phone door: grant 1 from the phone over the LAN (aria.fm-xzbk.2) ===
//
// The phone door is a sub-machine inside the same SignInState snapshot:
//
//	off ──StartPhoneLink()──▶ waiting ──/link──▶ scanned ──/callback ok──▶ linked
//	 ▲                          ▲ │                │
//	 │                          │ └── RotatePhoneLink() ◀── no /callback in time ──▶ unreachable
//	 │                          └──── auto-rotate every 5 min (status unchanged)
//	 └── StopPhoneLink() | grant 1 installed (either source) | SignOut() | Shutdown()
//
// Invariant: a live phone listener ⇔ grant 1 not held ∧ stage mounted. The
// App closes the link the moment grant 1 is installed from either source,
// on SignOut, on Shutdown and on StopPhoneLink. Both the browser attempt
// and the phone may be live at once; the first install wins, and a phone
// win cancels a browser attempt still on step 1. Tearing the listener down
// when the browser flow starts was rejected: a phone mid-consent would hit
// a dead port and Cancel would have to restart the listener.

// StartPhoneLink binds the LAN listener and returns the snapshot. Idempotent:
// a live link returns the current snapshot; grant 1 held or phase blocked →
// no-op with phone.status "off". No private IPv4 or bind failure → status
// "unavailable" with reason, nil error (a normal condition, not a fault).
func (a *App) StartPhoneLink() (SignInState, error) {
	if a.auth == nil {
		return a.GetSignInState(), nil
	}
	a.signInMu.Lock()
	if a.phone != nil {
		snap := a.snapshotLocked()
		a.signInMu.Unlock()
		return snap, nil
	}
	snap := a.snapshotLocked()
	if snap.Grants.WebAPI || snap.Phase == SignInBlocked {
		// Nothing for the phone to do: grant 1 is what it delivers. A door
		// already showing "linked" keeps it — the frontend re-calls this on
		// link recovery while step 2 is still in flight, and the card must
		// not blink to empty because the socket reconnected.
		if a.phoneState.Status != PhoneStatusLinked {
			a.phoneState = PhoneLinkState{Status: PhoneStatusOff}
		}
		snap = a.snapshotLocked()
		a.signInMu.Unlock()
		return snap, nil
	}

	// Held across the bind: it is local work (net.Listen on 0.0.0.0:0 plus
	// a route lookup that sends nothing), and holding the lock is what
	// makes two racing StartPhoneLink calls — mount plus link recovery —
	// bind one listener, not two.
	pl, err := a.auth.StartPhoneLink(a.ctx, auth.PhoneLinkOptions{})
	if err != nil {
		reason := phoneReasonBindFailed
		if errors.Is(err, auth.ErrNoLANAddress) {
			reason = phoneReasonNoLAN
		}
		log.Printf("aria: phone link unavailable (%s): %v", reason, err)
		a.phoneState = PhoneLinkState{Status: PhoneStatusUnavailable, Reason: reason}
		a.signInMu.Unlock()
		return a.publishSignIn(), nil
	}
	a.phone = pl
	a.phoneState = PhoneLinkState{
		Status:      PhoneStatusWaiting,
		LinkURL:     pl.LinkURL(),
		ExpiresAtMs: pl.ExpiresAt().UnixMilli(),
	}
	a.signInMu.Unlock()

	go a.watchPhone(pl)
	return a.publishSignIn(), nil
}

// StopPhoneLink closes the listener (joins handlers), sets phone off, publishes. Nil when none.
func (a *App) StopPhoneLink() error {
	a.signInMu.Lock()
	had := a.phone != nil || a.phoneState.Status != PhoneStatusOff
	pl := a.closePhoneLocked()
	a.signInMu.Unlock()
	if pl != nil {
		if err := pl.Close(); err != nil {
			log.Printf("aria: StopPhoneLink: %v", err)
		}
	}
	if had {
		a.publishSignIn()
	}
	return nil
}

// RotatePhoneLink is "New code": mints nonce+verifier, sets status waiting, publishes, returns.
// ErrPhoneLinkNotRunning when no link is live.
func (a *App) RotatePhoneLink() (SignInState, error) {
	a.signInMu.Lock()
	pl := a.phone
	if pl == nil {
		snap := a.snapshotLocked()
		a.signInMu.Unlock()
		return snap, ErrPhoneLinkNotRunning
	}
	a.signInMu.Unlock()

	// Rotate outside the lock: it emits PhoneRotated, and the consumer of
	// that event (watchPhone) needs signInMu to record it.
	pl.Rotate()

	a.signInMu.Lock()
	if a.phone == pl {
		// The RPC, not the event handler, clears unreachable: the handler
		// only ever updates the URL for a rotation, so a timer-driven
		// rotation cannot hide a "couldn't reach" the user has not acted on.
		a.phoneState = PhoneLinkState{
			Status:      PhoneStatusWaiting,
			LinkURL:     pl.LinkURL(),
			ExpiresAtMs: pl.ExpiresAt().UnixMilli(),
		}
	}
	a.signInMu.Unlock()
	return a.publishSignIn(), nil
}

// watchPhone consumes pl's events into phoneState and publishes each. Exits
// when Close closes the channel. Events from a link that is no longer
// a.phone (closed by a superseding path) are dropped, not applied.
func (a *App) watchPhone(pl phoneLink) {
	for ev := range pl.Events() {
		a.signInMu.Lock()
		if a.phone != pl {
			a.signInMu.Unlock()
			continue
		}
		switch ev.Kind {
		case auth.PhoneRotated:
			a.phoneState.LinkURL = ev.LinkURL
			a.phoneState.ExpiresAtMs = ev.ExpiresAt.UnixMilli()
		case auth.PhoneScanned:
			a.phoneState.Status = PhoneStatusScanned
			a.applyPhoneLinkLocked(ev)
		case auth.PhoneUnreachable:
			a.phoneState.Status = PhoneStatusUnreachable
			a.applyPhoneLinkLocked(ev)
		case auth.PhoneFailed:
			a.phoneState.Status = PhoneStatusWaiting
			a.applyPhoneLinkLocked(ev)
			if e := mapSignInError(ev.Err, 0, "phone"); e != nil {
				a.signInErr = e
			}
			log.Printf("aria: phone link failed: %v", ev.Err)
		case auth.PhoneLinked:
			a.onPhoneLinkedLocked(pl)
			continue // onPhoneLinkedLocked released the lock and published
		}
		a.signInMu.Unlock()
		a.publishSignIn()
	}
}

// applyPhoneLinkLocked copies an event's already-rotated link into the
// door state when the event carries one. Requires signInMu.
func (a *App) applyPhoneLinkLocked(ev auth.PhoneEvent) {
	if ev.LinkURL != "" {
		a.phoneState.LinkURL = ev.LinkURL
		a.phoneState.ExpiresAtMs = ev.ExpiresAt.UnixMilli()
	}
}

// onPhoneLinkedLocked is the PhoneLinked reaction: grant 1 is installed.
// Requires signInMu on entry and RELEASES it. A browser attempt still on
// step 1 loses (cancelled; its goroutine sees a stale generation and exits
// silently), the door shows linked, the listener closes (its job is done;
// the status stays linked for the door), and step 2 starts exactly as
// SignIn would — unless a step-2 attempt is already live, in which case the
// phone's install merely refreshed grant 1 underneath it.
func (a *App) onPhoneLinkedLocked(pl phoneLink) {
	log.Printf("aria: phone link: web api grant installed (phone)")
	if a.attempt != nil && a.attempt.step == 1 {
		a.attempt.cancel()
		a.attempt = nil
		a.signInGen++
	}
	closing := a.closePhoneLocked()
	a.phoneState = PhoneLinkState{Status: PhoneStatusLinked}
	var (
		run       *signInRun
		ctx       = a.ctx
		preflight bool
	)
	switch {
	case a.attempt != nil || a.sessionAuth == nil:
		// A step-2 attempt is already waiting on the browser; leave it.
	case !a.sessionAuth.IsSignedIn():
		a.signInErr = nil
		run, ctx = a.startAttemptLocked(2)
	default:
		// Grant 2 was already held (a half-cleared install): nothing to
		// consent to, but the account still needs its pre-flight before
		// the derivation can settle on done or blocked.
		preflight = a.account == nil
	}
	a.signInMu.Unlock()

	if closing != nil {
		_ = closing.Close()
	}
	a.publishSignIn()
	switch {
	case run != nil:
		go a.runSignIn(run, ctx)
	case preflight:
		go func() {
			a.preflightForSignIn()
			a.publishSignIn()
		}()
	}
}

// closePhoneLocked detaches the live link (if any) and resets the door to
// off, returning the link for the caller to Close with signInMu released.
// Close joins in-flight handlers and can wait up to the shutdown grace for
// a response to flush; doing that under the lock would stall every RPC.
// Callers that need "no token can land after this" (SignOut) Close before
// touching the keyring, which is the ordering that matters. Requires
// signInMu.
func (a *App) closePhoneLocked() phoneLink {
	pl := a.phone
	a.phone = nil
	a.phoneState = PhoneLinkState{Status: PhoneStatusOff}
	return pl
}
