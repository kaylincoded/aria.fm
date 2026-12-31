package soloist

import (
	"net"
	"os"
	"testing"
)

func TestThePortTheNetworkReachesIsFound(t *testing.T) {
	own, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = own.Close() }()
	if got := listening(os.Getpid()); got != 0 {
		t.Errorf("a loopback port counts: %d", got)
	}
	for _, network := range []string{"tcp4", "tcp"} {
		l, err := net.Listen(network, ":0")
		if err != nil {
			t.Fatal(err)
		}
		if got, want := listening(os.Getpid()), l.Addr().(*net.TCPAddr).Port; got != want {
			t.Errorf("%s: %d, want %d", network, got, want)
		}
		_ = l.Close()
	}
	if got := listening(-1); got != 0 {
		t.Errorf("no process: %d", got)
	}
}
