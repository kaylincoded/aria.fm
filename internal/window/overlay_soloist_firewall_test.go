package window

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"aria.fm/app"
	"aria.fm/internal/firewall"
)

const wallTitle = "Your firewall is blocking other devices"

func walled(open bool) *app.SoloistFirewall {
	return &app.SoloistFirewall{Port: 37859, Nets: []netip.Prefix{netip.MustParsePrefix("172.16.0.0/24")}, Open: open}
}

// firstStep checks how the one line that says where to open the app ends.
func (r *soloistRig) firstStep(t *testing.T, end string) {
	t.Helper()
	if !slices.ContainsFunc(r.tt.Texts(), func(line string) bool {
		return strings.HasPrefix(line, "Open the ") && strings.HasSuffix(line, " "+end)
	}) {
		t.Errorf("no first step ending %q", end)
	}
}

func TestTheSetupSaysWhenTheFirewallIsInTheWay(t *testing.T) {
	r := newSoloistRig(t, app.AccountRefused{Soloist: true})
	r.at(app.SoloistPairing, func(st *app.SoloistState) { st.PhoneOnly = true })
	if r.tt.HasText(wallTitle) {
		t.Fatal("a firewall is spoken of with none in the way")
	}
	r.at(app.SoloistPairing, func(st *app.SoloistState) { st.PhoneOnly, st.Firewall = true, walled(false) })
	r.wants(t, wallTitle, "Allow on this network", "Copy command")
	r.firstStep(t, "app on your phone or another computer. It has to be on the same network and signed in to the same account.")
	shot(t, r.tt, "soloist-firewall-blocked")

	tap(t, r.tt, "Allow on this network")
	eventually(t, r.tt, "it is asked for", r.told("allow-soloist"))
	r.at(app.SoloistPairing, func(st *app.SoloistState) { st.PhoneOnly, st.Firewall = true, walled(true) })
	r.wants(t, "Other devices can reach Soloist now")
	if r.tt.HasText(wallTitle) {
		t.Error("it is still said to be in the way")
	}
	shot(t, r.tt, "soloist-firewall-open")
	r.at(app.SoloistReady, nil)
	if r.tt.HasText("Copy the command to remove it") {
		t.Error("a rule to remove, with none made")
	}
}

func TestAComputerWithTheDesktopAppStillStartsThere(t *testing.T) {
	r := newSoloistRig(t, app.AccountRefused{Soloist: true})
	r.at(app.SoloistPairing, func(st *app.SoloistState) { st.Firewall = walled(false) })
	r.wants(t, wallTitle)
	r.firstStep(t, "desktop app on this computer, signed in to the same account.")
	shot(t, r.tt, "soloist-firewall-desktop")
}

func TestAPasswordNotGivenIsSaid(t *testing.T) {
	r := newSoloistRig(t, app.AccountRefused{Soloist: true})
	r.at(app.SoloistPairing, func(st *app.SoloistState) { st.PhoneOnly, st.Firewall = true, walled(false) })
	seen := []string{}
	for _, err := range []error{firewall.ErrDeclined, firewall.ErrCannotAsk, errors.New("no")} {
		handled(r.s, r.tt, func() { r.s.b.(*fixture).soloWallErr = err })
		tap(t, r.tt, "Allow on this network")
		says := (&soloistWall{wallErr: err}).wallSays()
		eventually(t, r.tt, says, func() bool { return r.tt.HasText(says) })
		if slices.Contains(seen, says) {
			t.Errorf("%v says what another did", err)
		}
		seen = append(seen, says)
	}
	shot(t, r.tt, "soloist-firewall-failed")
}

func TestTheCopiedRuleCanBeTakenBack(t *testing.T) {
	r := newSoloistRig(t, app.AccountRefused{Soloist: true})
	r.at(app.SoloistPairing, func(st *app.SoloistState) { st.PhoneOnly, st.Firewall = true, walled(false) })
	tap(t, r.tt, "Copy command")
	if got := r.tt.Clipboard(); got != "sudo ufw allow from 172.16.0.0/24 to any port 37859 proto tcp" {
		t.Errorf("copied %q", got)
	}
	r.at(app.SoloistReady, nil)
	shot(t, r.tt, "soloist-firewall-undo")
	tap(t, r.tt, "Copy the command to remove it")
	if got := r.tt.Clipboard(); got != "sudo ufw delete allow from 172.16.0.0/24 to any port 37859 proto tcp" {
		t.Errorf("copied %q", got)
	}
}
