package app

import (
	"time"

	"aria.fm/internal/webapi"
	"aria.fm/internal/work"
	"aria.fm/pkg/types"
)

// While another device is the account's active one, aria.fm is its remote,
// as the service's own apps are (aria.fm-0hrx.42): a play, the transport
// and the queue go to that device, playing or paused. Only the device
// picker moves the sound here. Before, every play named this computer, so
// a play on one aria.fm took the sound from another on the same account.

// remoteOf is the device a poll found active when that is another device
// aria.fm can control, playing or paused. known is false for a poll that
// learned nothing, which leaves the last answer standing.
//
// A restricted device takes no commands from the Web API, so a play goes
// here instead, as before. Until this computer's own id is known, a
// snapshot naming a device may be naming this one.
func remoteOf(d pollDecision, in pollInputs) (dev *types.Device, known bool) {
	switch d {
	case pollSkip:
		return nil, false
	case pollBlankRemote:
		if in.ariaDeviceID == "" {
			return nil, false
		}
		if in.ps.Device.ID == "" || in.ps.Device.IsRestricted {
			return nil, true
		}
		dev := in.ps.Device
		return &dev, true
	}
	return nil, true
}

// setRemote records the device aria.fm is the remote of, nil for none,
// and moves the slider with it: to that device's volume as it becomes the
// remote or its volume changes there, back to this computer's as the sound
// comes home (aria.fm-0hrx.43). For remoteVolumeSettle after the slider
// set it, a poll still reading the old volume is let pass.
func (a *App) setRemote(dev *types.Device) {
	a.mu.Lock()
	was := a.remote
	a.remote = dev
	settling := a.now().Sub(a.remoteVolumeSetAt) < remoteVolumeSettle
	a.mu.Unlock()
	switch {
	case dev != nil && (was == nil || was.ID != dev.ID || was.VolumePercent != dev.VolumePercent):
		if !settling || was == nil || was.ID != dev.ID {
			a.emitEvent(VolumeChanged{dev.VolumePercent})
		}
	case dev == nil && was != nil:
		a.emitEvent(VolumeChanged{a.GetLocalVolume()})
	}
}

// remoteVolumeSettle is how long the service's state may go on reporting
// a remote device's volume from before the slider set it.
const remoteVolumeSettle = 3 * time.Second

// setRemoteVolume sets the volume of the device aria.fm is the remote of.
// This computer's own volume, and its stored one, are left alone.
func (a *App) setRemoteVolume(id string, percent int) error {
	if err := a.api.SetVolume(a.ctx, percent, id); err != nil {
		return err
	}
	a.mu.Lock()
	a.remoteVolumeSetAt = a.now()
	if a.remote != nil && a.remote.ID == id {
		dev := *a.remote
		dev.VolumePercent = percent
		a.remote = &dev
	}
	a.mu.Unlock()
	a.emitEvent(VolumeChanged{percent})
	return nil
}

// remoteID is the id of the device aria.fm is the remote of, or "" when
// the sound is here or nowhere.
func (a *App) remoteID() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.remote == nil {
		return ""
	}
	return a.remote.ID
}

// playDeviceWait is how long a play waits for this computer's id, which
// lands 300-900ms after connect.
const playDeviceWait = 2 * time.Second

// playDevice is the device a new play goes to: the one aria.fm is the
// remote of, else this computer, once its id is known. "" is neither.
func (a *App) playDevice() string {
	if id := a.remoteID(); id != "" {
		return id
	}
	return a.waitForDevice(playDeviceWait)
}

// isRemote reports whether id names a device other than this computer.
func (a *App) isRemote(id string) bool {
	return id != "" && id != a.deviceID()
}

// playRemote sends a play to another device. None of this computer's
// recovery applies: it waits for this computer to re-register and would
// replay the play here, and the player here is not the one playing.
func (a *App) playRemote(opts webapi.PlayOptions) error {
	playbackLog.Info("play: issued to another device", "by", callerName(3), "device", opts.DeviceID,
		"uris", len(opts.URIs), "context", opts.ContextURI, "position", opts.PositionMs)
	return a.api.Play(a.ctx, opts)
}

// mirrorRemote shows the device aria.fm is the remote of in the bar, as a
// poll of this computer's own playback would, less what belongs to playing
// here: no play log, no volume pin, no radio top-up, no explicit skip, and
// nothing for the media keys and lock screen, which speak for this
// computer's player.
func (a *App) mirrorRemote(ps *types.PlaybackState) {
	a.observeStopped()
	a.clearAutoplay()
	changed, psJSON := a.stateChanged(ps)
	if !changed {
		return
	}
	var newURI string
	if ps.Item != nil {
		newURI = ps.Item.URI
	}
	a.mu.Lock()
	prevURI := a.lastTrackURI
	wasHere := a.cloudActive
	a.setLastStateLocked(ps, psJSON)
	a.lastTrackURI = newURI
	a.playbackFrozen = false
	a.cloudActive = false
	a.mu.Unlock()
	a.emitEvent(PlaybackChanged{ps})
	if wasHere {
		a.pushMPRISState(nil)
	}
	if newURI != prevURI {
		work.Go(queueLog, "refreshQueue", a.refreshQueue)
	}
}
