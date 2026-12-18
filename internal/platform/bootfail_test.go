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

// The box says where to report it, with what the app knows in the link's
// fragment, which the browser keeps to itself (aria.fm-gxdu.10).
func TestBootFailureSaysWhereToReportIt(t *testing.T) {
	u := BootReportURL("v0.9.1", "linux", "Omarchy 4.6.1 (kernel 7.3.6-17-omarchy)", "amd64")
	if u != "https://report.aria.fm/#v=v0.9.1&os=linux&osv=Omarchy+4.6.1+%28kernel+7.3.6-17-omarchy%29&arch=amd64" {
		t.Errorf("report link %q", u)
	}
	var detail string
	BootFailed(errors.New("boom"), "/home/listener/.config/aria.fm/logs/aria.log", func(_, d string) { detail = d }, func(int) {})
	if !strings.Contains(detail, "https://report.aria.fm/#v=") || !strings.Contains(detail, "attach the log") {
		t.Errorf("the box doesn't say where to report it:\n%s", detail)
	}
	BootFailed(errors.New("boom"), "", func(_, d string) { detail = d }, func(int) {})
	if !strings.Contains(detail, "https://report.aria.fm/") {
		t.Errorf("without a log the box still says where to report it:\n%s", detail)
	}
	if got := BootReportURL("v1 &x=<y>", "linux", "", "amd64"); strings.ContainsAny(got[len("https://report.aria.fm/#"):], " <>") {
		t.Errorf("an odd version is not escaped: %q", got)
	}
}
