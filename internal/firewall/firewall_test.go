package firewall

import (
	_ "embed"
	"net/netip"
	"testing"
)

// rules is a real user.rules, of a laptop whose Soloist nothing on the
// network could reach.
//
//go:embed testdata/user.rules
var rules string

var home = Network{Iface: "wlan0", Prefix: netip.MustParsePrefix("172.16.0.0/24")}

func TestARealRuleFileKeepsThePortShut(t *testing.T) {
	if !ufwKeepsOut(rules, home, 37859) {
		t.Error("port 37859 counts as open")
	}
	for _, open := range []int{53317, 22} {
		if ufwKeepsOut(rules, home, open) {
			t.Errorf("port %d counts as shut", open)
		}
	}
	// Open for UDP, to Docker's address only.
	if !ufwKeepsOut(rules, home, 53) {
		t.Error("port 53 counts as open")
	}
}

func TestARuleThatFitsDecides(t *testing.T) {
	for _, c := range []struct {
		name, tuple string
		out         bool
	}{
		{"the port", "allow tcp 37859 0.0.0.0/0 any 0.0.0.0/0 in", false},
		{"any protocol", "allow any 37859 0.0.0.0/0 any 0.0.0.0/0 in", false},
		{"every port, from home", "allow any any 0.0.0.0/0 any 172.16.0.0/24 in", false},
		{"from one device of it", "allow tcp 37859 0.0.0.0/0 any 172.16.0.112 in", false},
		{"with a comment", "allow tcp 37859 0.0.0.0/0 any 0.0.0.0/0 in comment=61", false},
		{"logged", "allow_log tcp 37859 0.0.0.0/0 any 0.0.0.0/0 in", false},
		{"limited", "limit tcp 37859 0.0.0.0/0 any 0.0.0.0/0 in", false},
		{"a range", "allow tcp 30000:40000 0.0.0.0/0 any 0.0.0.0/0 in", false},
		{"a list", "allow tcp 80,37859 0.0.0.0/0 any 0.0.0.0/0 in", false},
		{"on this adapter", "allow tcp 37859 0.0.0.0/0 any 0.0.0.0/0 in_wlan0", false},
		{"an app's", "allow tcp 37859 0.0.0.0/0 any 0.0.0.0/0 Soloist - in", false},

		{"another port", "allow tcp 37860 0.0.0.0/0 any 0.0.0.0/0 in", true},
		{"another range", "allow tcp 1000:2000 0.0.0.0/0 any 0.0.0.0/0 in", true},
		{"UDP", "allow udp 37859 0.0.0.0/0 any 0.0.0.0/0 in", true},
		{"from elsewhere", "allow tcp 37859 0.0.0.0/0 any 10.0.0.0/8 in", true},
		{"to elsewhere", "allow tcp 37859 172.17.0.1 any 0.0.0.0/0 in", true},
		{"on another adapter", "allow tcp 37859 0.0.0.0/0 any 0.0.0.0/0 in_eth0", true},
		{"going out", "allow tcp 37859 0.0.0.0/0 any 0.0.0.0/0 out", true},
		{"routed", "route:allow tcp 37859 0.0.0.0/0 any 0.0.0.0/0 in", true},
		{"turned away", "deny tcp 37859 0.0.0.0/0 any 0.0.0.0/0 in", true},
	} {
		if got := ufwKeepsOut("### tuple ### "+c.tuple+"\n", home, 37859); got != c.out {
			t.Errorf("%s: kept out %v, want %v", c.name, got, c.out)
		}
	}
	both := "### tuple ### deny tcp 37859 0.0.0.0/0 any 0.0.0.0/0 in\n### tuple ### allow tcp 37859 0.0.0.0/0 any 0.0.0.0/0 in\n"
	if !ufwKeepsOut(both, home, 37859) {
		t.Error("a later rule won over an earlier one")
	}
}

func TestOnlyAFirewallThatIsOnKeepsAnythingOut(t *testing.T) {
	for _, c := range []struct {
		conf, defaults string
		on             bool
	}{
		{"# x\nENABLED=yes\nLOGLEVEL=low\n", "IPV6=yes\nDEFAULT_INPUT_POLICY=\"DROP\"\n", true},
		{"ENABLED=yes", "DEFAULT_INPUT_POLICY=\"REJECT\"", true},
		{"ENABLED=no", "DEFAULT_INPUT_POLICY=\"DROP\"", false},
		{"ENABLED=yes", "DEFAULT_INPUT_POLICY=\"ACCEPT\"", false},
		{"", "", false},
	} {
		if got := ufwOn(c.conf, c.defaults); got != c.on {
			t.Errorf("%q, %q: on %v", c.conf, c.defaults, got)
		}
	}
}

func TestTheCommandsUndoEachOther(t *testing.T) {
	nets := []netip.Prefix{home.Prefix}
	if got := Command(nets, 37859); got != "sudo ufw allow from 172.16.0.0/24 to any port 37859 proto tcp" {
		t.Error(got)
	}
	if got := UndoCommand(nets, 37859); got != "sudo ufw delete allow from 172.16.0.0/24 to any port 37859 proto tcp" {
		t.Error(got)
	}
}
