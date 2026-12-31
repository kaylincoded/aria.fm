package firewall

import (
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// standIn has the opener run with an iptables that writes down what it is
// told instead of doing it, and exits with status.
func standIn(t *testing.T, status string) (told func() string) {
	dir := t.TempDir()
	log := filepath.Join(dir, "told")
	if err := os.WriteFile(filepath.Join(dir, "iptables"), []byte("#!/bin/sh\necho \"$*\" >> "+log+"\nexit "+status+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return func() string { b, _ := os.ReadFile(log); return string(b) }
}

func TestAnOpenedPortShutsWhenLetGo(t *testing.T) {
	told := standIn(t, "0")
	nets := []netip.Prefix{home.Prefix, netip.MustParsePrefix("10.0.0.0/8")}
	shut, done, err := open([]string{"/bin/sh"}, nets, 37859)
	if err != nil {
		t.Fatal(err)
	}
	rule := " ufw-user-input -p tcp -s 172.16.0.0/24,10.0.0.0/8 --dport 37859 -m comment --comment aria.fm -j ACCEPT\n"
	if got := told(); got != "-w -I"+rule {
		t.Fatalf("opened with %q", got)
	}
	select {
	case <-done:
		t.Fatal("it ended by itself")
	case <-time.After(100 * time.Millisecond):
	}
	shut()
	shut()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("it never ended")
	}
	if got := told(); got != "-w -I"+rule+"-w -D"+rule {
		t.Errorf("told %q", got)
	}
}

func TestAPortThatDidNotOpenSaysWhy(t *testing.T) {
	standIn(t, "1")
	if _, _, err := open([]string{"/bin/sh"}, []netip.Prefix{home.Prefix}, 1); err == nil || errors.Is(err, ErrDeclined) || errors.Is(err, ErrCannotAsk) {
		t.Errorf("a firewall that refused: %v", err)
	}
	for code, want := range map[string]error{"126": ErrDeclined, "127": ErrCannotAsk} {
		if _, _, err := open([]string{"/bin/sh", "-c", "exit " + code}, []netip.Prefix{home.Prefix}, 1); !errors.Is(err, want) {
			t.Errorf("exit %s: %v", code, err)
		}
	}
	if _, _, err := open([]string{"/no/such"}, []netip.Prefix{home.Prefix}, 1); !errors.Is(err, ErrCannotAsk) {
		t.Errorf("no pkexec: %v", err)
	}
	if _, _, err := open([]string{"/bin/sh"}, nil, 1); err == nil || !strings.Contains(err.Error(), "nothing") {
		t.Errorf("no network: %v", err)
	}
}
