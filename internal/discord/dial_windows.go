//go:build windows

package discord

import (
	"errors"
	"io"
	"os"
	"strconv"
)

// errNoDiscord is no pipe answering: Discord is not running.
var errNoDiscord = errors.New("discord: not running")

// dial opens the desktop client's named pipe, \\.\pipe\discord-ipc-0 to 9.
// os.OpenFile opens a named pipe as a file, which keeps this cgo-free; the
// connection is used by one goroutine, a request and then its answer, so
// the pipe's synchronous I/O is never asked to read and write at once.
func dial() (io.ReadWriteCloser, error) {
	for i := range 10 {
		f, err := os.OpenFile(`\\.\pipe\discord-ipc-`+strconv.Itoa(i), os.O_RDWR, 0)
		if err == nil {
			return f, nil
		}
	}
	return nil, errNoDiscord
}
