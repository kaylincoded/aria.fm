package main

import (
	"log"
	"os"
	"os/exec"
)

// restartNow is what "Restart now" runs (lib/shellRestart's restartShell,
// Electron's app:restart). Everywhere but under an AppImage that is MyGo's
// Relaunch, given as relaunch.
//
// Relaunch starts the executable the process began from. Under an AppImage
// that is the old binary inside the old, still mounted squashfs, so after an
// update the version just replaced came back up and offered the same update
// again (aria.fm-i24e.19.11). There, with image the .AppImage file the
// process runs from (app.RunningAppImage), the app quits as usual and the
// last step of quitting starts that file, which the update renamed the new
// version over. Last, because OnQuit listeners run in the order they were
// added: the single-instance lock is released and the backend shut down
// before the new instance asks for either.
func restartNow(image string, relaunch func(), onQuit func(func()), quit func(), start func(string, []string) error) func() {
	if image == "" {
		return relaunch
	}
	asked := false
	return func() {
		if !asked {
			asked = true
			onQuit(func() {
				if err := start(image, os.Args[1:]); err != nil {
					log.Printf("native: restart %s: %v", image, err)
				}
			})
		}
		quit()
	}
}

// startProcess starts path beside this process and lets it go, as MyGo's
// relaunch does: same working directory and environment, the same stdout
// and stderr, and nothing else this process was handed.
func startProcess(path string, args []string) error {
	keepInheritedFromChildren()
	cmd := exec.Command(path, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
