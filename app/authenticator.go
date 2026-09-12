package app

import "context"

// authenticator is the slice of *auth.Manager that app actually uses: four
// methods, out of a type that also owns PKCE, the keyring and an HTTP client.
//
// The point is testability, not abstraction for its own sake. Uncovered code
// in app.go is mostly not uncovered because the logic is hard — it is
// uncovered because reaching it dereferences a concrete dependency a test
// cannot construct. App already tolerates a nil for nearly every dependency;
// auth was the exception, dereferenced without a guard in Startup,
// RetryConnect, IsSignedIn, pollPlayback, fastRestart and scheduleReconnect,
// so any test that reached those paths panicked.
//
// Declared consumer-side, matching the narrow interfaces play_recovery.go
// already uses — the one file in this package with no function at 0%
// coverage (aria.fm-hxwi).
type authenticator interface {
	IsSignedIn() bool
	SignIn(ctx context.Context) error
	SignOut() error
	GetAccessToken(ctx context.Context) (string, error)
}
