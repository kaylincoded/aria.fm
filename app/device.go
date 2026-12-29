package app

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	"aria.fm/internal/webapi"
)

// This install's Spotify Connect device: finding its id, waiting for it to
// register, and deciding whether a vanished device is coming back. While the
// id is unknown, playback commands 404; see play_recovery.go.

// resolveAriaDeviceID polls /v1/me/player/devices after librespot
// connects, finds the connectDeviceName device, and caches its ID.
// playWithRetry handles the NO_ACTIVE_DEVICE bring-up race; an eager
// TransferPlayback makes spirc log a 400 and Transfer(play=false) clobbers a
// resumed track (aria.fm-o6k).
func (a *App) resolveAriaDeviceID() {
	const (
		attempts = 10
		delay    = 300 * time.Millisecond
	)
	a.resolvingDevice.Add(1)
	defer a.resolvingDevice.Add(-1)
	if id := a.pollAriaDevice(a.ctx, a.api, attempts, delay, nil); id != "" {
		playbackLog.Info("resolveAriaDeviceID: cached", "device", connectDeviceName(), "id", id)
		a.reconcilePlayback()
		return
	}
	playbackLog.Warn("resolveAriaDeviceID: device not found", "device", connectDeviceName(), "attempts", attempts)
}

// awaitAriaDevice is the recovery probe behind ErrDeviceNotFound: poll
// /devices until this device is registered again and return its id,
// refreshing the cache.
//
// Budget: 8 × 500ms ≈ 4s. A dealer drop re-registers in ~2s, and a failed
// dealer reconnect waits 10s, past what a click can tolerate. When
// deviceMayReturn says the session is gone, it gives up before the first
// sleep (aria.fm-siet).
func (a *App) awaitAriaDevice(ctx context.Context) string {
	const (
		attempts = 8
		every    = 500 * time.Millisecond
	)
	id := a.pollAriaDevice(ctx, a.api, attempts, every, func() bool { return !a.deviceMayReturn() })
	if id == "" {
		playbackLog.Warn("awaitAriaDevice: not registered, giving up", "device", connectDeviceName())
	}
	return id
}

// deviceMayReturn reports whether the session lifecycle leaves room for the
// Connect device to re-register on its own: connected (dealer reconnects
// happen underneath), connecting, or reconnecting.
func (a *App) deviceMayReturn() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	switch a.sessionState {
	case SessionConnecting, SessionConnected, SessionReconnecting:
		return true
	}
	return false
}

// currentItemURI is the item emitLoop last saw playing — the "before"
// snapshot skipWithRecovery compares against. "" when nothing is known.
func (a *App) currentItemURI() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.lastTrackURI
}

// deviceWaitLimit is the longest waitForDevice waits for a session that is
// still coming up.
const deviceWaitLimit = 10 * time.Second

// deviceComing reports whether this computer's id is on its way: the
// session is connecting, or has connected and the id is being looked up.
func (a *App) deviceComing() bool {
	if a.resolvingDevice.Load() > 0 {
		return true
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.sessionState == SessionConnecting
}

// waitForDevice blocks until ariaDeviceID is cached or timeout elapses.
// The cache typically lands 300-900ms after connect. Returns "" on timeout
// or context cancel.
//
// The timeout runs only while nothing is bringing the device: a play
// pressed as the app opens waits for the connection, up to
// deviceWaitLimit, and does not report a missing device a moment before it
// arrives (aria.fm-se5c).
func (a *App) waitForDevice(timeout time.Duration) string {
	if id := a.deviceID(); id != "" {
		return id
	}
	deadline := time.Now().Add(timeout)
	limit := time.Now().Add(max(timeout, deviceWaitLimit))
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return ""
		case <-tick.C:
			if id := a.deviceID(); id != "" {
				return id
			}
			now := time.Now()
			if a.deviceComing() {
				deadline = now.Add(timeout)
			}
			if !now.Before(deadline) || !now.Before(limit) {
				return ""
			}
		}
	}
}

// playWithRetry calls /play and recovers once from the two
// transient-device rejections: ErrNoActiveDevice (transfer, replay;
// aria.fm-o6k) and ErrDeviceNotFound (wait for re-register, replay;
// aria.fm-siet). Policy lives in playWithRecovery. Requires a non-empty
// opts.DeviceID; callers wait for it via waitForDevice.
func (a *App) playWithRetry(opts webapi.PlayOptions) error {
	if a.isRemote(opts.DeviceID) {
		return a.playRemote(opts)
	}
	// Every play goes through here; log who asked, for unexplained restarts
	// (aria.fm-bq4w).
	playbackLog.Info("play: issued", "by", callerName(2), "uris", len(opts.URIs),
		"context", opts.ContextURI, "position", opts.PositionMs)
	// Clear now, not on EventPlayerPlaying, or a poll in between reads the
	// new track as an exhausted list (aria.fm-bq4w).
	a.setPlayerStopped(false)
	a.mu.Lock()
	a.unplayed = &issuedPlay{opts: opts, at: a.now()}
	a.takeResumeLocked()
	a.mu.Unlock()
	a.dropSoloResume()
	a.readyStandIn()
	a.noteSoloSeek(opts)
	if a.loadListHere(opts) {
		return nil
	}
	return playWithRecovery(a.ctx, a.api, opts, a.awaitAriaDevice)
}

// loadListHere plays a list of tracks aimed at this device through the
// player itself, and reports whether it did (aria.fm-4n0l.2).
//
// Sent as a Web API play, a list has been refused since 2026-11-14: the
// service hands the player a context it cannot resolve, and the play comes
// back 403 "Restriction violated". The player loading the list builds that
// context here and resolves nothing, which is how the same plays worked
// before. Anything it cannot take goes the Web API way, as before: a context
// play, a play for another device, a start not in the list, no session yet,
// or a cdylib without lrs_load_tracks. App.Play's album replay still backs
// that route.
func (a *App) loadListHere(opts webapi.PlayOptions) bool {
	// Soloist takes no list of its own (soloist.go).
	if opts.ContextURI != "" || len(opts.URIs) == 0 || a.librespot == nil || a.standIn() != nil {
		return false
	}
	if id := a.deviceID(); id == "" || opts.DeviceID != id {
		return false
	}
	start := -1
	if o := opts.Offset; o != nil {
		switch {
		case o.URI != "":
			start = slices.Index(opts.URIs, o.URI)
			if start < 0 {
				return false
			}
		case o.Position >= 0 && o.Position < len(opts.URIs):
			start = o.Position
		default:
			return false
		}
	}
	if err := a.librespot.LoadTracks(opts.URIs, start, opts.PositionMs); err != nil {
		playbackLog.Warn("play: the player could not load the tracks here; asking the Web API", "tracks", len(opts.URIs), "err", err)
		return false
	}
	playbackLog.Info("play: the player loaded the tracks here", "tracks", len(opts.URIs), "start", start)
	return true
}

// callerName names the function skip frames up the stack, trimmed to the
// method name. Used only for log lines about who started playback.
func callerName(skip int) string {
	pc, _, line, ok := runtime.Caller(skip)
	if !ok {
		return "unknown"
	}
	fn := runtime.FuncForPC(pc)
	if fn == nil {
		return "unknown"
	}
	name := fn.Name()
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = name[i+1:]
	}
	return fmt.Sprintf("%s:%d", name, line)
}

func (a *App) deviceID() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.ariaDeviceID
}

// localActive reports whether this device is the active Connect device,
// i.e. whether local Spirc transport calls will do anything. Derived from
// the last polled snapshot, so it is false until the first poll and lags a
// transfer away by up to 2s; both cases fall back to the Web API.
func (a *App) localActive() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.lastState == nil || a.ariaDeviceID == "" {
		return false
	}
	return a.lastState.Device.ID == a.ariaDeviceID
}
