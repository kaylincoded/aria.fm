package window

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// proxyRefused is the error a request fails with when the proxy it goes
// through answers the tunnel with a 407: Go's own, from a proxy that is
// really asked.
func proxyRefused(t *testing.T) error {
	t.Helper()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Proxy-Authenticate", `Basic realm="proxy"`)
		w.WriteHeader(http.StatusProxyAuthRequired)
	}))
	t.Cleanup(proxy.Close)
	at, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(at)}}
	resp, err := client.Post("https://accounts.example.invalid/api/token", "application/x-www-form-urlencoded", strings.NewReader("grant_type=x"))
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("the request went through a proxy that answers 407")
	}
	return err
}

// unanswered is the error a request fails with when nothing answers it.
func unanswered() error {
	return &url.Error{Op: "Post", URL: "https://accounts.example.invalid/api/token",
		Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connect: no route to host")}}
}

// What the stage says of a sign-in that failed: the two causes the error
// can be read for, each wrapped as the sign-in wraps it, and the error's
// own words for the rest.
func TestWhatTheSignInStageSaysStoppedIt(t *testing.T) {
	refused := proxyRefused(t)
	bind := &net.OpError{Op: "listen", Net: "tcp", Err: errors.New("bind: address already in use")}
	for _, c := range []struct {
		what  string
		err   error
		line  string
		again bool
	}{
		{"no failure", nil, "", false},
		{"a request nothing answered", fmt.Errorf("auth: token request: %w", unanswered()), signInUnreached, true},
		{"a proxy that wants a sign-in", fmt.Errorf("auth: token request: %w", refused), signInProxy, false},
		// The browser's answer comes back to a port of this machine: that
		// port being taken is no word on the music service's reach.
		{"the port for the browser's answer is taken", fmt.Errorf("auth: bind 127.0.0.1:8888: %w", bind),
			"Could not sign in: auth: bind 127.0.0.1:8888: listen tcp: bind: address already in use", true},
		{"anything else", errors.New("auth: state mismatch"), "Could not sign in: auth: state mismatch", true},
	} {
		if line, again := signInFaultCopy(c.err); line != c.line || again != c.again {
			t.Errorf("%s: %q, again=%v; want %q, again=%v", c.what, line, again, c.line, c.again)
		}
	}
	if signInUnreached != "aria.fm could not reach the music service. A firewall may be blocking it." ||
		signInProxy != "Your network's proxy asks for a sign-in before aria.fm can connect." {
		t.Error("the lines are not the frame's")
	}
}

// signedOutShell is the sign-in stage over a fixture whose sign-in fails
// with err, and the fixture's calls.
func signedOutShell(t *testing.T, w int, err error) (*Shell, *ui.Tester, *fixture, func() int) {
	t.Helper()
	f := newFixture()
	f.calls = make(chan string, 64)
	f.conn.signInErr, f.conn.clientID = err, testClientID
	s, tt := shellOverBackend(t, f, w, 800, func(s *Shell) { s.acct.signedIn = false })
	signIns := func() int {
		n := 0
		for _, call := range pbQuiet(f.calls) {
			if call == "sign-in" {
				n++
			}
		}
		return n
	}
	return s, tt, f, signIns
}

// A sign-in that fails says why on the stage, with Try again beside it,
// and nothing on the stage moves for it; Try again signs in again.
func TestAFailedSignInSaysWhyOnTheStage(t *testing.T) {
	for _, w := range []int{1280, 420} {
		s, tt, f, signIns := signedOutShell(t, w, fmt.Errorf("auth: token request: %w", unanswered()))
		button, fine := place(t, tt, signInPrimary), place(t, tt, signInFine)
		if tt.HasText(signInAgain) {
			t.Fatalf("%d wide: the stage offers Try again before anything failed", w)
		}
		if err := tt.Click(signInPrimary); err != nil {
			t.Fatal(err)
		}
		if n := signIns(); n != 1 {
			t.Fatalf("%d wide: %d sign-ins after one press", w, n)
		}
		settle(tt)
		if s.acct.signedIn || s.conn.busy {
			t.Fatalf("%d wide: after a failed sign-in signedIn=%v busy=%v", w, s.acct.signedIn, s.conn.busy)
		}
		line, again := place(t, tt, signInUnreached), place(t, tt, signInAgain)
		// One surface: no toast says it again.
		if n := len(s.toasts.items); n != 0 {
			t.Errorf("%d wide: %d toasts over the stage, the first %q", w, n, s.toasts.items[0].msg)
		}
		// Controls do not move under the pointer.
		if b, fp := place(t, tt, signInPrimary), place(t, tt, signInFine); b != button || fp != fine {
			t.Errorf("%d wide: the button moved from %+v to %+v, the fine print from %+v to %+v", w, button, b, fine, fp)
		}
		// Under the fine print, in the column, the link after the words.
		if line.Y < fine.Y+fine.H || line.X != fine.X || again.X < line.X+line.W || again.X+again.W > float32(w)-line.X+0.5 {
			t.Errorf("%d wide: the line is at %+v and Try again at %+v, under fine print at %+v", w, line, again, fine)
		}
		if again.Y+again.H < line.Y || again.Y > line.Y+line.H {
			t.Errorf("%d wide: Try again at %+v is not beside the line at %+v", w, again, line)
		}
		if w == 1280 {
			shot(t, tt, "stage-sign-in-fault-1280")
		}

		// Try again while it still fails: one more sign-in, the line again.
		if err := tt.Click(signInAgain); err != nil {
			t.Fatal(err)
		}
		if n := signIns(); n != 1 {
			t.Fatalf("%d wide: %d sign-ins after Try again", w, n)
		}
		settle(tt)
		if !tt.HasText(signInUnreached) {
			t.Fatalf("%d wide: no line after the second failure: %q", w, tt.Texts())
		}
		// And once it works the window is the signed-in one.
		f.conn.signInErr = nil
		if err := tt.Click(signInAgain); err != nil {
			t.Fatal(err)
		}
		signIns()
		settle(tt)
		if !s.acct.signedIn || s.conn.signInFault != nil || tt.HasText(signInUnreached) {
			t.Errorf("%d wide: after a sign-in that worked signedIn=%v, fault %v", w, s.acct.signedIn, s.conn.signInFault)
		}
	}
}

// The line stands for the failure it names: the next sign-in takes it
// down as it starts, and a failure of another kind says its own.
func TestTheSignInLineIsTheLastFailures(t *testing.T) {
	s, tt, f, signIns := signedOutShell(t, 1280, proxyRefused(t))
	if err := tt.Click(signInPrimary); err != nil {
		t.Fatal(err)
	}
	signIns()
	settle(tt)
	// aria.fm has no proxy settings to open, so the line has no link.
	if !tt.HasText(signInProxy) || tt.HasText(signInAgain) {
		t.Fatalf("a proxy's refusal reads %q", tt.Texts())
	}
	f.conn.signInErr = errors.New("auth: state mismatch")
	// Run as the button's handler runs it, on one frame, before its
	// background work lands.
	s.post(s.act(func() {
		s.signIn()
	}))
	tt.Frame()
	if s.conn.signInFault != nil || !s.conn.busy {
		t.Errorf("a sign-in under way still holds the last one's failure: %v, busy=%v", s.conn.signInFault, s.conn.busy)
	}
	signIns()
	settle(tt)
	if tt.HasText(signInProxy) || !tt.HasText("Could not sign in: auth: state mismatch") || !tt.HasText(signInAgain) {
		t.Errorf("the second failure reads %q", tt.Texts())
	}
}
