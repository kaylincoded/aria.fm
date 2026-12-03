package window

import (
	"strings"
	"testing"

	"aria.fm/internal/srctest"
)

// The sweep is mounted: OpenLive starts it for the real app, with the user-data
// directory, and not for the fixture, which has no profile of its own and
// runs beside a real one.
func TestMainStartsTheSweepForTheRealAppOnly(t *testing.T) {
	fixture, real := srctest.FuncSource(t, "open.go", "OpenFixture"), srctest.FuncSource(t, "open.go", "OpenLive")
	if strings.Contains(fixture, "electron.StartProfileSweep(") {
		t.Error("the fixture run starts the sweep")
	}
	if !strings.Contains(real, "electron.StartProfileSweep(dir, logs)") || !strings.Contains(real, "mygo.App.Path(mygo.PathUserData)") {
		t.Error("the real app does not start the sweep on its user-data directory")
	}
}
