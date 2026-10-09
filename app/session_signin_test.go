package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	sdk "aria.fm/sdk/schema/v1alpha1"
)

// fakeSignIn is a provider's Auth role, scripted: BeginSignIn hands out the
// first consent page, then each poll answers with the next scripted reply.
type fakeSignIn struct {
	sdk.AuthService
	first    string
	beginErr error
	replies  []*sdk.CompleteSignInResponse
	pollErr  error
	polls    int
	signOuts int
}

func (f *fakeSignIn) BeginSignIn(context.Context, *sdk.BeginSignInRequest) (*sdk.BeginSignInResponse, error) {
	if f.beginErr != nil {
		return nil, f.beginErr
	}
	return &sdk.BeginSignInResponse{FlowId: "flow", Step: &sdk.BeginSignInResponse_OpenUrl{OpenUrl: f.first}}, nil
}

func (f *fakeSignIn) CompleteSignIn(_ context.Context, req *sdk.CompleteSignInRequest) (*sdk.CompleteSignInResponse, error) {
	if req.GetFlowId() != "flow" || !req.GetPoll() {
		return nil, errors.New("unexpected completion request")
	}
	if f.pollErr != nil {
		return nil, f.pollErr
	}
	r := f.replies[min(f.polls, len(f.replies)-1)]
	f.polls++
	return r, nil
}

func (f *fakeSignIn) SignOut(context.Context, *sdk.SignOutRequest) (*sdk.SignOutResponse, error) {
	f.signOuts++
	return &sdk.SignOutResponse{}, nil
}

// signInApp is an App with a fake sign-in role and a recorded browser.
func signInApp(t *testing.T, role *fakeSignIn) (*App, func() []string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	var mu sync.Mutex
	var opened []string
	a := &App{ctx: ctx, cancel: cancel, auth: &fakeAuth{}, sessionAuth: &fakeAuth{}}
	ConnectSignIn(a, role, nil)
	a.openURL = func(u string) error {
		mu.Lock()
		defer mu.Unlock()
		opened = append(opened, u)
		return nil
	}
	return a, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), opened...)
	}
}

// Sign-in goes through the provider's role: the first consent page from
// BeginSignIn, the second when a poll hands it out, done at the account.
func TestSignInOpensEachConsentInOrder(t *testing.T) {
	role := &fakeSignIn{first: "https://consent/1", replies: []*sdk.CompleteSignInResponse{
		{Pending: true},
		{Pending: true, OpenUrl: "https://consent/2"},
		{Pending: true},
		{Account: &sdk.Account{}},
	}}
	a, opened := signInApp(t, role)
	if err := a.SignIn(); err != nil {
		t.Fatal(err)
	}
	// The browser opens in the background; give it a moment.
	for i := 0; i < 100 && len(opened()) < 2; i++ {
		waitShort()
	}
	if got := opened(); len(got) != 2 || got[0] != "https://consent/1" || got[1] != "https://consent/2" {
		t.Errorf("opened %v, want both consent pages in order", got)
	}
	if role.polls != 4 {
		t.Errorf("polled %d times, want 4 (until the account)", role.polls)
	}
}

func TestSignInFailures(t *testing.T) {
	boom := errors.New("access_denied")

	a, _ := signInApp(t, &fakeSignIn{beginErr: boom})
	if err := a.SignIn(); !errors.Is(err, boom) {
		t.Errorf("begin error: %v", err)
	}

	a, _ = signInApp(t, &fakeSignIn{first: "https://consent/1", pollErr: boom})
	if err := a.SignIn(); !errors.Is(err, boom) {
		t.Errorf("poll error: %v", err)
	}

	// The host cleared the consent page (off the provider's declared
	// domains): a failed sign-in, not one to wait on forever.
	a, opened := signInApp(t, &fakeSignIn{first: ""})
	if err := a.SignIn(); err == nil {
		t.Error("an empty consent page was waited on")
	}
	if len(opened()) != 0 {
		t.Error("an empty consent page was opened")
	}

	a = &App{ctx: context.Background(), auth: &fakeAuth{}, sessionAuth: &fakeAuth{}}
	if err := a.SignIn(); err == nil {
		t.Error("signed in with no provider")
	}
}

// Sign-out goes through the provider when one is connected, and the
// grants aren't signed out a second time behind its back.
func TestSignOutGoesThroughTheProvider(t *testing.T) {
	role := &fakeSignIn{}
	a, _ := signInApp(t, role)
	web, session := a.auth.(*fakeAuth), a.sessionAuth.(*fakeAuth)
	if err := a.SignOut(); err != nil {
		t.Fatal(err)
	}
	if role.signOuts != 1 {
		t.Errorf("provider SignOut called %d times, want 1", role.signOuts)
	}
	if web.signOutCall != 0 || session.signOutCall != 0 {
		t.Errorf("grants signed out directly too (%d, %d)", web.signOutCall, session.signOutCall)
	}
}

func waitShort() { time.Sleep(5 * time.Millisecond) }
