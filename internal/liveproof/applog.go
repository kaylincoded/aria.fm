package liveproof

import (
	"regexp"
	"strings"
)

// aria.log is the third witness of where an event went missing
// (aria.fm-2ve): the backend logs each player event it receives before
// emitting it, so an event in aria.log and not in the rig log was lost
// above the library boundary, and one absent from both never crossed it.

// playerEventLine is app.go's log line for each event received from the
// player library: "<library> event  name=<name> payload=<…>" since logx
// (aria.fm-supe.2), "<library> event: <name> payload=<…>" before it, which
// a log from an older build still has.
var playerEventLine = regexp.MustCompile(`\bevent(?:: | +name=)([a-z]+:[a-z-]+) payload=`)

// FreezeMarker is what app.go logs when a stop is frozen as a pause.
const FreezeMarker = "freezing as paused (aria.fm-2ve)"

// LoggedEvents counts the player events aria.log says the backend received.
func LoggedEvents(appLog string) map[string]int {
	out := map[string]int{}
	for _, m := range playerEventLine.FindAllStringSubmatch(appLog, -1) {
		out[m[1]]++
	}
	return out
}

// Freezes counts the stops the backend froze as pauses.
func Freezes(appLog string) int { return strings.Count(appLog, FreezeMarker) }
