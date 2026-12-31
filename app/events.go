package app

import (
	"aria.fm/internal/updater"
	"aria.fm/pkg/types"
)

// Event is something App tells the window, one type per kind
// (aria.fm-supe.5). A listener takes the type it handles, so a payload is
// never asserted out of an any and a misspelled name doesn't compile.
//
// EventName and Payload are the event on the wire: the name and data the
// rig log (ARIA_RIG_LOG) and the sign-in event capture record, unchanged
// from when App emitted (name, data) pairs, so recorded runs still read.
type Event interface {
	EventName() string
	Payload() any
}

// Emitter is the seam through which App pushes events to the UI. The native
// app (cmd/aria.fm) passes an adapter that delivers them on the UI thread.
type Emitter interface {
	Emit(Event)
}

// PlaybackChanged is a new playback snapshot: playback:state. An empty
// snapshot (no Item) is nothing playing here.
type PlaybackChanged struct{ State *types.PlaybackState }

// SessionChanged is a session lifecycle transition: session:state.
type SessionChanged struct{ SessionStatePayload }

// ReachChanged is a change in whether the music service answers:
// reach:state.
type ReachChanged struct{ ReachStatePayload }

// QueueChanged is a new queue snapshot: queue:state.
type QueueChanged struct{ Queue *types.Queue }

// RadioStarted is a radio station starting from Seed: radio:started.
type RadioStarted struct{ Seed string }

// RadioStopped is the station ending: radio:stopped.
type RadioStopped struct{}

// AutoplayStarted is the songs picked to follow a list that ran out
// starting to play: autoplay:started. Seed is the ref of that list, or of
// its last track, and Name its name, "" where it has none or it is still
// being looked up; the event comes again with the name once it is known.
type AutoplayStarted struct{ Seed, Name string }

// AutoplayStopped is those picks giving way to something asked for, or to
// nothing: autoplay:stopped.
type AutoplayStopped struct{}

// VolumeChanged is the slider's volume, in percent: volume:local. It is
// this computer's, or while aria.fm is another device's remote, that
// device's (aria.fm-0hrx.43).
type VolumeChanged struct{ Percent int }

// UpdateAvailable is a newer release the launch check found:
// update:available.
type UpdateAvailable struct{ Info *updater.UpdateInfo }

// SessionRevoked is a sign-in that can no longer play, with what to tell
// the listener: connect:revoked.
type SessionRevoked struct{ Message string }

// ExplicitSkipped is a song marked explicit that playback was moved off,
// because explicit content is switched off: playback:explicit-skipped
// (aria.fm-0hrx.14).
type ExplicitSkipped struct{ Track types.Track }

// PlaybackHeld is playback paused because song after song would not load,
// instead of the player library skipping on through the list:
// playback:held (aria.fm-onez).
type PlaybackHeld struct{}

// AccountRefused is an account that is given no audio here: nothing will play
// on this device, though the library and other devices work
// (playback:refused, aria.fm-c7r6).
//
// Soloist is that Soloist can play for it on this computer, and Asked that
// the listener was offered that before (aria.fm-hlxw.1). Played is that they
// asked for a song, and not that aria.fm looked by itself.
type AccountRefused struct{ Soloist, Asked, Played bool }

// SoloistChanged is Soloist further along, or stopped (soloist:changed).
type SoloistChanged struct{ SoloistState }

// SignInStepped is how many of a sign-in's two consents are done, from 0 as
// it starts: sign-in:step (aria.fm-gq6v).
type SignInStepped struct{ Done int }

// PlayRecorded is a play written to the listening history:
// history:recorded. The Stats page reads the history again on it
// (aria.fm-wl67.26).
type PlayRecorded struct{}

// IntegrationsChanged is a change in the scrobbling services or the
// Discord presence that Preferences shows: integrations:changed
// (aria.fm-becq, aria.fm-o7x6).
type IntegrationsChanged struct{}

// SkipShown is the song a press on Next or Previous goes to, shown before
// the player has it: playback:skip-shown. The bar shows it loading from the
// press (aria.fm-dpa4.1).
type SkipShown struct{ URI string }

// SkipPressed is a press on Next or Previous the skip intent took, shown or
// not: playback:skip-pressed. A load waits on the service only once the presses
// stop, so the bar times its wait from the last one (aria.fm-dpa4.8).
type SkipPressed struct{}

// KeysHeld is the player's word that the service is holding audio keys back,
// or no longer: playback:keys-held. The bar says a load waits on the service
// (aria.fm-dpa4.8).
type KeysHeld struct{ Held bool }

// PlayerReported is an event from the player library, passed through under
// its own name (player:playing, connect:connected and the rest) with its
// payload already redacted (safePayload, aria.fm-d15g).
type PlayerReported struct{ Name, Data string }

func (PlaybackChanged) EventName() string     { return "playback:state" }
func (SessionChanged) EventName() string      { return "session:state" }
func (ReachChanged) EventName() string        { return "reach:state" }
func (QueueChanged) EventName() string        { return "queue:state" }
func (RadioStarted) EventName() string        { return "radio:started" }
func (RadioStopped) EventName() string        { return "radio:stopped" }
func (AutoplayStarted) EventName() string     { return "autoplay:started" }
func (AutoplayStopped) EventName() string     { return "autoplay:stopped" }
func (VolumeChanged) EventName() string       { return "volume:local" }
func (UpdateAvailable) EventName() string     { return "update:available" }
func (SessionRevoked) EventName() string      { return "connect:revoked" }
func (ExplicitSkipped) EventName() string     { return "playback:explicit-skipped" }
func (PlayRecorded) EventName() string        { return "history:recorded" }
func (IntegrationsChanged) EventName() string { return "integrations:changed" }
func (PlaybackHeld) EventName() string        { return "playback:held" }
func (AccountRefused) EventName() string      { return "playback:refused" }
func (SoloistChanged) EventName() string      { return "soloist:changed" }
func (SignInStepped) EventName() string       { return "sign-in:step" }
func (SkipShown) EventName() string           { return "playback:skip-shown" }
func (SkipPressed) EventName() string         { return "playback:skip-pressed" }
func (KeysHeld) EventName() string            { return "playback:keys-held" }
func (e PlayerReported) EventName() string {
	return e.Name
}

func (e PlaybackChanged) Payload() any   { return e.State }
func (e SessionChanged) Payload() any    { return e.SessionStatePayload }
func (e ReachChanged) Payload() any      { return e.ReachStatePayload }
func (e QueueChanged) Payload() any      { return e.Queue }
func (e RadioStarted) Payload() any      { return e.Seed }
func (RadioStopped) Payload() any        { return nil }
func (e AutoplayStarted) Payload() any   { return e }
func (AutoplayStopped) Payload() any     { return nil }
func (e VolumeChanged) Payload() any     { return e.Percent }
func (e UpdateAvailable) Payload() any   { return e.Info }
func (e SessionRevoked) Payload() any    { return e.Message }
func (e ExplicitSkipped) Payload() any   { return e.Track }
func (PlayRecorded) Payload() any        { return nil }
func (IntegrationsChanged) Payload() any { return nil }
func (PlaybackHeld) Payload() any        { return nil }
func (e AccountRefused) Payload() any    { return e }
func (e SoloistChanged) Payload() any    { return e.SoloistState }
func (e SignInStepped) Payload() any     { return e.Done }
func (e SkipShown) Payload() any         { return e.URI }
func (SkipPressed) Payload() any         { return nil }
func (e KeysHeld) Payload() any          { return e.Held }
func (e PlayerReported) Payload() any    { return e.Data }

// WireEvent is the typed event for a name and payload as the rig log
// records them: the inverse of EventName and Payload. A payload of the
// wrong type gives the event's zero payload. Tests and replays use it;
// App itself emits typed events.
func WireEvent(name string, data any) Event {
	switch name {
	case "playback:state":
		ps, _ := data.(*types.PlaybackState)
		return PlaybackChanged{ps}
	case "session:state":
		p, _ := data.(SessionStatePayload)
		return SessionChanged{p}
	case "reach:state":
		p, _ := data.(ReachStatePayload)
		return ReachChanged{p}
	case "queue:state":
		q, _ := data.(*types.Queue)
		return QueueChanged{q}
	case "radio:started":
		s, _ := data.(string)
		return RadioStarted{s}
	case "radio:stopped":
		return RadioStopped{}
	case "autoplay:started":
		e, _ := data.(AutoplayStarted)
		return e
	case "autoplay:stopped":
		return AutoplayStopped{}
	case "volume:local":
		v, _ := data.(int)
		return VolumeChanged{v}
	case "update:available":
		i, _ := data.(*updater.UpdateInfo)
		return UpdateAvailable{i}
	case "connect:revoked":
		m, _ := data.(string)
		return SessionRevoked{m}
	case "playback:explicit-skipped":
		t, _ := data.(types.Track)
		return ExplicitSkipped{t}
	case "history:recorded":
		return PlayRecorded{}
	case "integrations:changed":
		return IntegrationsChanged{}
	case "playback:held":
		return PlaybackHeld{}
	case "playback:refused":
		e, _ := data.(AccountRefused)
		return e
	case "soloist:changed":
		st, _ := data.(SoloistState)
		return SoloistChanged{st}
	case "sign-in:step":
		n, _ := data.(int)
		return SignInStepped{n}
	case "playback:skip-shown":
		u, _ := data.(string)
		return SkipShown{u}
	case "playback:skip-pressed":
		return SkipPressed{}
	case "playback:keys-held":
		h, _ := data.(bool)
		return KeysHeld{h}
	case "playback:elsewhere":
		d, _ := data.(*types.Device)
		return PlayingElsewhere{d}
	}
	p, _ := data.(string)
	return PlayerReported{Name: name, Data: p}
}
