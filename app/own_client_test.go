package app

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"aria.fm/internal/settings"
	sdk "aria.fm/sdk/schema/v1alpha1"
)

const ownClientID = "0123456789abcdef0123456789abcdef"

func ownClientApp(t *testing.T, replies ...*sdk.CompleteSignInResponse) (*App, *fakeSignIn, *fakeAuth) {
	t.Helper()
	role := &fakeSignIn{first: "https://consent/1", replies: replies}
	a, _ := signInApp(t, role)
	a.settings = settings.Open(t.TempDir())
	return a, role, a.auth.(*fakeAuth)
}

func TestSigningInWithAClientIDUsesAndKeepsIt(t *testing.T) {
	a, role, auth := ownClientApp(t, &sdk.CompleteSignInResponse{Account: &sdk.Account{}})
	auth.signedIn = true // the account aria.fm's own registration refused
	// As pasted from a page: spaces around it, and any case.
	if err := a.SignInWithClientID("  0123456789ABCDEF0123456789abcdef\n"); err != nil {
		t.Fatal(err)
	}
	if role.signOuts != 1 {
		t.Errorf("signed the last account out %d times", role.signOuts)
	}
	if a.OwnClientID() != ownClientID {
		t.Errorf("kept %q", a.OwnClientID())
	}
	// The plain button then signs in with it too, and after a sign-out.
	if err := a.SignOut(); err != nil {
		t.Fatal(err)
	}
	if err := a.SignIn(); err != nil {
		t.Fatal(err)
	}
	if err := a.SignInWithClientID(""); err != nil {
		t.Fatal(err)
	}
	if want := []string{ownClientID, ownClientID, ""}; !slices.Equal(auth.clientIDs, want) {
		t.Errorf("signed in with %q, want %q", auth.clientIDs, want)
	}
}

func TestWhatIsNoClientIDIsTurnedAway(t *testing.T) {
	a, role, _ := ownClientApp(t, &sdk.CompleteSignInResponse{Account: &sdk.Account{}})
	// A secret is as long, so only a wrong length or letter can be told.
	for _, id := range []string{"abc", ownClientID + "0", "https://developer.spotify.com/dashboard", "0123456789abcdef0123456789abcdeg"} {
		if err := a.SignInWithClientID(id); !errors.Is(err, ErrClientID) {
			t.Errorf("%q: %v", id, err)
		}
	}
	if a.OwnClientID() != "" || role.polls != 0 {
		t.Errorf("kept %q, polled %d times", a.OwnClientID(), role.polls)
	}
}

// A consent page that shows an error never comes back. Giving up ends the
// wait, with the Client ID still there to correct.
func TestASignInThatNeverComesBackCanBeCanceled(t *testing.T) {
	a, role, _ := ownClientApp(t, &sdk.CompleteSignInResponse{Pending: true})
	a.CancelSignIn() // none in progress: nothing to do
	wait := func(what string, end func()) {
		t.Helper()
		over := make(chan error, 1)
		go func() { over <- a.SignInWithClientID(ownClientID) }()
		for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(time.Millisecond) {
			a.mu.Lock()
			going := a.signInCancel != nil
			a.mu.Unlock()
			if going {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the sign-in never began")
			}
		}
		end()
		select {
		case err := <-over:
			if !errors.Is(err, ErrSignInCanceled) {
				t.Errorf("%s: %v", what, err)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s: still waiting", what)
		}
	}
	wait("canceled", a.CancelSignIn)
	if role.signOuts != 1 {
		t.Errorf("the provider's half was ended %d times", role.signOuts)
	}
	if a.OwnClientID() != ownClientID {
		t.Errorf("the Client ID was lost: %q", a.OwnClientID())
	}
	wait("replaced", func() {
		go func() { _ = a.SignIn() }()
	})
	a.CancelSignIn()
}

// The window is told as each of the two consents is given, the first being
// what signed in is read from.
func TestSignInSaysWhichConsentIsDone(t *testing.T) {
	a, _ := signInApp(t, &fakeSignIn{})
	held := a.auth.(*fakeAuth)
	a.signIn = &steppedSignIn{signedIn: &held.signedIn}
	var said stepsSaid
	a.emit = &said
	if err := a.SignIn(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(said, stepsSaid{0, 1}) {
		t.Errorf("steps %v, want 0 then 1", said)
	}
}

type stepsSaid []int

func (s *stepsSaid) Emit(ev Event) {
	if st, ok := ev.(SignInStepped); ok {
		*s = append(*s, st.Done)
	}
}

// steppedSignIn is a provider whose first grant lands on the second poll and
// whose second lands on the fourth.
type steppedSignIn struct {
	fakeSignIn
	signedIn *bool
}

func (f *steppedSignIn) CompleteSignIn(context.Context, *sdk.CompleteSignInRequest) (*sdk.CompleteSignInResponse, error) {
	f.polls++
	*f.signedIn = f.polls >= 2
	if f.polls >= 4 {
		return &sdk.CompleteSignInResponse{Account: &sdk.Account{}}, nil
	}
	return &sdk.CompleteSignInResponse{Pending: true}, nil
}

func (f *steppedSignIn) BeginSignIn(context.Context, *sdk.BeginSignInRequest) (*sdk.BeginSignInResponse, error) {
	return &sdk.BeginSignInResponse{FlowId: "flow", Step: &sdk.BeginSignInResponse_OpenUrl{OpenUrl: "https://consent/1"}}, nil
}

type awayError struct{}

func (awayError) Error() string       { return "not on the list" }
func (awayError) NotRegistered() bool { return true }

type unpaidError struct{}

func (unpaidError) Error() string      { return "no Premium" }
func (unpaidError) NeedsPremium() bool { return true }

// An account that is turned away leaves no half a sign-in behind.
func TestATurnedAwaySignInIsClearedAndNamed(t *testing.T) {
	for _, c := range []struct{ said, want error }{{awayError{}, ErrNotRegistered}, {unpaidError{}, ErrNeedsPremium}} {
		role := &fakeSignIn{first: "https://consent/1", pollErr: c.said}
		a, _ := signInApp(t, role)
		if err := a.SignIn(); !errors.Is(err, c.want) {
			t.Errorf("SignIn = %v, want %v", err, c.want)
		}
		if role.signOuts != 1 {
			t.Errorf("%d sign-outs, want the first grant cleared once", role.signOuts)
		}
	}
}

// oddClientID is a Client ID of a shape none has had yet.
const oddClientID = "NewShape-01"

type checkingAuth struct {
	fakeAuth
	asked []string
}

func (c *checkingAuth) CheckClientID(_ context.Context, id string) (bool, error) {
	c.asked = append(c.asked, id)
	return id == ownClientID || id == oddClientID, nil
}

// What can't be a Client ID isn't sent anywhere, and the rest is asked about
// as it will be used.
func TestCheckClientIDAsksOnlyAboutWhatCouldBeOne(t *testing.T) {
	a, _ := signInApp(t, &fakeSignIn{})
	auth := &checkingAuth{}
	a.auth = auth
	for id, want := range map[string]bool{"": false, "my secret": false, " 0123456789ABCDEF0123456789abcdef ": true} {
		if got, err := a.CheckClientID(id); got != want || err != nil {
			t.Errorf("%q: %v, %v", id, got, err)
		}
	}
	if !slices.Equal(auth.asked, []string{ownClientID}) {
		t.Errorf("asked about %q", auth.asked)
	}
}

// The shape is what they have all had, not what the service promises: one of
// another shape signs in if the service knows it, and not if it doesn't.
func TestAClientIDOfAnotherShapeIsTheServicesToJudge(t *testing.T) {
	for id, want := range map[string]error{oddClientID: nil, "Unheard-of": ErrClientID} {
		a, _, _ := ownClientApp(t, &sdk.CompleteSignInResponse{Account: &sdk.Account{}})
		a.auth = &checkingAuth{}
		if err := a.SignInWithClientID(id); !errors.Is(err, want) {
			t.Errorf("%q: %v, want %v", id, err, want)
		}
		if want == nil && a.OwnClientID() != id {
			t.Errorf("kept %q", a.OwnClientID())
		}
	}
}
