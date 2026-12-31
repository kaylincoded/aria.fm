package firewall

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// Blocked is the networks this computer is on that its firewall keeps from
// port, none when it lets them in or there is no telling.
func Blocked(port int) []netip.Prefix {
	read := func(name string) string { b, _ := os.ReadFile(name); return string(b) }
	if !ufwOn(read("/etc/ufw/ufw.conf"), read("/etc/default/ufw")) {
		return nil
	}
	rules, err := os.ReadFile("/etc/ufw/user.rules")
	if err != nil {
		return nil // for root only on some systems: there is no telling
	}
	var out []netip.Prefix
	for _, n := range networks() {
		if ufwKeepsOut(string(rules), n, port) {
			out = append(out, n.Prefix)
		}
	}
	return out
}

// networks is the IPv4 networks of the computer's own adapters: what a phone
// is on. Those of containers, virtual machines and VPNs have no device.
func networks() []Network {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []Network
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 {
			continue
		}
		if _, err := os.Stat(filepath.Join("/sys/class/net", i.Name, "device")); err != nil {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().Is4() && !p.Addr().IsLinkLocalUnicast() {
				out = append(out, Network{Iface: i.Name, Prefix: p.Masked()})
			}
		}
	}
	return out
}

// opener runs as root. It lets the networks in $1 reach the port in $2 until
// its input closes, which it does with aria.fm however that ends, and for
// half an hour at most. The rule goes to the running firewall and into no
// file, so a restart ends it as well.
const opener = `
rule() { iptables -w "$1" ufw-user-input -p tcp -s "$nets" --dport "$port" -m comment --comment aria.fm -j ACCEPT; }
nets=$1 port=$2
trap 'rule -D 2>/dev/null' EXIT
trap 'exit 1' HUP INT TERM
rule -I || exit 3
echo open
timeout 1800 cat >/dev/null
exit 0
`

// Open lets nets reach port, asking for the password, and returns once they
// can. shut ends it; done closes when it has ended, by itself or not.
func Open(nets []netip.Prefix, port int) (shut func(), done <-chan struct{}, err error) {
	return open([]string{"pkexec", "--disable-internal-agent", "/bin/sh"}, nets, port)
}

func open(sh []string, nets []netip.Prefix, port int) (func(), <-chan struct{}, error) {
	list := make([]string, len(nets))
	for i, n := range nets {
		list[i] = n.String()
	}
	if len(list) == 0 || port < 1 || port > 65535 {
		return nil, nil, fmt.Errorf("firewall: nothing to open (%v, %d)", nets, port)
	}
	cmd := exec.Command(sh[0], append(sh[1:], "-c", opener, "aria.fm", strings.Join(list, ","), strconv.Itoa(port))...)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	var said strings.Builder
	cmd.Stderr = &said
	if err := cmd.Start(); err != nil {
		return nil, nil, errors.Join(ErrCannotAsk, err)
	}
	line, _ := bufio.NewReader(out).ReadString('\n')
	if strings.TrimSpace(line) != "open" {
		_ = in.Close()
		err := cmd.Wait()
		switch cmd.ProcessState.ExitCode() {
		case 126:
			return nil, nil, ErrDeclined
		case 127:
			return nil, nil, fmt.Errorf("%w: %.200s", ErrCannotAsk, strings.TrimSpace(said.String()))
		}
		return nil, nil, fmt.Errorf("firewall: not opened (%v): %.200s", err, strings.TrimSpace(said.String()))
	}
	ended := make(chan struct{})
	go func() { _ = cmd.Wait(); close(ended) }()
	return sync.OnceFunc(func() { _ = in.Close() }), ended, nil
}
