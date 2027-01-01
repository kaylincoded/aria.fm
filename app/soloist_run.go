package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"aria.fm/internal/settings"
	"aria.fm/internal/soloist"
	"aria.fm/internal/work"
)

// Setting Soloist up and keeping it running (aria.fm-hlxw.1).

// SoloistStage is how far along Soloist is.
type SoloistStage string

const (
	// SoloistOff is not set up: it waits for the listener's key.
	SoloistOff      SoloistStage = "off"
	SoloistGetting  SoloistStage = "getting"
	SoloistStarting SoloistStage = "starting"
	// SoloistPairing is running, and waiting to be picked once in the
	// service's own app.
	SoloistPairing SoloistStage = "pairing"
	SoloistReady   SoloistStage = "ready"
	SoloistFailed  SoloistStage = "failed"
)

// SoloistState is what the window shows of it.
type SoloistState struct {
	Stage SoloistStage
	// Supported is whether there is a Soloist for this kind of computer.
	Supported bool
	// Refused is that the account was found to be given no audio here.
	Refused bool
	// Shaped is whether the equalizer and mono audio work with it here.
	Shaped bool
	// Blocked is that they would, once the listener lets aria.fm have
	// Soloist's audio in the system's settings.
	Blocked bool
	// Device is the name to look for in the service's app.
	Device string
	// PhoneOnly is that the service has no desktop app for this computer.
	PhoneOnly bool
	// Firewall is this computer's own in the way of being chosen from
	// another device, nil when it is not or there is no telling.
	Firewall *SoloistFirewall
	// Done and Total are the download's bytes, Total 0 while unknown.
	Done, Total int64
	// Err is why it failed.
	Err error
}

// ErrSoloistDownload is a build that could not be had.
var ErrSoloistDownload = errors.New("app: could not download Soloist")

// Soloist is how far along it is.
func (a *App) Soloist() SoloistState {
	_, supported := a.soloistHome()
	shaped := supported && soloist.CanRoute()
	a.mu.RLock()
	defer a.mu.RUnlock()
	st := a.soloState
	if st.Stage == "" {
		st.Stage = SoloistOff
	}
	st.Supported, st.Refused, st.Device = supported, a.refused, connectDeviceName()
	st.Shaped = shaped && (a.soloRoute != nil || !a.soloRouteFailed)
	st.Blocked = st.Shaped && a.soloBlocked
	st.PhoneOnly, st.Firewall = soloistPhoneOnly, a.soloWall
	return st
}

// setSoloist moves to stage and tells the window, unless it is there.
func (a *App) setSoloist(stage SoloistStage, err error) {
	a.mu.Lock()
	same := a.soloState.Stage == stage && errors.Is(a.soloState.Err, err)
	a.soloState = SoloistState{Stage: stage, Err: err}
	if stage != SoloistPairing {
		a.leaveFirewallLocked()
	}
	a.mu.Unlock()
	if !same {
		a.hideEngine(stage != SoloistOff && stage != SoloistFailed)
		a.emitEvent(SoloistChanged{a.Soloist()})
	}
}

// soloistProgress is a download's progress, told about ten times a second.
func (a *App) soloistProgress() func(done, total int64) {
	var last time.Time
	return func(done, total int64) {
		if now := time.Now(); done == total || now.Sub(last) > 100*time.Millisecond {
			last = now
			a.mu.Lock()
			a.soloState.Done, a.soloState.Total = done, total
			a.mu.Unlock()
			a.emitEvent(SoloistChanged{a.Soloist()})
		}
	}
}

// SetUpSoloist gets Soloist, gives it the listener's key and starts it. It
// returns at once, an error only for what cannot be a key; Soloist and
// SoloistChanged say how it goes.
func (a *App) SetUpSoloist(key string) error {
	key = strings.TrimSpace(key)
	if !soloist.ValidKey(key) {
		return soloist.ErrKey
	}
	a.stopSoloist()
	a.runSoloistWith(key)
	return nil
}

// RetrySoloist starts it again after it failed.
func (a *App) RetrySoloist() {
	a.stopSoloist()
	a.startSoloist()
}

// SkipSoloist is the listener's Not now: a refused account is not asked
// again, and finds the setup under Preferences.
func (a *App) SkipSoloist() error {
	return a.settings.Update(func(s *settings.Settings) { s.Playback.SoloistAsked = true })
}

// RemoveSoloist stops it and removes the key and its sign-in.
func (a *App) RemoveSoloist() {
	refused := a.Soloist().Refused
	a.forgetSoloist()
	a.mu.Lock()
	a.refused = refused
	a.mu.Unlock()
	if err := a.SkipSoloist(); err != nil {
		playbackLog.Warn("soloist: remove", "err", err)
	}
	a.emitEvent(SoloistChanged{a.Soloist()})
	work.Go(playbackLog, "recheckPlayback", a.recheckPlayback)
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
	if a.soloistWanted() {
		a.runSoloistWith("")
	}
}

// runSoloistWith is startSoloist, with the key to set it up with, or "" when
// it is.
func (a *App) runSoloistWith(key string) {
	h, ok := a.soloistHome()
	if !ok {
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
		defer cancel()
		if key != "" {
			if err := a.giveSoloistKey(ctx, h, key); err != nil {
				if ctx.Err() == nil {
					playbackLog.Warn("soloist: set up", "err", err)
					a.setSoloist(SoloistFailed, err)
				}
				return
			}
		}
		a.runSoloist(ctx, h)
	})
}

// stopSoloist ends it and puts the engine back.
func (a *App) stopSoloist() {
	a.mu.Lock()
	stop := a.soloStop
	a.soloStop = nil
	sounding := a.soloSoundingLocked()
	a.mu.Unlock()
	if stop != nil {
		stop()
	}
	a.setStandIn(nil)
	if sounding {
		a.pinLocalPosition()
		a.freezePlayback()
		a.sayStopped()
	}
	a.setSoloist(SoloistOff, nil)
}

// giveSoloistKey has Soloist keep the key, and Soloist be used from now on.
func (a *App) giveSoloistKey(ctx context.Context, h soloist.Home, key string) error {
	b, err := a.soloistBuild(ctx, h)
	if err != nil {
		return err
	}
	if err := h.SaveKey(ctx, b, key); err != nil {
		return err
	}
	return a.settings.Update(func(s *settings.Settings) { s.Playback.Soloist = true })
}

// soloistBuild is the build to run, a newer one when it is time to look.
func (a *App) soloistBuild(ctx context.Context, h soloist.Home) (soloist.Build, error) {
	b, ok := h.Current()
	if ok && !h.Due(b) {
		return b, nil
	}
	var progress func(done, total int64)
	if !ok {
		a.setSoloist(SoloistGetting, nil)
		progress = a.soloistProgress()
	}
	got, err := h.Download(ctx, progress)
	switch {
	case err == nil:
		return got, nil
	case !ok:
		return b, errors.Join(ErrSoloistDownload, err)
	}
	playbackLog.Warn("soloist: could not look for a newer build", "err", err)
	return b, nil
}

func (a *App) runSoloist(ctx context.Context, h soloist.Home) {
	defer a.setStandIn(nil)
	defer a.openSoloRoute(ctx, h)()
	for failed := 0; ctx.Err() == nil; {
		began := time.Now()
		err := a.runSoloistOnce(ctx, h)
		if ctx.Err() != nil {
			return
		}
		a.soloistStopped()
		if err == nil {
			continue // stopped to start with other settings
		}
		if time.Since(began) > soloistSettled {
			failed = 0
		}
		if failed == len(soloistRestarts) || errors.Is(err, soloist.ErrUnsupported) || errors.Is(err, soloist.ErrKeyRefused) {
			playbackLog.Error("soloist: giving up", "err", err)
			a.setSoloist(SoloistFailed, err)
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
	b, err := a.soloistBuild(ctx, h)
	if err != nil {
		return err
	}
	a.setSoloist(SoloistStarting, nil)
	// p is nil until Start has returned it, which the first events can beat,
	// and again once it has gone, so that a late one does not bring it back.
	var mu sync.Mutex
	var p *soloist.Player
	mu.Lock()
	loudness := a.soloLoudness()
	a.mu.RLock()
	route := a.soloRoute
	a.mu.RUnlock()
	got, err := h.Start(ctx, b, connectDeviceName(), soloist.Options{Route: route, Loudness: loudness}, func(s soloist.Status) {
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
	work.Go(playbackLog, "watchFirewall", func() { a.watchFirewall(got.Done(), got.Port) })
	a.mu.Lock()
	a.soloAgain, a.soloLoud = got.Stop, loudness
	a.mu.Unlock()
	a.applySoloLoudness() // it may have changed meanwhile
	err = got.Err()
	a.mu.Lock()
	a.soloAgain = nil
	a.mu.Unlock()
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
	if pb := a.settings.Get().Playback; pb.Soloist || pb.SoloistAsked {
		if err := a.settings.Update(func(s *settings.Settings) { s.Playback.Soloist, s.Playback.SoloistAsked = false, false }); err != nil {
			playbackLog.Warn("soloist: switch off", "err", err)
		}
	}
	// After the switch, which recheckPlayback goes by.
	a.mu.Lock()
	a.refused = false
	a.mu.Unlock()
	if err := h.Forget(); err != nil {
		playbackLog.Warn("soloist: forget the key", "err", err)
	}
}
