package platform

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// restartRig stands in for MyGo's quit sequence: OnQuit listeners run, in
// the order they were added, when the app quits.
type restartRig struct {
	relaunched int
	quits      int
	hooks      []func()
	started    [][]string
}

func (r *restartRig) restart(image string) func() {
	return RestartNow(image,
		func() { r.relaunched++ },
		func(fn func()) { r.hooks = append(r.hooks, fn) },
		func() { r.quits++ },
		func(path string, args []string) error {
			r.started = append(r.started, append([]string{path}, args...))
			return nil
		})
}

func (r *restartRig) runQuit() {
	for _, fn := range r.hooks {
		fn()
	}
}

// "Restart now" after an AppImage update must start the .AppImage file,
// which the update renamed the new version over. MyGo's Relaunch starts the
// executable the process began from: the old binary in the old, still
// mounted squashfs, which came back up and offered the same update again
// (aria.fm-i24e.19.11).
func TestRestartUnderAnAppImageStartsTheAppImage(t *testing.T) {
	const image = "/home/listener/Applications/aria.fm-0.9.0.AppImage"
	var r restartRig
	restart := r.restart(image)
	restart()
	if r.relaunched != 0 {
		t.Fatalf("Restart now went to MyGo's Relaunch, which starts the old executable inside the old mount, not %s", image)
	}
	if r.quits != 1 || len(r.hooks) != 1 {
		t.Fatalf("after Restart now: %d quits, %d quit hooks; want the app quitting with one hook", r.quits, len(r.hooks))
	}
	if len(r.started) != 0 {
		t.Fatalf("the new instance started before the quit sequence ran: it would meet the single-instance lock and the Connect device still held")
	}
	r.runQuit()
	want := append([]string{image}, os.Args[1:]...)
	if len(r.started) != 1 || !slices.Equal(r.started[0], want) {
		t.Errorf("started %q, want %q", r.started, want)
	}
	// A second click while the app is quitting must not start it twice.
	restart()
	if len(r.hooks) != 1 {
		t.Errorf("a second click added a second start: %d hooks", len(r.hooks))
	}
}

// Everywhere else it is MyGo's Relaunch, as before.
func TestRestartOutsideAnAppImageIsRelaunch(t *testing.T) {
	var r restartRig
	r.restart("")()
	if r.relaunched != 1 || r.quits != 0 || len(r.hooks) != 0 {
		t.Errorf("relaunched %d, quits %d, hooks %d; want MyGo's Relaunch alone", r.relaunched, r.quits, len(r.hooks))
	}
}

// StartProcess starts the file it is given, with the arguments, and does
// not wait for it. The child gets none of the descriptors this process was
// handed: under an AppImage one of them is the pipe holding the old
// version's mount open.
func TestStartProcess(t *testing.T) {
	if marker := os.Getenv("ARIA_TEST_START_MARKER"); marker != "" {
		report := "started"
		if fd := os.Getenv("ARIA_TEST_INHERITED_FD"); fd != "" {
			if _, err := os.Stat("/proc/self/fd/" + fd); err == nil {
				report += ", and inherited fd " + fd
			}
		}
		_ = os.WriteFile(marker, []byte(report), 0o644)
		return
	}
	leakDescriptor(t)
	if err := StartProcess(filepath.Join(t.TempDir(), "missing"), nil); err == nil {
		t.Error("starting a missing file reported success")
	}
	marker := filepath.Join(t.TempDir(), "marker")
	t.Setenv("ARIA_TEST_START_MARKER", marker)
	if err := StartProcess(os.Args[0], []string{"-test.run", "^TestStartProcess$"}); err != nil {
		t.Fatal(err)
	}
	for range 200 {
		if got, _ := os.ReadFile(marker); len(got) > 0 {
			if string(got) != "started" {
				t.Errorf("the started process reports %q, want it started with only the standard descriptors", got)
			}
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Error("the started process never ran")
}
