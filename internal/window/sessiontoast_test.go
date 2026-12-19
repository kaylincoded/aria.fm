package window

import (
	"errors"
	"sync/atomic"
	"testing"
)

// heldFailing answers ShuffleLibrary and SetAutoplay with a failure, once
// gate is closed.
type heldFailing struct {
	Backend
	gate chan struct{}
}

var errHeld = errors.New("held and failed")

func (b *heldFailing) ShuffleLibrary() error { holdOn(b.gate); return errHeld }
func (b *heldFailing) SetAutoplay(string) error {
	holdOn(b.gate)
	return errHeld
}

// A call one session made and that fails after it has ended toasts over
// nobody: not the sign-in stage, not the next account. In the 0.8.x app the
// toast is pushed from the signed-in tree's handlers, and signing out
// unmounts them; here `s.do`'s failure toast, and Preferences' with its
// revert, landed on whatever was up when the call came back. The EQ's
// save at the session's end (aria.fm-i24e.24, resetSession) is the ending
// session's too (aria.fm-i24e.33).
func TestAFailureAfterTheSessionEndedToastsOverNobody(t *testing.T) {
	for _, way := range signedOutBy {
		t.Run(way.name, func(t *testing.T) {
			s, tt, calls := eqOnPlayback(t)
			// Every answer that comes back through s.update is counted
			// once it has run on the main thread.
			var ran atomic.Int64
			post := s.update
			s.update = func(fn func()) { post(func() { fn(); ran.Add(1) }) }
			f := s.b.(*fixture)
			b := &heldFailing{Backend: s.b, gate: make(chan struct{})}
			s.b = b
			f.holdEQ, f.failSet = b.gate, true
			pickRock(t, tt, calls)
			// Three calls of this session, out on the wire: a shuffle
			// (s.do), Autoplay (prefsSave), and the EQ
			// change the session's end will save.
			s.update(func() {
				s.do("shuffle", "Could not shuffle", s.b.ShuffleLibrary)
				s.prefsSave("SetAutoplay", "Couldn't save setting", func() {},
					func() error { return s.b.SetAutoplay("off") })
				way.do(s)
			})
			if !settleUntil(tt, func() bool { return !s.acct.signedIn && !s.wasSignedIn }) {
				t.Fatalf("%s didn't end the session", way.name)
			}
			// The next account, with Preferences open.
			s.update(func() { s.acct.signedIn = true })
			settle(tt)
			s.update(func() { s.preferencesOpen = true })
			if !settleUntil(tt, func() bool { return s.prefs().loaded }) {
				t.Fatal("the next account's Preferences didn't load")
			}
			before := ran.Load()
			openGate(b.gate)
			if got := awaitEQ(t, calls); got != "set-eq:rock" {
				t.Fatalf("the session's end saved %q", got)
			}
			// The three failures land: each comes back through s.update.
			if !settleUntil(tt, func() bool { return ran.Load()-before >= 3 }) {
				t.Fatalf("only %d of the three failures came back", ran.Load()-before)
			}
			for _, msg := range []string{"Could not shuffle: held and failed", "Couldn't save setting: held and failed", "Couldn't save EQ: nope"} {
				if tt.HasText(msg) {
					t.Errorf("%q, from the session that ended, shows over the next one", msg)
				}
			}
		})
	}
}
