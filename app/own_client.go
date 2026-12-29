package app

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"aria.fm/internal/settings"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

// Signing in with a Client ID the listener registered (aria.fm-gq6v). The
// service lets only a handful of accounts through aria.fm's own registration,
// so everyone else signs in through one of theirs.

// ErrClientID is what was typed not being a Client ID at all.
var ErrClientID = errors.New("that isn't a Client ID")

// ErrSignInCanceled is a sign-in the listener gave up on, or replaced.
var ErrSignInCanceled = errors.New("sign-in canceled")

// ErrNotRegistered is an account the Client ID in use doesn't let in. The
// sign-in stopped at the first consent and left nothing behind.
var ErrNotRegistered = errors.New("this account can't use the Client ID it signed in with")

// ErrNeedsPremium is a Client ID whose owner has no Premium: the service
// answers nothing asked with it. The sign-in stopped as for ErrNotRegistered.
var ErrNeedsPremium = errors.New("the owner of this Client ID doesn't have Premium")

// clientIDShape is every Client ID seen so far. The service doesn't promise
// it, so nothing is turned down for being another shape without asking.
var (
	clientIDShape = regexp.MustCompile(`^[0-9a-f]{32}$`)
	clientIDChars = regexp.MustCompile(`^[0-9A-Za-z_-]{1,128}$`)
)

// tidyClientID is id as it is used: the usual ones are written in lowercase.
func tidyClientID(id string) string {
	id = strings.TrimSpace(id)
	if low := strings.ToLower(id); clientIDShape.MatchString(low) {
		return low
	}
	return id
}

// clientIDSetter is an authenticator that can ask with a listener's own id.
type clientIDSetter interface{ SetClientID(id string) }

// clientIDChecker is an authenticator that can ask whether an id is one.
type clientIDChecker interface {
	CheckClientID(ctx context.Context, id string) (bool, error)
}

// CheckClientID is whether the service knows id as some app's Client ID. It
// says nothing of whose, and an error is no answer either way.
func (a *App) CheckClientID(id string) (bool, error) {
	id = tidyClientID(id)
	if !clientIDChars.MatchString(id) {
		return false, nil
	}
	c, ok := a.auth.(clientIDChecker)
	if !ok {
		return false, errors.New("this sign-in can't check a Client ID")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 8*time.Second)
	defer cancel()
	return c.CheckClientID(ctx, id)
}

// OwnClientID is the listener's own Client ID, or "" for aria.fm's. It stays
// after a sign-out, so signing in again doesn't ask for it.
func (a *App) OwnClientID() string {
	if a.settings == nil {
		return ""
	}
	return a.settings.Get().Account.ClientID
}

// SignInWithClientID keeps id and signs in with it, signing out whoever is in
// first: a grant belongs to the id that made it. It is kept before the
// browser opens, so a sign-in the service stops leaves nothing to type again.
// "" goes back to aria.fm's own.
func (a *App) SignInWithClientID(id string) error {
	id = tidyClientID(id)
	if id != "" && !clientIDShape.MatchString(id) {
		if known, err := a.CheckClientID(id); err != nil || !known {
			return ErrClientID
		}
	}
	a.CancelSignIn()
	if a.settings != nil {
		if err := a.settings.Update(func(s *settings.Settings) { s.Account.ClientID = id }); err != nil {
			return err
		}
	}
	if a.auth.IsSignedIn() {
		if err := a.SignOut(); err != nil {
			return err
		}
	}
	return a.SignIn()
}

// CancelSignIn ends the sign-in that is waiting for the browser, which
// returns ErrSignInCanceled, and does nothing without one. The service's page
// never comes back from a wrong Client ID or redirect address: it says so in
// the browser and stops there.
func (a *App) CancelSignIn() {
	a.mu.Lock()
	cancel, over := a.signInCancel, a.signInOver
	a.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	<-over
}

// beginSignIn makes this the one sign-in in progress. done must be called
// when it ends.
func (a *App) beginSignIn() (ctx context.Context, done func()) {
	a.CancelSignIn()
	ctx, cancel := context.WithCancel(a.ctx)
	over := make(chan struct{})
	a.mu.Lock()
	a.signInCancel, a.signInOver = cancel, over
	a.mu.Unlock()
	return ctx, func() {
		cancel()
		a.mu.Lock()
		if a.signInOver == over {
			a.signInCancel, a.signInOver = nil, nil
		}
		a.mu.Unlock()
		close(over)
	}
}

// signInStopped is why ctx ended a sign-in. The provider's half is ended
// with it: its first grant may be in already, and half a sign-in is none.
func (a *App) signInStopped() error {
	if a.ctx.Err() != nil {
		return a.ctx.Err()
	}
	if _, err := a.signIn.SignOut(a.ctx, &sdk.SignOutRequest{}); err != nil {
		sessionLog.Warn("canceled sign-in: clearing its grants", "err", err)
	}
	sessionLog.Info("SignIn canceled")
	return ErrSignInCanceled
}
