package window

import (
	"errors"
	"slices"
	"testing"

	"aria.fm/app"
	"aria.fm/internal/webapi"
)

// lib/playToggle.test.ts, case for case. The guard is a state machine the
// shell drives: request says what to send now, settled what to send next.

// toggleDriver stands in for the shell: it records what was sent and holds
// each call open until the test settles it, as deferredSend does.
type toggleDriver struct {
	p    playToggle
	sent []bool
}

func (d *toggleDriver) request(want bool) {
	if w, ok := d.p.request(want); ok {
		d.sent = append(d.sent, w)
	}
}

// settle finishes the oldest call that is still out.
func (d *toggleDriver) settle(err error) {
	if n, ok := d.p.settled(d.sent[len(d.sent)-1], err); ok {
		d.sent = append(d.sent, n)
	}
}

func TestPlayToggleSendsTheFirstRequestImmediately(t *testing.T) {
	var d toggleDriver
	d.request(true)
	if !slices.Equal(d.sent, []bool{true}) || !d.p.inFlight {
		t.Fatalf("sent %v, in flight %v", d.sent, d.p.inFlight)
	}
	d.settle(nil)
	if d.p.inFlight {
		t.Error("still in flight after the call settled")
	}
}

// aria.fm-e5ok: rapid clicks while a call is out.
func TestPlayToggleDoesNotStackCalls(t *testing.T) {
	var d toggleDriver
	d.request(true)
	d.request(false)
	d.request(true)
	d.request(false)
	if !slices.Equal(d.sent, []bool{true}) {
		t.Fatalf("sent %v while the first call was out", d.sent)
	}
	d.settle(nil)
	// One reconciling call for the last intent, not one per click.
	if !slices.Equal(d.sent, []bool{true, false}) {
		t.Fatalf("sent %v", d.sent)
	}
	d.settle(nil)
	if d.p.inFlight {
		t.Error("still in flight")
	}
}

func TestPlayToggleEndsOnTheLastClick(t *testing.T) {
	var d toggleDriver
	d.request(false)
	d.request(true)
	d.request(false)
	d.request(true) // last word: playing
	d.settle(nil)
	if !slices.Equal(d.sent, []bool{false, true}) {
		t.Fatalf("sent %v", d.sent)
	}
}

func TestPlayToggleSendsNothingWhenClicksCancelOut(t *testing.T) {
	var d toggleDriver
	d.request(true)
	d.request(false)
	d.request(true) // back to what is already being sent
	d.settle(nil)
	if !slices.Equal(d.sent, []bool{true}) || d.p.inFlight {
		t.Fatalf("sent %v, in flight %v", d.sent, d.p.inFlight)
	}
}

// A 404 "Device not found" means the follow-up would fail the same way.
func TestPlayToggleDropsTheQueuedIntentOnFailure(t *testing.T) {
	var d toggleDriver
	d.request(true)
	d.request(false)
	d.settle(errors.New("spotify 404: Device not found"))
	if !slices.Equal(d.sent, []bool{true}) || d.p.inFlight {
		t.Fatalf("sent %v, in flight %v", d.sent, d.p.inFlight)
	}
}

func TestPlayToggleAcceptsRequestsAfterAFailure(t *testing.T) {
	var d toggleDriver
	d.request(true)
	d.settle(errors.New("boom"))
	d.request(false)
	if !slices.Equal(d.sent, []bool{true, false}) {
		t.Fatalf("sent %v", d.sent)
	}
}

func TestPlayToggleIsSequentialAcrossALongBurst(t *testing.T) {
	var d toggleDriver
	d.request(true)
	for i := range 20 {
		d.request(i%2 == 0)
	}
	d.settle(nil)
	// 21 clicks, at most 2 calls — never more than one outstanding.
	if len(d.sent) > 2 {
		t.Fatalf("sent %v", d.sent)
	}
}

// Four quick toggles (the bar's button and Space both call togglePlay)
// while Resume/Pause hangs: one call goes out, and once it returns, one
// more for the last toggle.
func TestTogglePlayHoldsOneCallInFlight(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	f := s.b.(*fixture)
	gate := make(chan struct{})
	f.transportGate = gate
	drain(calls)
	for range 4 { // pause, play, pause, play
		edit(s, tt, func() { s.togglePlay() })
	}
	tt.Frame()
	if got := <-calls; got != "pause" {
		t.Fatalf("first call %q, want pause", got)
	}
	if len(calls) != 0 {
		t.Fatalf("a second call went out while the first was in flight: %q", <-calls)
	}
	letOne(gate)
	settle(tt) // the first call's result lands; the reconciling one goes out
	if got := <-calls; got != "play" {
		t.Fatalf("reconciled with %q, want play", got)
	}
	letOne(gate)
	settle(tt)
	if len(calls) != 0 || !s.st.playing {
		t.Fatalf("%d more calls, playing %v", len(calls), s.st.playing)
	}
}

// runQuiet: a transport failure toasts, but not a 403 "Restriction
// violated" (the next poll reconciles) and not while the banner already
// explains it.
func TestTransportFailureToasts(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	f := s.b.(*fixture)
	f.transportErr = &webapi.APIError{Status: 502, Message: "bad gateway"}
	if err := tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("Spotify is having a moment — try again in a sec.") {
		t.Fatal("no toast for a failed skip")
	}

	s, tt, _ = newTestShell(t, 1280, 800, false)
	f = s.b.(*fixture)
	f.transportErr = &webapi.APIError{Status: 403, Message: "Player command failed: Restriction violated"}
	if err := tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(s.toasts.items) != 0 {
		t.Fatalf("toasted a restriction race: %q", s.toasts.items[0].msg)
	}

	s, tt, _ = newTestShell(t, 1280, 800, false)
	f = s.b.(*fixture)
	edit(s, tt, func() { s.acct.session = string(app.SessionReconnecting) })
	f.transportErr = &webapi.APIError{Status: 502, Message: "bad gateway"}
	edit(s, tt, func() { s.runQuiet("next", f.Next) })
	settle(tt)
	if len(s.toasts.items) != 0 {
		t.Fatalf("toasted under the reconnecting banner: %q", s.toasts.items[0].msg)
	}
}
