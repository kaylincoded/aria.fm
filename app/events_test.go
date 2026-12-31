package app

import (
	"reflect"
	"testing"

	"aria.fm/internal/updater"
	"aria.fm/pkg/types"
)

// The rig log and the sign-in capture record (EventName, Payload); a
// recorded run replays through WireEvent. Every event must come back as
// itself, or a replay would act on something App never sent.
func TestEveryEventRoundTripsThroughTheWire(t *testing.T) {
	for _, ev := range []Event{
		PlaybackChanged{&types.PlaybackState{IsPlaying: true}},
		SessionChanged{SessionStatePayload{State: SessionReconnecting, Attempt: 2, MaxAttempts: 4, NextRetryInMs: 5000}},
		ReachChanged{ReachStatePayload{State: ReachLost}},
		QueueChanged{&types.Queue{Queued: 3}},
		RadioStarted{"seed:track:x"},
		RadioStopped{},
		AutoplayStarted{Seed: "seed:album:x", Name: "An Album"},
		AutoplayStopped{},
		VolumeChanged{42},
		UpdateAvailable{&updater.UpdateInfo{Version: "0.9.2"}},
		SessionRevoked{"sign in again"},
		ExplicitSkipped{types.Track{URI: "track:x", Name: "X", Explicit: true}},
		PlayRecorded{},
		SkipShown{"track:x"},
		SkipPressed{},
		PlayerReported{Name: "player:playing", Data: `{"a":1}`},
	} {
		got := WireEvent(ev.EventName(), ev.Payload())
		if !reflect.DeepEqual(got, ev) {
			t.Errorf("%s: WireEvent gave %#v, want %#v", ev.EventName(), got, ev)
		}
	}
}

// The names are the wire format the 0.8.x app and every recorded rig run
// used; a rename here would orphan those recordings.
func TestEventNamesAreTheWireNames(t *testing.T) {
	for want, ev := range map[string]Event{
		"playback:state":            PlaybackChanged{},
		"session:state":             SessionChanged{},
		"reach:state":               ReachChanged{},
		"queue:state":               QueueChanged{},
		"radio:started":             RadioStarted{},
		"radio:stopped":             RadioStopped{},
		"autoplay:started":          AutoplayStarted{},
		"autoplay:stopped":          AutoplayStopped{},
		"volume:local":              VolumeChanged{},
		"update:available":          UpdateAvailable{},
		"connect:revoked":           SessionRevoked{},
		"playback:explicit-skipped": ExplicitSkipped{},
		"history:recorded":          PlayRecorded{},
	} {
		if got := ev.EventName(); got != want {
			t.Errorf("%T is %q, want %q", ev, got, want)
		}
	}
}
