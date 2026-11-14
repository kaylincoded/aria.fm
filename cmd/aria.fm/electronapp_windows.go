//go:build windows

package main

import (
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The Win32 side of electronapp.go. Chromium's process singleton on Windows
// is a message-only window of class Chrome_MessageWindow whose title is the
// profile directory (chrome/browser/process_singleton_win.cc); a second
// Chromium on the same profile finds the first through it. Reading that
// window is how the Electron aria.fm on this app's config directory is
// found, with certainty about which profile it has open.

var (
	user32             = windows.NewLazySystemDLL("user32.dll")
	procFindWindowExW  = user32.NewProc("FindWindowExW")
	procGetWindowTextW = user32.NewProc("GetWindowTextW")
	procPostMessageW   = user32.NewProc("PostMessageW")
)

const (
	// hwndMessage is HWND_MESSAGE, the parent of message-only windows.
	hwndMessage = ^uintptr(2)
	wmClose     = 0x0010
	// chromiumSingleton and chromiumWindow are the window classes of the
	// singleton and of a browser window (Chrome_WidgetWin_0 is a hidden
	// helper; an app's windows are _1).
	chromiumSingleton = "Chrome_MessageWindow"
	chromiumWindow    = "Chrome_WidgetWin_1"
)

type win32Peer struct{}

func systemElectronPeer() electronPeer { return win32Peer{} }

func init() {
	// The sweep's answer to "is the profile in use" on Windows.
	profileHeldOpen = func(dir string) bool { return singletonWindow(dir) != 0 }
}

// singletonWindow returns the Chromium singleton window whose profile is
// dir, or 0.
func singletonWindow(dir string) windows.HWND {
	class, err := windows.UTF16PtrFromString(chromiumSingleton)
	if err != nil {
		return 0
	}
	var h uintptr
	// A machine has one such window per running Chromium profile; the
	// bound is against a list that does not end.
	for range 4096 {
		h, _, _ = procFindWindowExW.Call(hwndMessage, h, uintptr(unsafe.Pointer(class)), 0)
		if h == 0 {
			return 0
		}
		var title [1024]uint16
		n, _, _ := procGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
		if n > 0 && sameWindowsPath(windows.UTF16ToString(title[:n]), dir) {
			return windows.HWND(h)
		}
	}
	return 0
}

func (win32Peer) profileOwner(dir string) (runningApp, bool) {
	h := singletonWindow(dir)
	if h == 0 {
		return runningApp{}, false
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(h, &pid); err != nil || pid == 0 {
		return runningApp{}, false
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return runningApp{}, false
	}
	defer func() { _ = windows.CloseHandle(proc) }()
	var image [windows.MAX_LONG_PATH]uint16
	size := uint32(len(image))
	if err := windows.QueryFullProcessImageName(proc, 0, &image[0], &size); err != nil || size == 0 {
		return runningApp{}, false
	}
	return runningApp{pid: int(pid), image: windows.UTF16ToString(image[:size])}, true
}

func (win32Peer) isFile(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.Mode().IsRegular()
}

// askToClose posts WM_CLOSE to the visible browser windows of pid: what
// the window's own close button sends. Posted, not sent, so a window that
// does not answer cannot hold this process.
func (win32Peer) askToClose(pid int) int {
	asked := 0
	cb := windows.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
		var owner uint32
		if _, err := windows.GetWindowThreadProcessId(h, &owner); err != nil || int(owner) != pid {
			return 1
		}
		if !windows.IsWindowVisible(h) {
			return 1
		}
		var class [64]uint16
		n, err := windows.GetClassName(h, &class[0], int32(len(class)))
		if err != nil || windows.UTF16ToString(class[:n]) != chromiumWindow {
			return 1
		}
		if ok, _, _ := procPostMessageW.Call(uintptr(h), wmClose, 0, 0); ok != 0 {
			asked++
		}
		return 1
	})
	_ = windows.EnumWindows(cb, nil)
	return asked
}

func (win32Peer) exited(pid int, d time.Duration) bool {
	proc, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		// No such process any more is the answer wanted; a process that
		// may not be waited on is not known to have gone.
		return err == windows.ERROR_INVALID_PARAMETER
	}
	defer func() { _ = windows.CloseHandle(proc) }()
	event, err := windows.WaitForSingleObject(proc, uint32(d/time.Millisecond))
	return err == nil && event == windows.WAIT_OBJECT_0
}
