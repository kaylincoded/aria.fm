package window

import (
	"reflect"
	"testing"

	"aria.fm/app"
)

// Every event the window acted on before the listener table, by its wire
// name, still has a listener (aria.fm-supe.5).
func TestTheWindowListensToWhatItDidBefore(t *testing.T) {
	for _, name := range []string{
		"playback:state", "player:paused", "player:playing", "player:stopped",
		"session:state", "reach:state", "connect:connected", "connect:revoked",
		"connect:error", "update:available", "queue:state", "radio:started",
		"radio:stopped", "volume:local",
	} {
		ev := app.WireEvent(name, nil)
		var fn listener
		if p, ok := ev.(app.PlayerReported); ok {
			fn = windowListeners.byName[p.Name]
		} else {
			fn = windowListeners.byType[reflect.TypeOf(ev)]
		}
		if fn == nil {
			t.Errorf("no listener for %s", name)
		}
	}
}

// An event nothing listens to never reaches the main thread: no update,
// no frame.
func TestAnEventWithNoListenerIsDropped(t *testing.T) {
	updates := 0
	e := &emitter{update: func(func()) { updates++ }, s: &Shell{}}
	e.Emit(app.PlayerReported{Name: "connect:discovery-started"})
	if updates != 0 {
		t.Errorf("%d updates for an event with no listener", updates)
	}
	e.Emit(app.RadioStopped{})
	if updates != 1 {
		t.Errorf("%d updates for radio:stopped, want 1", updates)
	}
}
