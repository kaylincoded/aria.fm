package window

import (
	"slices"
	"sync"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

// fixtureHere is the id the fixture's own computer has in its device list.
const fixtureHere = "fixture-device-here"

// fixtureDeviceList is the devices the fixture's account can play on
// (aria.fm-0hrx.5): this computer, which is the one playing, three it can
// move the sound to, and one that takes no orders from another device.
var fixtureDeviceList = []types.Device{
	{ID: fixtureHere, Name: "aria.fm", Type: "Computer", IsActive: true},
	{ID: "fixture-device-kitchen", Name: "Kitchen speaker", Type: "Speaker"},
	{ID: "fixture-device-tv", Name: "Living room TV", Type: "TV"},
	{ID: "fixture-device-phone", Name: "Pixel 9", Type: "Smartphone"},
	{ID: "fixture-device-office", Name: "Office speaker", Type: "Speaker", IsRestricted: true},
}

// fixtureDevices is the fixture's device list and what a test makes of it.
type fixtureDevices struct {
	mu sync.Mutex
	// list is the devices in place of fixtureDeviceList, once a test or a
	// move has set it.
	list []types.Device
	set  bool
	// here is this computer's id as the fixture reports it: fixtureHere
	// unless unregistered is set.
	unregistered bool
	// err fails Devices, moveErr fails PlayOn, and gate, when set, holds
	// PlayOn open until it is closed.
	err, moveErr error
	gate         chan struct{}
	// fetches counts the lists asked for.
	fetches int
}

// use sets the fixture's devices, for a test.
func (d *fixtureDevices) use(list []types.Device) {
	d.mu.Lock()
	d.list, d.set = slices.Clone(list), true
	d.mu.Unlock()
}

func (d *fixtureDevices) current() []types.Device {
	if !d.set {
		return slices.Clone(fixtureDeviceList)
	}
	return slices.Clone(d.list)
}

func (f *fixture) Devices() (*app.Devices, error) {
	f.record("devices")
	d := &f.devices
	d.mu.Lock()
	defer d.mu.Unlock()
	d.fetches++
	if d.err != nil {
		return nil, d.err
	}
	out := &app.Devices{Here: fixtureHere, List: d.current()}
	if d.unregistered {
		out.Here = ""
	}
	return out, nil
}

// PlayOn makes the named device the active one, as a transfer does.
func (f *fixture) PlayOn(id string) error {
	f.record("play-on:" + id)
	d := &f.devices
	if d.gate != nil {
		fixtureHold(d.gate)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.moveErr != nil {
		return d.moveErr
	}
	list := d.current()
	for i := range list {
		list[i].IsActive = list[i].ID == id
	}
	d.list, d.set = list, true
	return nil
}
