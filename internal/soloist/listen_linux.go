package soloist

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Port is where the service's apps on other devices hand it the sign-in,
// another at each start; 0 for not known (aria.fm-4u56).
func (p *Player) Port() int { return listening(p.pid) }

// listening is the TCP port process pid takes the network's connections on,
// 0 for none. Its other one, for its own ctl, is on loopback.
func listening(pid int) int {
	proc := filepath.Join("/proc", strconv.Itoa(pid))
	fds, err := os.ReadDir(filepath.Join(proc, "fd"))
	if err != nil {
		return 0
	}
	own := map[string]bool{}
	for _, fd := range fds {
		to, _ := os.Readlink(filepath.Join(proc, "fd", fd.Name()))
		if inode, ok := strings.CutPrefix(to, "socket:["); ok {
			own[strings.TrimSuffix(inode, "]")] = true
		}
	}
	for _, table := range []string{"tcp", "tcp6"} {
		raw, _ := os.ReadFile(filepath.Join(proc, "net", table))
		for line := range strings.Lines(string(raw)) {
			// sl local_address rem_address st … inode; 0A is listening.
			f := strings.Fields(line)
			if len(f) < 10 || f[3] != "0A" || !own[f[9]] {
				continue
			}
			at, port, _ := strings.Cut(f[1], ":")
			if strings.Trim(at, "0") != "" {
				continue
			}
			if n, err := strconv.ParseInt(port, 16, 32); err == nil {
				return int(n)
			}
		}
	}
	return 0
}
