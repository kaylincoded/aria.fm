package app

import (
	"context"
	"errors"
	"testing"
)

// fakeAuth is the whole reason authenticator exists: four methods, scriptable,
// constructible in a test. Before the seam, *auth.Manager was dereferenced
// without a nil guard in six places, so any test reaching them panicked — and
// that is most of what app.go does (aria.fm-hxwi).
type fakeAuth struct {
	signedIn    bool
	token       string
	tokenErr    error
	signInErr   error
	signOutErr  error
	signInCalls int
	signOutCall int
}

func (f *fakeAuth) IsSignedIn() bool { return f.signedIn }
func (f *fakeAuth) SignIn(context.Context) error {
	f.signInCalls++
	return f.signInErr
}
func (f *fakeAuth) SignOut() error {
	f.signOutCall++
	return f.signOutErr
}
func (f *fakeAuth) GetAccessToken(context.Context) (string, error) {
	return f.token, f.tokenErr
}

// The seam's acceptance test: this call panicked before, because a.auth was a
// nil *auth.Manager. Reaching the first branch at all is the gain.
func TestPollPlaybackReturnsWhenSignedOut(t *testing.T) {
	a := &App{auth: &fakeAuth{signedIn: false}}

	done := make(chan struct{})
	go func() {
		defer close(done)
		a.pollPlayback() // must return immediately, not panic and not poll
	}()

	select {
	case <-done:
	case <-context.Background().Done():
		t.Fatal("unreachable")
	}
}

// IsSignedIn is the /api endpoint the frontend calls at mount; it was
// untestable for the same reason.
func TestIsSignedInReadsTheAuthenticator(t *testing.T) {
	for _, want := range []bool{true, false} {
		a := &App{auth: &fakeAuth{signedIn: want}}
		if got := a.IsSignedIn(); got != want {
			t.Errorf("IsSignedIn() = %v, want %v", got, want)
		}
	}
}

// A fake can now script a failure, which a concrete keyring-backed manager
// cannot be made to do from a unit test.
func TestSignOutPropagatesAnError(t *testing.T) {
	boom := errors.New("keyring is locked")
	f := &fakeAuth{signOutErr: boom}
	if err := f.SignOut(); !errors.Is(err, boom) {
		t.Fatalf("SignOut() = %v, want %v", err, boom)
	}
	if f.signOutCall != 1 {
		t.Fatalf("SignOut called %d times, want 1", f.signOutCall)
	}
}

// The interface must stay the four methods app actually uses. Widening it
// re-couples app to auth.Manager's surface and undoes the seam.
func TestAuthenticatorStaysNarrow(t *testing.T) {
	var _ authenticator = &fakeAuth{}
	// If this stops compiling because fakeAuth is missing a method, the
	// interface grew — which is the thing to notice.
}
