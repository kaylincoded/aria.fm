package app

import (
	"context"
	"errors"
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// The slices of *webapi.Client the recovery code drives, narrowed so the
// policy (double-play, double-skip, unbounded retry) can be tested against
// scripted fakes (aria.fm-siet).
type (
	playAPI interface {
		Play(ctx context.Context, opts webapi.PlayOptions) error
		TransferPlayback(ctx context.Context, deviceID string, play bool) error
		stateProber
	}
	stateProber interface {
		GetPlaybackState(ctx context.Context) (*types.PlaybackState, error)
	}
	devicesLister interface {
		GetDevices(ctx context.Context) ([]types.Device, error)
	}
)

// replayDecision is what a post-recovery probe concludes about the call
// that 404d: whether re-issuing it is the right move.
type replayDecision int

const (
	replayNow    replayDecision = iota // the command did not land — re-issue it
	replayLanded                       // it took effect anyway — done
	replayUnsure                       // can't tell — surface the original error
)

// recoverDeviceNotFound is the shared tail of every device-scoped call: on
// ErrDeviceNotFound it waits (bounded) for the device to re-register, then
// re-issues the call exactly once. Other errors pass through untouched, and
// the replay's result is final.
//
// Spotify can accept a command into the cluster even as it 404s the
// delivery, and spirc applies it on reconnect. Where a replay on top of that
// is harmful (a play restarts the track, a skip skips twice), decide probes
// whether the command already landed. nil decide always replays.
func recoverDeviceNotFound(ctx context.Context, err error, awaitDevice func(context.Context) string,
	decide func(ctx context.Context, deviceID string) replayDecision, replay func(ctx context.Context, deviceID string) error) error {
	if !errors.Is(err, webapi.ErrDeviceNotFound) {
		return err
	}
	id := awaitDevice(ctx)
	if id == "" {
		return err
	}
	if decide != nil {
		switch decide(ctx, id) {
		case replayLanded:
			playbackLog.Info("recovery: command landed after re-register, not replaying", "device", id)
			return nil
		case replayUnsure:
			playbackLog.Info("recovery: can't tell whether the command landed, not replaying", "device", id)
			return err
		}
	}
	return replay(ctx, id)
}

// playWithRecovery issues /play and recovers from exactly one of two
// transient-device rejections, each with exactly one re-issue:
//
//   - ErrNoActiveDevice: Spotify knows the device but hasn't promoted it
//     active yet (bring-up race, aria.fm-o6k). Transfer, then replay.
//   - ErrDeviceNotFound: the device isn't in Spotify's registry at all —
//     librespot deregisters while its dealer websocket is down and
//     re-registers on reconnect (aria.fm-siet). recoverDeviceNotFound
//     waits for it and replays unless playLanded says the first play
//     already took hold — replaying on top of that restarts the track.
//
// The two paths never chain: whatever the second /play returns is final.
// A content 404 reaches here as a plain *APIError and passes straight
// through. When the probe can't be sure it replays: a restart is audible
// but honors the click, while a silent no-op looks broken.
//
// Requires opts.DeviceID — callers wait for the cache via waitForDevice
// first.
func playWithRecovery(ctx context.Context, api playAPI, opts webapi.PlayOptions, awaitDevice func(context.Context) string) error {
	if opts.DeviceID == "" {
		return webapi.ErrNoActiveDevice
	}
	err := api.Play(ctx, opts)
	if errors.Is(err, webapi.ErrNoActiveDevice) {
		playbackLog.Info("playWithRetry: NO_ACTIVE_DEVICE, transferring and retrying", "device", opts.DeviceID)
		if terr := api.TransferPlayback(ctx, opts.DeviceID, false); terr != nil {
			return terr
		}
		return api.Play(ctx, opts)
	}
	withID := func(id string) webapi.PlayOptions {
		o := opts
		o.DeviceID = id
		return o
	}
	return recoverDeviceNotFound(ctx, err, awaitDevice,
		func(ctx context.Context, id string) replayDecision {
			if ps, perr := api.GetPlaybackState(ctx); perr == nil && playLanded(withID(id), ps) {
				return replayLanded
			}
			return replayNow
		},
		func(ctx context.Context, id string) error { return api.Play(ctx, withID(id)) })
}

// playLanded reports whether ps positively shows the play described by
// opts already running on opts.DeviceID. Deliberately conservative: it
// says true only when the playing item can be pinned to the request —
// the first of an explicit uris list, or a context play's URI offset —
// or when the request was a bare resume and this device is now playing. A
// context play with no offset, or a positional offset, can't be told
// apart from pre-existing playback of the same context, so it reports
// false and the caller replays.
func playLanded(opts webapi.PlayOptions, ps *types.PlaybackState) bool {
	if ps == nil || !ps.IsPlaying || ps.Device.ID != opts.DeviceID || ps.Item == nil {
		return false
	}
	switch {
	case opts.ContextURI != "":
		if ps.Context == nil || ps.Context.URI != opts.ContextURI {
			return false
		}
		return opts.Offset != nil && opts.Offset.URI != "" && ps.Item.URI == opts.Offset.URI
	case len(opts.URIs) > 0:
		return ps.Item.URI == opts.URIs[0]
	}
	return true
}

// idempotentWithRecovery runs a transport call that is idempotent by
// value — pause, seek-to-position, set-shuffle, set-repeat — with the
// device-not-found recovery. Landing twice is harmless for these, so
// there is no probe: wait for the device, replay once (aria.fm-siet).
func idempotentWithRecovery(ctx context.Context, deviceID string, awaitDevice func(context.Context) string,
	call func(ctx context.Context, deviceID string) error) error {
	return recoverDeviceNotFound(ctx, call(ctx, deviceID), awaitDevice, nil, call)
}

// skipWithRecovery runs next/previous with the device-not-found recovery.
// A skip is not idempotent, so the replay is gated on skipLanded comparing
// the item now playing against beforeURI (the item when the click arrived).
// Callers pass "" when they have no snapshot; the error is then surfaced.
//
// sameItem is the verdict when the item has not moved: replayNow for Next
// (the command was dropped), replayUnsure for Previous, which restarts a
// track a few seconds in, so an unmoved item may be the landed outcome
// (aria.fm-siet). It is a function, called once at probe time, because the
// answer can change during the wait: a skip off the end of a list also looks
// unmoved (aria.fm-bq4w).
func skipWithRecovery(ctx context.Context, api stateProber, deviceID, beforeURI string, sameItem func() replayDecision,
	awaitDevice func(context.Context) string, call func(ctx context.Context, deviceID string) error) error {
	return recoverDeviceNotFound(ctx, call(ctx, deviceID), awaitDevice,
		func(ctx context.Context, id string) replayDecision {
			ps, perr := api.GetPlaybackState(ctx)
			return skipLanded(beforeURI, id, sameItem(), ps, perr)
		}, call)
}

// skipLanded decides whether a next/previous that 404d took effect, from
// the player state read once the device is registered again. The item
// having moved off beforeURI on this device is the landed signal; the
// same item still playing is sameItem (see skipWithRecovery). Everything
// else — no snapshot to compare against, nothing playing, another
// device active, a failed probe — is unsure, and unsure means no replay.
func skipLanded(beforeURI, deviceID string, sameItem replayDecision, ps *types.PlaybackState, perr error) replayDecision {
	if beforeURI == "" || perr != nil || ps == nil || ps.Item == nil || ps.Device.ID != deviceID {
		return replayUnsure
	}
	if ps.Item.URI != beforeURI {
		return replayLanded
	}
	return sameItem
}

// pollAriaDevice is the shared poll behind resolveAriaDeviceID and
// awaitAriaDevice: sleep every, ask /v1/me/player/devices, and cache +
// return this device's id the first time it is listed. "" once attempts run
// out, ctx is canceled, or hopeless (checked before every sleep; nil = never)
// says waiting is pointless. The sleep comes first because both callers
// know the device is not there yet (session just connected / just 404d).
//
// Safe to run concurrently with itself — the connect-time resolve and a
// play-time re-resolve can overlap during a reconnect — because every run
// writes what /devices reports for the same name under a.mu, so they
// converge on one value. The cache is never cleared on a miss: librespot
// derives the Connect id from the device name, so the id a deregistered
// device comes back with is the one already cached (aria.fm-siet).
func (a *App) pollAriaDevice(ctx context.Context, api devicesLister, attempts int, every time.Duration, hopeless func() bool) string {
	for i := 0; i < attempts; i++ {
		if hopeless != nil && hopeless() {
			return ""
		}
		t := time.NewTimer(every)
		select {
		case <-ctx.Done():
			t.Stop()
			return ""
		case <-t.C:
		}
		devices, err := api.GetDevices(ctx)
		if err != nil {
			playbackLog.Warn("resolveAriaDeviceID: GetDevices", "err", err)
			if _, spent := webapi.QuotaUntil(err); spent {
				return a.useUnlistedDevice()
			}
			continue
		}
		for _, d := range devices {
			if a.isHere(d) {
				a.mu.Lock()
				a.ariaDeviceID = d.ID
				a.mu.Unlock()
				return d.ID
			}
		}
	}
	return ""
}
