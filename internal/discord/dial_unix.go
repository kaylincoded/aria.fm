//go:build !windows

package discord

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// socketDirs are where the desktop client puts its socket: the runtime and
// temp directories, and inside them the folders the Flatpak and Snap
// packages of Discord use. macOS's per-user temp directory is $TMPDIR.
func socketDirs() []string {
	var roots []string
	for _, env := range []string{"XDG_RUNTIME_DIR", "TMPDIR", "TMP", "TEMP"} {
		if v := os.Getenv(env); v != "" {
			roots = append(roots, v)
		}
	}
	roots = append(roots, "/tmp")
	var dirs []string
	seen := map[string]bool{}
	for _, r := range roots {
		for _, sub := range []string{"", "app/com.discordapp.Discord", "app/com.discordapp.DiscordCanary", "snap.discord", "snap.discord-canary"} {
			d := filepath.Join(r, sub)
			if !seen[d] {
				seen[d] = true
				dirs = append(dirs, d)
			}
		}
	}
	return dirs
}

// errNoDiscord is no socket answering: Discord is not running.
var errNoDiscord = errors.New("discord: not running")

// dialIn tries discord-ipc-0 to 9 in each directory, in order.
func dialIn(dirs []string) (io.ReadWriteCloser, error) {
	for _, d := range dirs {
		for i := range 10 {
			p := filepath.Join(d, "discord-ipc-"+strconv.Itoa(i))
			if _, err := os.Stat(p); err != nil {
				continue
			}
			c, err := net.DialTimeout("unix", p, 2*time.Second)
			if err == nil {
				return c, nil
			}
		}
	}
	return nil, errNoDiscord
}

func dial() (io.ReadWriteCloser, error) { return dialIn(socketDirs()) }
