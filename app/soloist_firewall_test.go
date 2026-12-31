package app

import (
	"net/netip"
	"sync"
	"testing"

	"aria.fm/internal/firewall"
	"aria.fm/internal/soloist"
)

type fakeWall struct {
	mu           sync.Mutex
	nets         []netip.Prefix
	err          error
	opened, shut int
	done         chan struct{}
	during       func()
}

func (f *fakeWall) use(a *App) {
	a.firewall = firewalls{
		blocked: func(int) []netip.Prefix { f.mu.Lock(); defer f.mu.Unlock(); return f.nets },
		open: func([]netip.Prefix, int) (func(), <-chan struct{}, error) {
			if f.during != nil {
				f.during()
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.err != nil {
				return nil, nil, f.err
			}
			f.opened++
			done := make(chan struct{})
			f.done = done
			return sync.OnceFunc(func() { f.mu.Lock(); f.shut++; f.mu.Unlock(); close(done) }), done, nil
		},
	}
}

func (f *fakeWall) counts() [2]int { f.mu.Lock(); defer f.mu.Unlock(); return [2]int{f.opened, f.shut} }

func pairingBehindAWall(t *testing.T) (*soloRig, *fakeWall) {
	r, w := newSoloRig(t), &fakeWall{nets: []netip.Prefix{netip.MustParsePrefix("172.16.0.0/24")}}
	w.use(r.a)
	r.a.onSoloist(r.solo, soloist.Status{})
	return r, w
}

func TestAFirewallInTheWayIsSaidWhileSoloistWaits(t *testing.T) {
	r, w := pairingBehindAWall(t)
	r.a.lookAtFirewall(0) // not listening yet
	if r.a.Soloist().Firewall != nil {
		t.Fatal("a firewall before there is a port")
	}
	r.a.lookAtFirewall(37859)
	if got := r.a.Soloist().Firewall; got == nil || got.Port != 37859 || got.Open {
		t.Fatalf("the firewall: %+v", got)
	}
	// Soloist saying again that it waits does not hide it.
	r.a.onSoloist(r.solo, soloist.Status{Volume: 3})
	if r.a.Soloist().Firewall == nil {
		t.Error("it was forgotten")
	}
	// The listener's own rule, from a terminal.
	w.mu.Lock()
	w.nets = nil
	w.mu.Unlock()
	r.a.lookAtFirewall(37859)
	if r.a.Soloist().Firewall != nil {
		t.Error("still in the way once it lets them in")
	}
}

func TestTheFirewallOpensForTheSetupOnly(t *testing.T) {
	r, w := pairingBehindAWall(t)
	r.a.lookAtFirewall(37859)
	if err := r.a.AllowSoloist(); err != nil {
		t.Fatal(err)
	}
	// Its files still say it is shut: the opening is not in them.
	r.a.lookAtFirewall(37859)
	if got := r.a.Soloist().Firewall; got == nil || !got.Open {
		t.Fatalf("not open: %+v", got)
	}
	r.signedIn("a")
	if got := w.counts(); got != [2]int{1, 1} {
		t.Errorf("opened and shut %v times once Soloist was chosen", got)
	}
	if r.a.Soloist().Firewall != nil {
		t.Error("the firewall is still spoken of")
	}
}

func TestTheFirewallShutsWithSoloist(t *testing.T) {
	r, w := pairingBehindAWall(t)
	r.a.lookAtFirewall(37859)
	_ = r.a.AllowSoloist()
	r.a.stopSoloist()
	if got := w.counts(); got != [2]int{1, 1} {
		t.Errorf("opened and shut %v times", got)
	}
}

func TestAPasswordGivenTooLateOpensNothingForLong(t *testing.T) {
	r, w := pairingBehindAWall(t)
	r.a.lookAtFirewall(37859)
	w.during = func() { r.signedIn("a") }
	if err := r.a.AllowSoloist(); err != nil {
		t.Fatal(err)
	}
	if got := w.counts(); got != [2]int{1, 1} {
		t.Errorf("opened and shut %v times", got)
	}
}

func TestAnOpeningThatEndsByItselfIsSaidAgain(t *testing.T) {
	r, w := pairingBehindAWall(t)
	r.a.lookAtFirewall(37859)
	_ = r.a.AllowSoloist()
	close(w.done)
	soon(t, "it is in the way again", func() bool {
		r.a.lookAtFirewall(37859)
		f := r.a.Soloist().Firewall
		return f != nil && !f.Open
	})
}

func TestADeclinedPasswordChangesNothing(t *testing.T) {
	r, w := pairingBehindAWall(t)
	r.a.lookAtFirewall(37859)
	w.err = firewall.ErrDeclined
	if err := r.a.AllowSoloist(); err != firewall.ErrDeclined {
		t.Error(err)
	}
	if got := r.a.Soloist().Firewall; got == nil || got.Open {
		t.Errorf("the firewall: %+v", got)
	}
}

func TestOnlySomeComputersNeedAnotherDevice(t *testing.T) {
	for at, want := range map[[2]string]bool{{"linux", "arm64"}: true, {"linux", "amd64"}: false, {"darwin", "arm64"}: false, {"windows", "arm64"}: false} {
		if phoneOnly(at[0], at[1]) != want {
			t.Errorf("%v: %v", at, !want)
		}
	}
}
