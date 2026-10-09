package app

import "context"

// authenticator is the slice of *auth.Manager that app actually uses. It
// exists so tests can substitute a fake for the concrete manager, which they
// cannot construct (aria.fm-hxwi).
type authenticator interface {
	IsSignedIn() bool
	SignIn(ctx context.Context) error
	SignOut() error
	GetAccessToken(ctx context.Context) (string, error)
}
