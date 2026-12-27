package window

import (
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/provider/spotify/auth"
)

const testClientID = "0123456789abcdef0123456789abcdef"

func showsAll(t *testing.T, tt *ui.Tester, texts ...string) {
	t.Helper()
	for _, w := range texts {
		if !tt.HasText(w) {
			t.Errorf("no %q: %q", w, tt.Texts())
		}
	}
}

func clickOn(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	settle(tt)
}

// newcomer is the sign-in stage before there is a Client ID.
func newcomer(t *testing.T, w, h int) (*Shell, *ui.Tester, chan string) {
	t.Helper()
	s, tt, calls := newTestShell(t, w, h, true)
	s.acct.signedIn = false
	settle(tt)
	return s, tt, calls
}

func typeClientID(t *testing.T, tt *ui.Tester, id string) {
	t.Helper()
	clickOn(t, tt, "Client ID")
	tt.Type(id)
	settle(tt)
}

// toTheBrowser presses Sign in with the fixture's sign-in held there, which
// settle would wait out.
func toTheBrowser(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("Sign in"); err != nil {
		t.Fatal(err)
	}
	alive(tt, 100*time.Millisecond)
	showsAll(t, tt, "Finish in your browser")
}

// The address the steps give is the one the provider listens on.
func TestTheSetupGivesTheProvidersRedirectURI(t *testing.T) {
	if clientIDRedirect != auth.DefaultRedirectURI {
		t.Errorf("the steps say %q, the provider listens on %q", clientIDRedirect, auth.DefaultRedirectURI)
	}
}

func TestAStrangerSignsInWithTheirOwnClientID(t *testing.T) {
	s, tt, calls := newcomer(t, 1280, 800)
	f := s.b.(*fixture)
	f.conn.clientIDWait = make(chan struct{})
	shot(t, tt, "client-id-stage")
	clickOn(t, tt, signInPrimary)
	showsAll(t, tt, "Register aria.fm with Spotify", clientIDRedirect, "developer.spotify.com/dashboard/create")
	shot(t, tt, "client-id-steps")
	for button, want := range map[string]string{"Copy link": clientIDDashboard, "Copy Redirect URIs": clientIDRedirect} {
		clickOn(t, tt, button)
		if got := tt.Clipboard(); got != want {
			t.Errorf("%s copied %q", button, got)
		}
		saysCopied(t, tt)
	}
	drain(calls)
	typeClientID(t, tt, testClientID)
	toTheBrowser(t, tt)
	if !tt.HasText("1") {
		t.Errorf("the first step is not the one to do: %q", tt.Texts())
	}
	shot(t, tt, "client-id-waiting")
	s.update(func() { clientIDSetup(s).done = 1 })
	alive(tt, 100*time.Millisecond)
	if tt.HasText("1") || !tt.HasText("2") {
		t.Errorf("the first step is not ticked off: %q", tt.Texts())
	}
	shot(t, tt, "client-id-waiting-2")
	close(f.conn.clientIDWait)
	eventually(t, tt, "signed in", func() bool { return s.acct.signedIn && !clientIDSetup(s).open })
	if got := called(calls); !slices.Contains(got, "sign-in-with "+testClientID) {
		t.Errorf("called %q", got)
	}
}

// A page that shows an error never comes back: the way out is here, with
// what was typed still in the field.
func TestABrowserThatNeverComesBackCanBeLeft(t *testing.T) {
	s, tt, calls := newcomer(t, 1280, 800)
	f := s.b.(*fixture)
	f.conn.clientIDWait = make(chan struct{})
	f.conn.clientIDErr = app.ErrSignInCanceled
	clickOn(t, tt, signInPrimary)
	typeClientID(t, tt, testClientID)
	toTheBrowser(t, tt)
	if err := tt.Click("Go back"); err != nil {
		t.Fatal(err)
	}
	alive(tt, 100*time.Millisecond)
	if !slices.Contains(called(calls), "cancel-sign-in") {
		t.Error("the sign-in goes on without anyone waiting for it")
	}
	close(f.conn.clientIDWait)
	settle(tt)
	if s.conn.busy || s.acct.signedIn || clientIDSetup(s).id != testClientID {
		t.Errorf("busy %v, signed in %v, field %q", s.conn.busy, s.acct.signedIn, clientIDSetup(s).id)
	}
	showsAll(t, tt, "Register aria.fm with Spotify")
}

// portTaken is what listening on a port another program holds says, here.
func portTaken(t *testing.T) error {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	_, err = net.Listen("tcp", ln.Addr().String())
	if err == nil {
		t.Fatal("two listeners on one port")
	}
	return err
}

func TestAWrongClientIDAndAFailedSignInSaySo(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{app.ErrClientID, "That doesn't look like a Client ID. They're usually 32 characters, and this is 3."},
		{fmt.Errorf("auth: bind: %w", portTaken(t)), "which signing in needs. Close it and try again."},
		{errors.New("spotify denied: access_denied"), "Could not sign in"},
	} {
		s, tt, _ := newcomer(t, 1280, 800)
		s.b.(*fixture).conn.clientIDErr = tc.err
		clickOn(t, tt, signInPrimary)
		typeClientID(t, tt, "abc")
		clickOn(t, tt, "Sign in")
		eventually(t, tt, tc.want, func() bool { return strings.Contains(strings.Join(tt.Texts(), "\n"), tc.want) })
	}
}

// The dead end leads somewhere, and says whose registration refused the
// account.
func TestABlockedAccountIsLedToTheSetup(t *testing.T) {
	for _, own := range []bool{false, true} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		if own {
			s.b.(*fixture).conn.clientID = testClientID
		}
		s.update(func() { s.acct.session = sessionNotRegistered })
		settle(tt)
		title, name := "One more step before you can sign in", "client-id-blocked"
		if own {
			title, name = "This account isn't on your Client ID", "client-id-blocked-own"
		}
		eventually(t, tt, title, func() bool { return tt.HasText(title) })
		shot(t, tt, name)
		// They aren't signed in to anything, so nothing says they are.
		for _, gone := range []string{"Sign out", "sign out", "Library", "Nothing playing"} {
			if tt.HasText(gone) {
				t.Errorf("own %v: the page still has %q", own, gone)
			}
		}
		clickOn(t, tt, "Set it up")
		showsAll(t, tt, "Register aria.fm with Spotify")
		if got := clientIDSetup(s).id; own != (got == testClientID) {
			t.Errorf("own %v: the field holds %q", own, got)
		}
	}
	// Another account is a sign-out in fact, with nothing to confirm.
	s, tt, calls := newTestShell(t, 1280, 800, false)
	s.update(func() { s.acct.session = sessionNotRegistered })
	settle(tt)
	drain(calls)
	clickOn(t, tt, "Use a different account")
	eventually(t, tt, "the sign-in stage", func() bool { return tt.HasText(signInPrimary) })
	if got := called(calls); !slices.Contains(got, "sign-out") {
		t.Errorf("called %q", got)
	}
	// Premium is not something a Client ID fixes.
	s, tt, _ = newTestShell(t, 1280, 800, false)
	s.update(func() { s.acct.session = sessionPremiumRequired })
	settle(tt)
	if tt.HasText("Set it up") {
		t.Error("a Free account is sent to register a Client ID")
	}
}

func TestPreferencesChangesTheClientID(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.b.(*fixture).conn.clientID = testClientID
	s.update(func() { s.preferencesOpen, s.prefs().tab = true, "account" })
	settle(tt)
	eventually(t, tt, "the Client ID", func() bool { return tt.HasText(testClientID) })
	shot(t, tt, "client-id-prefs")
	clickOn(t, tt, "Change Client ID")
	showsAll(t, tt, "Signing in with a different Client ID signs you out first.")
}

func TestTheSetupFitsASmallWindow(t *testing.T) {
	_, tt, _ := newcomer(t, 420, 560)
	clickOn(t, tt, signInPrimary)
	shot(t, tt, "client-id-steps-420")
	b, ok := tt.Find("Sign in")
	if !ok || b.Y+b.H > 560 || b.X+b.W > 420 {
		t.Errorf("Sign in is at %+v", b)
	}
}

// The stage's own button shows the same two steps, and a page that was
// closed doesn't leave the button dead.
func TestTheStageShowsTheStepsAndCanBeCanceled(t *testing.T) {
	s, tt, calls := signedOut(t, 1280, 800)
	f := s.b.(*fixture)
	f.conn.signInWait, f.conn.signInErr = make(chan struct{}), app.ErrSignInCanceled
	before := place(t, tt, signInPrimary)
	if err := tt.Click(signInPrimary); err != nil {
		t.Fatal(err)
	}
	alive(tt, 100*time.Millisecond)
	showsAll(t, tt, "Library", "Playback", "Cancel")
	if got := place(t, tt, signInPrimary); got != before {
		t.Errorf("the button moved from %v to %v", before, got)
	}
	shot(t, tt, "stage-sign-in-steps")
	drain(calls)
	if err := tt.Click("Cancel sign-in"); err != nil {
		t.Fatal(err)
	}
	alive(tt, 100*time.Millisecond)
	if !slices.Contains(called(calls), "cancel-sign-in") {
		t.Error("nothing was canceled")
	}
	close(f.conn.signInWait)
	settle(tt)
	if s.conn.busy || s.conn.signInFault != nil {
		t.Errorf("busy %v, fault %v", s.conn.busy, s.conn.signInFault)
	}
}

// The big button never sends a newcomer to the browser: what they would
// agree to there, twice, can't let them in. Nothing else on the stage does.
func TestContinueStartsAtTheSetupWithoutAClientID(t *testing.T) {
	_, tt, calls := newcomer(t, 1280, 800)
	showsAll(t, tt, signInFirst)
	if tt.HasText("Change your Client ID") {
		t.Error("there is no Client ID to change")
	}
	drain(calls)
	clickOn(t, tt, signInPrimary)
	showsAll(t, tt, clientIDRedirect)
	if got := called(calls); len(got) != 0 {
		t.Errorf("called %q", got)
	}
}

// Turned away in the browser, the listener is at the setup, told why.
func TestATurnedAwaySignInOpensTheSetup(t *testing.T) {
	for _, c := range []struct {
		err        error
		want, name string
	}{
		{app.ErrNotRegistered, "Your browser is signed in to a Spotify account that can't use this Client ID. Sign in again with the account that made it.", "client-id-turned-away"},
		{app.ErrNeedsPremium, "aria.fm needs Spotify Premium, and the account that made this Client ID doesn't have it.", "client-id-no-premium"},
	} {
		s, tt, _ := signedOut(t, 1280, 800)
		s.b.(*fixture).conn.signInErr = c.err
		clickOn(t, tt, signInPrimary)
		eventually(t, tt, c.want, func() bool { return strings.Contains(strings.Join(tt.Texts(), "\n"), c.want) })
		shot(t, tt, c.name)
		if _, ok := tt.Find("Client ID found"); ok {
			t.Error("a check mark on a Client ID that was refused")
		}
		if s.conn.busy || s.acct.signedIn || clientIDSetup(s).id != testClientID {
			t.Errorf("busy %v, signed in %v, field %q", s.conn.busy, s.acct.signedIn, clientIDSetup(s).id)
		}
	}
}

// fakeClip is another program's clipboard, and who listens to it.
type fakeClip struct {
	text      string
	listeners map[int]func()
	n         int
}

func (c *fakeClip) Text() string { return c.text }

func (c *fakeClip) OnChanged(fn func()) (off func()) {
	if c.listeners == nil {
		c.listeners = map[int]func(){}
	}
	c.n++
	n := c.n
	c.listeners[n] = fn
	return func() { delete(c.listeners, n) }
}

func (c *fakeClip) copy(tt *ui.Tester, text string) {
	c.text = text
	for _, fn := range c.listeners {
		fn()
	}
	settle(tt)
}

// A Client ID copied from the service's page is in the field when the
// listener comes back. Nothing else is taken, the secret copied after it
// least of all, and nobody listens once the setup is closed.
func TestACopiedClientIDFillsItselfIn(t *testing.T) {
	const secret = "ffffffffffffffffffffffffffffffff"
	s, tt, _ := newcomer(t, 1280, 800)
	clip := &fakeClip{text: "what was there before"}
	s.clip = clip
	clickOn(t, tt, signInPrimary)
	f := clientIDSetup(s)
	for _, other := range []string{clientIDRedirect, "0123456789abcdef", testClientID + "0", ""} {
		if clip.copy(tt, other); f.id != "" {
			t.Errorf("took %q for a Client ID", other)
		}
	}
	clip.copy(tt, " "+testClientID+"\n")
	if f.id != testClientID {
		t.Errorf("the field holds %q", f.id)
	}
	showsAll(t, tt, "Got it from your clipboard. You're ready to sign in.")
	shot(t, tt, "client-id-picked")
	if clip.copy(tt, secret); f.id != testClientID {
		t.Error("the secret took the Client ID's place")
	}
	clickOn(t, tt, "Not now")
	if len(clip.listeners) != 0 {
		t.Error("the clipboard is still watched with the setup closed")
	}
}

// One copied before the setup was opened counts too; one being changed is
// replaced by the next copied; and what was typed is left alone.
func TestWhatACopiedClientIDReplaces(t *testing.T) {
	const next = "fedcba9876543210fedcba9876543210"
	s, tt, _ := newcomer(t, 1280, 800)
	clip := &fakeClip{text: testClientID}
	s.clip = clip
	clickOn(t, tt, signInPrimary)
	if got := clientIDSetup(s).id; got != testClientID {
		t.Errorf("copied before: the field holds %q", got)
	}

	s, tt, _ = signedOut(t, 1280, 800)
	clip = &fakeClip{}
	s.clip = clip
	clickOn(t, tt, "Change your Client ID")
	if clip.copy(tt, next); clientIDSetup(s).id != next {
		t.Errorf("changing it: the field holds %q", clientIDSetup(s).id)
	}

	s, tt, _ = newcomer(t, 1280, 800)
	clip = &fakeClip{}
	s.clip = clip
	clickOn(t, tt, signInPrimary)
	typeClientID(t, tt, "typed")
	if clip.copy(tt, next); clientIDSetup(s).id != "typed" {
		t.Errorf("over what was typed: the field holds %q", clientIDSetup(s).id)
	}
}

// The field says whether the service knows the Client ID in it, and a secret
// copied by mistake gives way to the Client ID copied after it.
func TestTheFieldSaysWhetherTheClientIDExists(t *testing.T) {
	const secret = "ffffffffffffffffffffffffffffffff"
	s, tt, _ := newcomer(t, 1280, 800)
	clip, hold := &fakeClip{}, make(chan struct{})
	s.clip = clip
	s.b.(*fixture).conn.clientIDCheck = func(id string) (bool, error) {
		<-hold
		switch id {
		case testClientID, "NewShape-01":
			return true, nil
		case secret, testClientID[:31]:
			return false, nil
		}
		return false, errors.New("no answer")
	}
	clickOn(t, tt, signInPrimary)
	f := clientIDSetup(s)
	clip.text = secret
	for _, fn := range clip.listeners {
		fn()
	}
	alive(tt, 100*time.Millisecond)
	if f.check != clientIDAsking {
		t.Errorf("while it asks: %v", f.check)
	}
	shot(t, tt, "client-id-check-asking")
	close(hold)
	settle(tt)
	if f.check != clientIDMissing || tt.HasText("Got it from your clipboard. You're ready to sign in.") {
		t.Errorf("a secret: %v, %q", f.check, tt.Texts())
	}
	showsAll(t, tt, "That one doesn't work. Did you copy the client secret by mistake?")
	shot(t, tt, "client-id-check-missing")
	if clip.copy(tt, testClientID); f.id != testClientID || f.check != clientIDExists {
		t.Errorf("then the Client ID: %q, %v", f.id, f.check)
	}
	shot(t, tt, "client-id-check-exists")
	field, _ := tt.Find("Client ID")
	if mark := place(t, tt, "Client ID found"); mark.Y < field.Y || mark.Y+mark.H > field.Y+field.H || mark.X+mark.W > field.X+field.W {
		t.Errorf("the mark at %+v is not in the field at %+v", mark, field)
	}
	// Changed and typed back, it is the listener's own doing.
	for _, id := range []string{testClientID[:31], testClientID} {
		s.update(func() { f.id = id })
		settle(tt)
	}
	eventually(t, tt, "typed back", func() bool { return tt.HasText("Looks good. You're ready to sign in.") })
	// Whatever is typed or pasted is the service's to judge, the usual
	// length or not, and no answer is no verdict.
	for _, tc := range []struct {
		id   string
		want clientIDCheck
		says string
	}{
		{"0000000000000000000000000000000a", clientIDNoAnswer, "aria.fm couldn't check this one, but you can still try signing in."},
		{"NewShape-01", clientIDExists, "Looks good. You're ready to sign in."},
		{testClientID[:31], clientIDMissing, "That doesn't look like a Client ID. They're usually 32 characters, and this is 31."},
		{"", clientIDUnasked, "Already have a Client ID? Paste it here."},
	} {
		s.update(func() { f.id = tc.id })
		eventually(t, tt, tc.says, func() bool { return f.check == tc.want && tt.HasText(tc.says) })
	}
	shot(t, tt, "client-id-check-none")
}

// saysCopied holds a Copy button to saying it copied, and then not.
func saysCopied(t *testing.T, tt *ui.Tester) {
	t.Helper()
	tt.Advance(copiedFor - 200*time.Millisecond)
	if settle(tt); !tt.HasText("Copied") {
		t.Errorf("Copied left early: %q", tt.Texts())
	}
	tt.Advance(400 * time.Millisecond)
	if settle(tt); tt.HasText("Copied") {
		t.Error("the button still says Copied")
	}
}
