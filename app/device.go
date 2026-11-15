package app

import (
	"context"
	"fmt"
	"log"
	"runtime"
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
	if id := a.pollAriaDevice(a.ctx, a.api, attempts, delay, nil); id != "" {
		log.Printf("resolveAriaDeviceID: cached %q (%s)", connectDeviceName(), id)
		return
	}
	log.Printf("resolveAriaDeviceID: device %q not found after %d attempts", connectDeviceName(), attempts)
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
		log.Printf("awaitAriaDevice: %q not registered, giving up", connectDeviceName())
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

// waitForDevice blocks until ariaDeviceID is cached or timeout elapses.
// The cache typically lands 300-900ms after connect. Returns "" on timeout
// or context cancel.
func (a *App) waitForDevice(timeout time.Duration) string {
	if id := a.deviceID(); id != "" {
		return id
	}
	deadline := time.Now().Add(timeout)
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
			if !time.Now().Before(deadline) {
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
	// Every play goes through here; log who asked, for unexplained restarts
	// (aria.fm-bq4w).
	log.Printf("play: issued by %s (uris=%d context=%q position=%d)",
		callerName(2), len(opts.URIs), opts.ContextURI, opts.PositionMs)
	// Clear now, not on EventPlayerPlaying, or a poll in between reads the
	// new track as an exhausted list (aria.fm-bq4w).
	a.setPlayerStopped(false)
	a.mu.Lock()
	a.unplayed = &issuedPlay{opts: opts, at: a.now()}
	a.mu.Unlock()
	return playWithRecovery(a.ctx, a.api, opts, a.awaitAriaDevice)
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
