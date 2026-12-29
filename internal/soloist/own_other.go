//go:build !linux && !windows

package soloist

import (
	"fmt"
	"io"
	"os/exec"
	"sync"
	"syscall"
)

func hideWindow(*exec.Cmd) {}

// watch is told the number of each program started here, and ends those still
// running once its input closes. It keeps when each started, since a number
// can belong to another program by then.
const watch = `n=0
while read -r pid; do
	n=$((n+1))
	eval "pid$n=\$pid; at$n=\$(/bin/ps -o lstart= -p \"\$pid\")"
done
while [ "$n" -gt 0 ]; do
	eval "pid=\$pid$n; at=\$at$n"
	[ -n "$at" ] && [ "$(/bin/ps -o lstart= -p "$pid")" = "$at" ] && kill -KILL "$pid"
	n=$((n-1))
done`

// watcher is the one watch process. macOS has no way to tie a program to the
// one that started it, but it does close a pipe whose only writer is gone,
// however that went.
var watcher struct {
	sync.Mutex
	in io.WriteCloser
}

// startOwned starts cmd so that it ends with this process, however that
// ends. One that can't be tied to it runs all the same.
func startOwned(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	if err := own(cmd.Process.Pid); err != nil {
		log.Warn("it will outlive aria.fm if aria.fm is killed", "err", err)
	}
	return nil
}

func own(pid int) error {
	watcher.Lock()
	defer watcher.Unlock()
	if watcher.in != nil {
		if _, err := fmt.Fprintln(watcher.in, pid); err == nil {
			return nil
		}
		// Somebody ended it. What it was told of before is not told again.
		_ = watcher.in.Close()
		watcher.in = nil
	}
	sh := exec.Command("/bin/sh", "-c", watch)
	// A terminal's Ctrl+C is for aria.fm, and not for what outlives it.
	sh.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	in, err := sh.StdinPipe()
	if err != nil {
		return err
	}
	if err := sh.Start(); err != nil {
		return err
	}
	go func() { _ = sh.Wait() }()
	if _, err := fmt.Fprintln(in, pid); err != nil {
		return err
	}
	watcher.in = in
	return nil
}
