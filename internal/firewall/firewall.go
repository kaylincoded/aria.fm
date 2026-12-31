// Package firewall says whether this computer's firewall keeps the rest of
// the network from a port, and opens one for a while when the listener asks
// (aria.fm-4u56). It knows ufw, on Linux; for anything else it says that it
// does not know, never that all is well.
package firewall

import (
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// ErrDeclined is the password prompt being closed.
var ErrDeclined = errors.New("firewall: the password was not given")

// ErrCannotAsk is a system with nothing to ask for the password with, or a
// listener who may not change the firewall.
var ErrCannotAsk = errors.New("firewall: no way to ask for the password")

// Network is a network this computer is on.
type Network struct {
	Iface  string
	Prefix netip.Prefix
}

// Command is what opens port to nets for good, for a terminal.
func Command(nets []netip.Prefix, port int) string { return commands("allow", nets, port) }

// UndoCommand takes back what Command did.
func UndoCommand(nets []netip.Prefix, port int) string { return commands("delete allow", nets, port) }

func commands(verb string, nets []netip.Prefix, port int) string {
	all := make([]string, len(nets))
	for i, n := range nets {
		all[i] = fmt.Sprintf("sudo ufw %s from %s to any port %d proto tcp", verb, n, port)
	}
	return strings.Join(all, " && ")
}

// ufwOn is whether ufw's own settings have it on and turning away what no
// rule lets in.
func ufwOn(conf, defaults string) bool {
	in := strings.ToUpper(setting(defaults, "DEFAULT_INPUT_POLICY"))
	return strings.EqualFold(setting(conf, "ENABLED"), "yes") && (in == "DROP" || in == "REJECT")
}

func setting(file, name string) string {
	for line := range strings.Lines(file) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), name+"="); ok {
			return strings.Trim(v, `"' `)
		}
	}
	return ""
}

// ufwKeepsOut is whether ufw, on, keeps TCP from n away from port, by the
// listener's rules. The first that fits counts, as it does for ufw. A rule
// that lets in only part of n counts as letting it in: the listener chose
// who may.
func ufwKeepsOut(rules string, n Network, port int) bool {
	for line := range strings.Lines(rules) {
		t, ok := strings.CutPrefix(strings.TrimSpace(line), "### tuple ###")
		if !ok {
			continue
		}
		// action protocol port to-address from-port from-address
		// [to-app from-app] direction [comment=…]; see ufw's parser.
		f := strings.Fields(t)
		if len(f) > 0 && strings.HasPrefix(f[len(f)-1], "comment=") {
			f = f[:len(f)-1]
		}
		if len(f) != 7 && len(f) != 9 || f[1] != "tcp" && f[1] != "any" || f[4] != "any" {
			continue
		}
		way, iface, one := strings.Cut(f[len(f)-1], "_")
		if way != "in" || one && iface != n.Iface || !portIn(f[2], port) || !meets(f[5], n.Prefix) {
			continue
		}
		if to, err := netip.ParsePrefix(f[3]); f[3] != "any" && (err != nil || to.Bits() != 0) && !meets(f[3], n.Prefix) {
			continue
		}
		action, _, _ := strings.Cut(f[0], "_") // allow_log
		return action != "allow" && action != "limit"
	}
	return true
}

// portIn reads a rule's ports: any, one, a range (1000:2000) or a list.
func portIn(ports string, port int) bool {
	if ports == "any" {
		return true
	}
	for p := range strings.SplitSeq(ports, ",") {
		from, to, ranged := strings.Cut(p, ":")
		if !ranged {
			to = from
		}
		a, errA := strconv.Atoi(from)
		b, errB := strconv.Atoi(to)
		if errA == nil && errB == nil && a <= port && port <= b {
			return true
		}
	}
	return false
}

// meets is whether a rule's address and n have one in common.
func meets(address string, n netip.Prefix) bool {
	if address == "any" {
		return true
	}
	if p, err := netip.ParsePrefix(address); err == nil {
		return p.Overlaps(n)
	}
	a, err := netip.ParseAddr(address)
	return err == nil && n.Contains(a)
}
