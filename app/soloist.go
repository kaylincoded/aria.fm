package app

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"aria.fm/internal/librespot"
	"aria.fm/internal/settings"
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
}

// errLoadsByWebAPI sends a list the Web API way, which loadListHere does on
// any error.
var errLoadsByWebAPI = errors.New("soloist: lists are played through the Web API")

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

func (e *engine) LoadTracks(uris []string, start, positionMs int) error {
	if e.standIn() != nil {
		return errLoadsByWebAPI
	}
	return e.player.LoadTracks(uris, start, positionMs)
}

// standIn is the Soloist playing in the engine's place, nil for none.
func (a *App) standIn() soloPlayer {
	if e, ok := a.librespot.(*engine); ok {
		return e.standIn()
	}
	return nil
}

// hereName is the name of this computer's Connect device, by which its id is
// found.
func (a *App) hereName() string {
	if a.standIn() != nil {
		return soloistDeviceName()
	}
	return connectDeviceName()
}

func soloistDeviceName() string { return connectDeviceName() + " Soloist" }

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
	a.soloLast = soloist.Status{}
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

// setStandInVolume gives Soloist the listener's volume. Calls while one is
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
		if err := s.SetVolume(a.GetLocalVolume()); err != nil {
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

// onSoloist hears each thing Soloist says, in order, from one goroutine, and
// passes it on as the engine's events.
func (a *App) onSoloist(p soloPlayer, s soloist.Status) {
	if !s.SignedIn {
		a.setStandIn(nil)
		return
	}
	a.setStandIn(p)

	now := a.now()
	a.mu.Lock()
	was := a.soloLast
	a.soloLast = s
	if s.State != was.State {
		a.soloStateAt = now
	}
	fresh := now.Sub(a.soloStateAt) < soloFreshStream
	a.mu.Unlock()

	if s.Active && (!was.Active || s.Volume != was.Volume) && s.Volume != a.GetLocalVolume() {
		stream := !was.Active || fresh && (s.State != soloist.Paused || s.Volume == 100)
		if stream {
			work.Go(playbackLog, "setStandInVolume", a.setStandInVolume)
		} else {
			// Turned on another device, such as a phone.
			a.scheduleVolumePersist(s.Volume)
			a.emitEvent(VolumeChanged{s.Volume})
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
		// The bar takes the new song from the service, not from here.
		a.reconcilePlayback()
	}
	if s.State == was.State && s.Track == was.Track && s.PositionMs == was.PositionMs {
		return
	}
	switch s.State {
	case soloist.Playing:
		tell(librespot.EventPlayerPlaying, at)
	case soloist.Paused:
		tell(librespot.EventPlayerPaused, at)
	case soloist.Buffering:
		at["kind"] = "loading"
		tell(librespot.EventPlayerOther, at)
	case soloist.Idle:
		if was.State != soloist.Idle && was.Track != "" {
			// It goes idle at the end of a list, not on its own.
			tell(librespot.EventPlayerEndOfTrack, map[string]string{"track": was.Track})
			tell(librespot.EventPlayerStopped, map[string]string{"track": was.Track})
		}
	}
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

// soloistRestarts is how long to wait before each start in a row that did
// not last.
var soloistRestarts = []time.Duration{2 * time.Second, 10 * time.Second, 30 * time.Second}

// soloistSettled is how long a run lasts for the next to count as the first.
const soloistSettled = 5 * time.Minute

func (a *App) soloistHome() (soloist.Home, bool) {
	if a.settings == nil || !soloist.Supported() {
		return soloist.Home{}, false
	}
	// Beside the settings, not in the cache: it holds the listener's key and
	// sign-in, which clearing the cache must not take.
	return soloist.Home{Root: filepath.Join(filepath.Dir(a.settings.Path()), "soloist")}, true
}

// soloistWanted is whether the listener set Soloist up and left it on.
func (a *App) soloistWanted() bool { return a.settings != nil && a.settings.Get().Playback.Soloist }

// startSoloist runs Soloist if it is wanted and not running yet, until
// stopSoloist or Shutdown.
func (a *App) startSoloist() {
	h, ok := a.soloistHome()
	if !ok || !a.soloistWanted() {
		return
	}
	a.mu.Lock()
	if a.soloStop != nil {
		a.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	done := make(chan struct{})
	a.soloStop = func() { cancel(); <-done }
	a.mu.Unlock()
	work.Go(playbackLog, "runSoloist", func() {
		defer close(done)
		a.runSoloist(ctx, h)
		cancel()
	})
}

// stopSoloist ends it and puts the engine back.
func (a *App) stopSoloist() {
	a.mu.Lock()
	stop := a.soloStop
	a.soloStop = nil
	a.mu.Unlock()
	if stop != nil {
		stop()
	}
	a.setStandIn(nil)
}

func (a *App) runSoloist(ctx context.Context, h soloist.Home) {
	defer a.setStandIn(nil)
	for failed := 0; ctx.Err() == nil; {
		began := time.Now()
		err := a.runSoloistOnce(ctx, h)
		a.setStandIn(nil)
		if ctx.Err() != nil {
			return
		}
		if time.Since(began) > soloistSettled {
			failed = 0
		}
		if failed == len(soloistRestarts) || errors.Is(err, soloist.ErrUnsupported) {
			playbackLog.Error("soloist: giving up", "err", err)
			return
		}
		wait := soloistRestarts[failed]
		failed++
		playbackLog.Warn("soloist: stopped; starting it again", "err", err, "in", wait)
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

// runSoloistOnce runs the current build until it ends, getting one first if
// there is none that still runs.
func (a *App) runSoloistOnce(ctx context.Context, h soloist.Home) error {
	b, ok := h.Current()
	if !ok || h.Due(b) {
		got, err := h.Download(ctx, nil)
		switch {
		case err == nil:
			b = got
		case !ok:
			return err
		default:
			playbackLog.Warn("soloist: could not look for a newer build", "err", err)
		}
	}
	// p is nil until Start has returned it, which the first events can beat,
	// and again once it has gone, so that a late one does not bring it back.
	var mu sync.Mutex
	var p *soloist.Player
	mu.Lock()
	got, err := h.Start(ctx, b, soloistDeviceName(), func(s soloist.Status) {
		mu.Lock()
		defer mu.Unlock()
		if p != nil {
			a.onSoloist(p, s)
		}
	})
	p = got
	mu.Unlock()
	if err != nil {
		return err
	}
	playbackLog.Info("soloist: running", "version", b.Version)
	err = got.Err()
	mu.Lock()
	p = nil
	mu.Unlock()
	return err
}

// forgetSoloist ends it and removes the listener's key and sign-in with it,
// which are one account's and must not play for the next.
func (a *App) forgetSoloist() {
	a.stopSoloist()
	h, ok := a.soloistHome()
	if !ok {
		return
	}
	if a.soloistWanted() {
		if err := a.settings.Update(func(s *settings.Settings) { s.Playback.Soloist = false }); err != nil {
			playbackLog.Warn("soloist: switch off", "err", err)
		}
	}
	if err := h.Forget(); err != nil {
		playbackLog.Warn("soloist: forget the key", "err", err)
	}
}

// UseSoloist turns Soloist on or off, from now on.
func (a *App) UseSoloist(on bool) error {
	if err := a.settings.Update(func(s *settings.Settings) { s.Playback.Soloist = on }); err != nil {
		return err
	}
	if on {
		a.startSoloist()
	} else {
		a.stopSoloist()
	}
	return nil
}
