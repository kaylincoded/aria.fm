package soloist

import (
	"fmt"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const createNoWindow = 0x08000000

func hideWindow(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow} }

// job holds every program started here, and Windows ends them all when its
// one handle closes. Nothing closes it: this process ending does, however it
// ends.
var job = sync.OnceValues(func() (windows.Handle, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		_ = windows.CloseHandle(h)
		return 0, err
	}
	return h, nil
})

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
	j, err := job()
	if err != nil {
		return fmt.Errorf("job: %w", err)
	}
	// The number is still this program's: cmd holds a handle to it.
	p, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	defer func() { _ = windows.CloseHandle(p) }()
	if err := windows.AssignProcessToJobObject(j, p); err != nil {
		return fmt.Errorf("assign: %w", err)
	}
	return nil
}
