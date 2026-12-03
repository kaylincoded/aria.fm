package liveproof

import (
	"os"
	"strings"
	"testing"
)

func TestLoggedEvents(t *testing.T) {
	log := "2026/11/13 10:00:00 x event: player:stopped payload={}\n" +
		"2026/11/13 10:00:01 x event: player:end-of-track payload={\"a\":1}\n" +
		"2026/11/13 10:00:02 x event: player:end-of-track payload={}\n" +
		"2026/11/13 10:00:03 the window got event: player:stopped\n" + // not the backend's line
		"2026/11/13 10:00:04 aria.fm: playback stopped with \"X\" loaded — freezing as paused (aria.fm-2ve)\n" +
		// The same events as logx writes them (aria.fm-supe.2).
		"2026-12-03 10:00:05.000 INFO  playback  librespot event  name=player:end-of-track payload={}\n" +
		"2026-12-03 10:00:06.000 INFO  playback  playback stopped with a track loaded — freezing as paused (aria.fm-2ve)  track=X\n"
	got := LoggedEvents(log)
	if got["player:stopped"] != 1 || got["player:end-of-track"] != 3 || len(got) != 2 {
		t.Errorf("%v", got)
	}
	if Freezes(log) != 2 {
		t.Errorf("freezes %d", Freezes(log))
	}
}

// Both markers must be lines app/app.go actually writes; a marker left
// behind by a reworded log line would count nothing and read as "nothing
// was swallowed".
func TestTheMarkersAreWhatTheBackendLogs(t *testing.T) {
	src, err := os.ReadFile("../../app/app.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	if !strings.Contains(s, FreezeMarker+`", "track", frozen.Item.Name)`) {
		t.Errorf("app/app.go logs no %q", FreezeMarker)
	}
	if !strings.Contains(s, ` event", "name", name, "payload", safe)`) {
		t.Error("app/app.go no longer logs each player event as `… event  name=NAME payload=…`")
	}
}
