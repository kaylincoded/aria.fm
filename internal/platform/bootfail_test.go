package platform

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// A backend that can't be built is shown to the user before the process
// ends. It was log.Fatalf alone: launched from a desktop entry, nothing
// appeared at all, where the Electron shell put up an error box
// ("…could not be started safely, so the app will not open. Details: …",
// electron/main.js) (aria.fm-i24e.19.51).
func TestBootFailureIsShown(t *testing.T) {
	var steps []string
	var title, detail string
	BootFailed(errors.New("register provider: manifest signature mismatch"), "/home/listener/.config/aria.fm/logs/aria.log",
		func(tl, d string) { steps = append(steps, "show"); title, detail = tl, d },
		func(code int) { steps = append(steps, "exit "+strconv.Itoa(code)) })
	if !slices.Equal(steps, []string{"show", "exit 1"}) {
		t.Fatalf("a boot failure did %q, want the error shown and then exit 1", steps)
	}
	if title != "aria.fm could not start" {
		t.Errorf("title %q", title)
	}
	for _, want := range []string{"will not open", "register provider: manifest signature mismatch", "/home/listener/.config/aria.fm/logs/aria.log"} {
		if !strings.Contains(detail, want) {
			t.Errorf("the box lacks %q:\n%s", want, detail)
		}
	}
	// With no log file to point at, it doesn't point at one.
	BootFailed(errors.New("boom"), "", func(_, d string) { detail = d }, func(int) {})
	if strings.Contains(detail, "log") {
		t.Errorf("no log path, and the box mentions one: %q", detail)
	}
}
