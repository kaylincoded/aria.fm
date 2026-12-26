package app

import (
	"errors"
	"slices"

	"aria.fm/pkg/types"
)

// Where the sound is, and moving it (aria.fm-0hrx.5). The music service
// keeps one list of the devices an account can play on, this computer among
// them, and one of them at most is the active one. The rest of this package
// is about this computer being that one; this file is about the others.
//
// While another device is the active one, aria.fm is its remote: plays,
// the transport and the queue go to it, and the bar mirrors it (remote.go,
// aria.fm-0hrx.42). The volume does not yet: it is this computer's own.

// Devices is where the account's sound can go: every device the music
// service lists, and which of them is this one.
type Devices struct {
	// Here is this computer's id in List, "" while it has not registered
	// with the music service.
	Here string
	List []types.Device
}

// Devices asks the music service which devices the account can play on.
func (a *App) Devices() (*Devices, error) {
	list, err := a.api.GetDevices(a.ctx)
	if err != nil {
		return nil, err
	}
	if a.standIn() != nil {
		// The engine's own device plays nothing now.
		list = slices.DeleteFunc(list, func(d types.Device) bool { return d.Name == connectDeviceName() && !a.isHere(d) })
	}
	return &Devices{Here: a.deviceID(), List: list}, nil
}

// PlayOn moves the sound to the device with this id, this computer's
// included, as it is: what was playing goes on playing there, and what was
// paused stays paused.
func (a *App) PlayOn(deviceID string) error {
	if err := a.moveTo(deviceID); err != nil {
		return err
	}
	// The bar should not wait out a poll to learn where the sound went.
	a.reconcilePlayback()
	return nil
}

// moveTo is PlayOn without the polls after it.
func (a *App) moveTo(deviceID string) error {
	if deviceID == "" {
		return errors.New("app: no device to play on")
	}
	// The transfer either starts the device or leaves it as it finds it, so
	// which to ask for is whatever is true now. A state that cannot be read
	// moves the sound without starting it.
	playing := false
	if ps, err := a.api.GetPlaybackState(a.ctx); err == nil && ps != nil {
		if ps.Device.ID == deviceID {
			return nil
		}
		playing = ps.IsPlaying
	}
	if err := a.api.TransferPlayback(a.ctx, deviceID, playing); err != nil {
		return err
	}
	if deviceID != a.deviceID() {
		// A play that had not started here is no longer wanted here: a
		// reconnect must not start it under the device now playing.
		a.mu.Lock()
		a.unplayed = nil
		a.mu.Unlock()
	}
	playbackLog.Info("devices: moved the sound", "here", deviceID == a.deviceID(), "playing", playing)
	return nil
}

// PlayingElsewhere is the device the sound is on when it is not this one:
// playback:elsewhere. A nil Device is nowhere else: here, or nowhere.
type PlayingElsewhere struct{ Device *types.Device }

func (PlayingElsewhere) EventName() string { return "playback:elsewhere" }
func (e PlayingElsewhere) Payload() any    { return e.Device }

// elsewhereOf is the device a poll found the sound coming out of when that
// is not this computer. known is false for a poll that learned nothing, which
// leaves the last answer standing.
//
// It is another device only when this computer's own id is known: until
// then a snapshot naming a device may be naming this one.
func elsewhereOf(d pollDecision, in pollInputs) (dev *types.Device, known bool) {
	switch d {
	case pollSkip:
		return nil, false
	case pollBlankRemote:
		if in.ariaDeviceID == "" {
			return nil, false
		}
		// Paused counts: a play goes there (remote.go), so the window says
		// where it will go (aria.fm-0hrx.42).
		if in.ps.Device.ID == "" {
			return nil, true
		}
		dev := in.ps.Device
		return &dev, true
	}
	return nil, true
}

// noteElsewhere keeps what a poll learned about where the sound is.
func (a *App) noteElsewhere(d pollDecision, in pollInputs) {
	if dev, known := elsewhereOf(d, in); known {
		a.setElsewhere(dev)
	}
	if dev, known := remoteOf(d, in); known {
		a.setRemote(dev)
	}
}

// setElsewhere records the device the sound is on when it is not this one,
// nil for none, and tells the window when that changed.
func (a *App) setElsewhere(dev *types.Device) {
	a.mu.Lock()
	was := a.elsewhere
	same := (was == nil) == (dev == nil) && (dev == nil || (was.ID == dev.ID && was.Name == dev.Name))
	a.elsewhere = dev
	a.mu.Unlock()
	if !same {
		a.emitEvent(PlayingElsewhere{dev})
	}
}
