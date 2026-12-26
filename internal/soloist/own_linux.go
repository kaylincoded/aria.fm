package soloist

import (
	"os/exec"
	"runtime"
	"sync"
	"syscall"
)

func hideWindow(*exec.Cmd) {}

type starting struct {
	cmd *exec.Cmd
	err chan error
}

// starter starts every child from one thread that never ends: the kernel
// kills a child with Pdeathsig when the thread that started it goes, not the
// process.
var starter = sync.OnceValue(func() chan starting {
	c := make(chan starting)
	go func() {
		runtime.LockOSThread()
		for s := range c {
			s.err <- s.cmd.Start()
		}
	}()
	return c
})

// startOwned starts cmd so that it ends with this process, however that
// ends.
func startOwned(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	s := starting{cmd, make(chan error, 1)}
	starter() <- s
	return <-s.err
}
