package app

import (
	"encoding/json"
	"strconv"
	"sync"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/internal/soloist"
	"aria.fm/internal/work"
	"aria.fm/pkg/types"
)

// Soloist in the engine's place, for an account that is refused audio here
// (aria.fm-hlxw.2). It is this computer's player then: the transport goes to
// it, its events come back as the engine's own, and its Connect device is
// the one App calls this device. Plays reach it through the Web API, as
// they reach any device. The engine's session goes on beside it, for what
// else App asks over it.

// soloPlayer is what App asks of a running Soloist.
type soloPlayer interface {
	Play() error
	Pause() error
	Next() error
	Prev() error
	Seek(positionMs int) error
	SetVolume(percent int) error
	Activate() error
	// Device is its id among the account's devices.
	Device() string
}

// engine is App's player: the engine, with Soloist's transport in place of
// its own while there is one.
type engine struct {
	player
	mu   sync.RWMutex
	solo soloPlayer
}

func (e *engine) standIn() soloPlayer {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.solo
}

// transport is the part of player that Soloist takes over.
type transport interface {
	Play() error
	Pause() error
	Next() error
	Prev() error
	Seek(positionMs int) error
}

func (e *engine) transport() transport {
	if s := e.standIn(); s != nil {
		return s
	}
	return e.player
}

func (e *engine) Play() error       { return e.transport().Play() }
func (e *engine) Pause() error      { return e.transport().Pause() }
func (e *engine) Next() error       { return e.transport().Next() }
func (e *engine) Prev() error       { return e.transport().Prev() }
func (e *engine) Seek(ms int) error { return e.transport().Seek(ms) }

// output is the part of our own audio output that follows the player.
type output interface {
	Resume()
	Drain()
}

// ownOutput is what the engine's sound comes out of, nil without one and while
// Soloist plays, which brings its own. Resumed with nothing to play it waits
// for sound: on Windows inside the call, so that nothing Soloist said after
// its first pause was heard (aria.fm-qleh).
func (a *App) ownOutput() output {
	switch {
	case a.standIn() != nil:
		return nil
	case a.liveOutput != nil:
		return a.liveOutput
	case a.audio != nil:
		return a.audio
	}
	return nil
}

// standIn is the Soloist playing in the engine's place, nil for none.
func (a *App) standIn() soloPlayer {
	if e, ok := a.librespot.(*engine); ok {
		return e.standIn()
	}
	return nil
}

// isHere reports whether d is this computer's device. Soloist and the engine
// go by one name, so Soloist is told by its id (aria.fm-hlxw.5).
func (a *App) isHere(d types.Device) bool {
	if s := a.standIn(); s != nil {
		return d.ID == s.Device()
	}
	return d.Name == connectDeviceName()
}

// hideEngine keeps the engine's device out of the lists other apps show from
// the moment Soloist is to play instead: they would have one name, and the
// engine's plays nothing.
func (a *App) hideEngine(hidden bool) {
	if e := a.librespot; e != nil {
		e.SetHidden(hidden)
	}
}

// setStandIn puts s in the engine's place, or the engine back with nil. The
// device id App knows is the other one's, so it is found again.
func (a *App) setStandIn(s soloPlayer) {
	e, ok := a.librespot.(*engine)
	if !ok {
		return
	}
	e.mu.Lock()
	same := e.solo == s
	e.solo = s
	e.mu.Unlock()
	if same {
		return
	}
	a.mu.Lock()
	a.ariaDeviceID = ""
	a.soloLast, a.soloPlayed, a.soloSeek = soloist.Status{}, false, nil
	a.mu.Unlock()
	playbackLog.Info("the player on this computer changed", "soloist", s != nil)
	work.Go(playbackLog, "resolveAriaDeviceID", a.resolveAriaDeviceID)
}

// readyStandIn makes Soloist the active device at the listener's volume
// before a play reaches it. It takes no volume while inactive, and would
// begin at full.
func (a *App) readyStandIn() {
	s := a.standIn()
	if s == nil {
		return
	}
	a.mu.RLock()
	active := a.soloLast.Active
	a.mu.RUnlock()
	if !active {
		if err := s.Activate(); err != nil {
			playbackLog.Warn("soloist: activate", "err", err)
		}
	}
	a.setStandInVolume()
}

// setStandInVolume gives Soloist its volume, and the route the listener's. Calls while one is
// under way make one more after it, with the volume there is by then: a
// slider being dragged sends many.
func (a *App) setStandInVolume() {
	a.soloVolumeAgain.Store(true)
	if !a.soloVolumeMu.TryLock() {
		return
	}
	defer a.soloVolumeMu.Unlock()
	for a.soloVolumeAgain.Swap(false) {
		s := a.standIn()
		if s == nil {
			return
		}
		a.levelSoloist()
		v := a.soloVolume()
		a.mu.Lock()
		there := a.soloQuiet && a.soloLast.Active && a.soloLast.Volume == v
		if !there {
			if a.soloSent == nil {
				a.soloSent = map[int]time.Time{}
			}
			a.soloSent[v] = a.now()
		}
		a.mu.Unlock()
		if there {
			continue
		}
		if err := s.SetVolume(v); err != nil {
			playbackLog.Warn("soloist: volume", "err", err)
			return
		}
	}
}

// soloFreshStream is how long after a song starts, or stops, a new volume is
// that of the audio stream Soloist opened and not somebody's wish: it takes
// the stream's, which is full (spotify/soloist#23). The rule is Spotifast's
// (src/soloist/volume.rs, MIT, Copyright (c) 2026 Carmine Paolino).
const soloFreshStream = 2 * time.Second

// soloVolumeEcho is how long after Soloist was given a volume, turned down
// for the route or back up, one from before may still be reported.
const soloVolumeEcho = 5 * time.Second

// onSoloist hears each thing Soloist says, in order, from one goroutine, and
// passes it on as the engine's events.
func (a *App) onSoloist(p soloPlayer, s soloist.Status) {
	if !s.SignedIn {
		a.setStandIn(nil)
		a.setSoloist(SoloistPairing, nil)
		return
	}
	a.setStandIn(p)
	a.setSoloist(SoloistReady, nil)

	now := a.now()
	a.mu.Lock()
	was := soloHere(a.soloLast)
	// Kept as it was told: a new Soloist has its song before it is active.
	a.soloLast = s
	s = soloHere(s)
	if s.State != was.State {
		a.soloStateAt = now
	}
	fresh := now.Sub(a.soloStateAt) < soloFreshStream
	if s.State == soloist.Playing || s.State == soloist.Buffering {
		a.soloPlayed = true
	}
	// Its saved position is seconds behind the one it had reached.
	saved := s.State == soloist.Paused && !a.soloPlayed && a.localPos.valid && a.localPos.uri == s.Track
	route := a.soloRoute
	echo := now.Sub(a.soloQuietAt) < soloVolumeEcho
	sent := now.Sub(a.soloSent[s.Volume]) < soloVolumeEcho
	a.mu.Unlock()
	route.Playing(s.Active && s.State == soloist.Playing)
	a.resumeOnSoloist()

	a.levelSoloist()
	if s.Active && (!was.Active || s.Volume != was.Volume) && s.Volume != a.soloVolume() {
		stream := !was.Active || sent || fresh && (s.State != soloist.Paused || s.Volume == 100) ||
			echo && (s.Volume == soloist.QuietVolume || s.Volume == a.GetLocalVolume())
		if stream {
			work.Go(playbackLog, "setStandInVolume", a.setStandInVolume)
		} else {
			// Turned on another device, such as a phone.
			a.scheduleVolumePersist(s.Volume)
			a.emitEvent(VolumeChanged{s.Volume})
			if s.Volume != a.soloVolume() {
				work.Go(playbackLog, "setStandInVolume", a.setStandInVolume)
			}
		}
	}

	if s.Track == "" && s.State != soloist.Idle {
		return
	}
	tell := func(event int, fields map[string]string) {
		raw, _ := json.Marshal(fields)
		a.handleLibrespotEvent(event, string(raw))
	}
	at := map[string]string{"track": s.Track, "position_ms": strconv.Itoa(s.PositionMs)}
	if s.Track != was.Track && s.Track != "" {
		if was.Track != "" {
			tell(librespot.EventPlayerEndOfTrack, map[string]string{"track": was.Track})
		}
		tell(librespot.EventPlayerTrackChanged, map[string]string{"track": s.Track, "name": s.Name})
	}
	if s.State == was.State && s.Track == was.Track && s.PositionMs == was.PositionMs {
		return
	}
	switch s.State {
	case soloist.Playing:
		tell(librespot.EventPlayerPlaying, at)
		a.moveSoloist(p, s)
	case soloist.Paused:
		if !saved {
			tell(librespot.EventPlayerPaused, at)
		}
	case soloist.Buffering:
		at["kind"] = "loading"
		tell(librespot.EventPlayerOther, at)
	case soloist.Idle:
		if was.State != soloist.Idle && was.Track != "" {
			// It goes idle at the end of a list, and as another device takes
			// over, which must not be answered with more music here.
			if a.soloRanOut(was, now) {
				tell(librespot.EventPlayerEndOfTrack, map[string]string{"track": was.Track})
			}
			tell(librespot.EventPlayerStopped, map[string]string{"track": was.Track})
		}
	}
}

// soloHere is what s says of this computer. While another device plays,
// Soloist tells of that one's song, which is none of App's: taken for its
// own, the end of that list started music here (aria.fm-hlxw.15).
func soloHere(s soloist.Status) soloist.Status {
	if !s.Active {
		s.State, s.Track, s.Name, s.PositionMs, s.AtMs, s.Speed = soloist.Idle, "", "", 0, 0, 0
	}
	return s
}

// soloEnding is how far from its end a song counts as over.
const soloEnding = 5 * time.Second

// soloRanOut is whether the song in was had come to its end by now, rather
// than been cut short (aria.fm-hlxw.14).
func (a *App) soloRanOut(was soloist.Status, now time.Time) bool {
	if was.State != soloist.Playing && was.State != soloist.Buffering {
		return false
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if st := a.lastState; st != nil && st.Item != nil && st.Item.URI == was.Track && st.Item.DurationMs > 0 {
		return was.Position(now) >= st.Item.DurationMs-int(soloEnding/time.Millisecond)
	}
	return true
}

// atStandIn is ps with Soloist's own position when it plays that song. The
// service's is 10 to 180 ms behind it, another amount at each poll, which
// the lyrics showed as lagging and catching up (aria.fm-hlxw.2).
func (a *App) atStandIn(ps *types.PlaybackState) *types.PlaybackState {
	if ps == nil || ps.Item == nil || a.standIn() == nil {
		return ps
	}
	a.mu.RLock()
	s, here := a.soloLast, a.ariaDeviceID
	a.mu.RUnlock()
	if !s.Active || s.Track != ps.Item.URI || ps.Device.ID != here {
		return ps
	}
	own := *ps
	own.ProgressMs = s.Position(a.now())
	if ps.Item.DurationMs > 0 {
		own.ProgressMs = min(own.ProgressMs, ps.Item.DurationMs)
	}
	return &own
}
