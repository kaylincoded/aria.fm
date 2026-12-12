package app

import (
	"errors"
	"testing"

	"aria.fm/internal/mpris"
	"aria.fm/internal/settings"
	"aria.fm/pkg/types"
)

// busStandIn puts a bridge that needs no session bus in mprisOpen's place
// and counts how often one was published. fail makes publishing fail, as
// it does with no bus.
func busStandIn(t *testing.T, fail bool) (opened *int) {
	t.Helper()
	old := mprisOpen
	t.Cleanup(func() { mprisOpen = old })
	opened = new(int)
	mprisOpen = func(string, string, mpris.State, mpris.Callbacks) (*mpris.Server, error) {
		if fail {
			return nil, errors.New("no session bus")
		}
		*opened++
		return &mpris.Server{}, nil
	}
	return opened
}

func (a *App) bridgeUp() bool {
	a.mprisMu.Lock()
	defer a.mprisMu.Unlock()
	return a.mpris != nil
}

func mediaControlsApp(t *testing.T, dir string) *App {
	t.Helper()
	store, err := settings.NewStore(dir)
	if err != nil {
		t.Fatalf("settings.NewStore: %v", err)
	}
	return New(nil, nil, nil, nil, nil, "", store)
}

// The switch turns the bridge at once, both ways, and is kept with the
// settings: an app started over a stored off publishes nothing.
func TestMediaControlsSwitchTurnsTheBridgeAtOnce(t *testing.T) {
	opened := busStandIn(t, false)
	dir := t.TempDir()
	a := mediaControlsApp(t, dir)
	if !a.mediaControlsOn() {
		t.Fatal("a fresh install is out of the system's media controls")
	}
	a.applyMediaControls(a.mediaControlsOn()) // as Startup does
	if !a.bridgeUp() || *opened != 1 {
		t.Fatalf("on by default, the bridge is up=%v after %d publishes", a.bridgeUp(), *opened)
	}
	// On again changes nothing: one bridge, not two.
	if err := a.SetMediaControls(true); err != nil {
		t.Fatal(err)
	}
	if *opened != 1 {
		t.Errorf("switching on what is on published %d times", *opened)
	}

	if err := a.SetMediaControls(false); err != nil {
		t.Fatal(err)
	}
	if a.bridgeUp() {
		t.Error("switched off, the bridge is still up")
	}
	if a.settings.Get().UI.MediaControls {
		t.Error("switched off, the settings still say on")
	}
	// What plays next is pushed at nothing, and the push does not bring
	// the bridge back.
	a.pushMPRISState(&types.PlaybackState{IsPlaying: true})
	a.pushMPRISFromLocal(true)
	if a.bridgeUp() || *opened != 1 {
		t.Errorf("a push with the switch off: up=%v, %d publishes", a.bridgeUp(), *opened)
	}

	// The next launch reads the stored off.
	next := mediaControlsApp(t, dir)
	next.applyMediaControls(next.mediaControlsOn())
	if next.bridgeUp() || *opened != 1 {
		t.Errorf("started over a stored off: up=%v, %d publishes", next.bridgeUp(), *opened)
	}
	if err := next.SetMediaControls(true); err != nil {
		t.Fatal(err)
	}
	if !next.bridgeUp() || *opened != 2 || !next.settings.Get().UI.MediaControls {
		t.Errorf("switched back on: up=%v, %d publishes, stored %v", next.bridgeUp(), *opened, next.settings.Get().UI.MediaControls)
	}
	// Shutdown takes it down, and may be asked twice.
	next.applyMediaControls(false)
	next.applyMediaControls(false)
	if next.bridgeUp() {
		t.Error("the bridge outlived its shutdown")
	}
}

// With no bus to publish on the switch is still kept, and nothing breaks:
// the app runs without the bridge as it always has.
func TestMediaControlsWithNoBus(t *testing.T) {
	busStandIn(t, true)
	a := mediaControlsApp(t, t.TempDir())
	a.applyMediaControls(a.mediaControlsOn())
	if a.bridgeUp() {
		t.Fatal("a bridge with no bus")
	}
	a.pushMPRISState(&types.PlaybackState{IsPlaying: true})
	if err := a.SetMediaControls(false); err != nil {
		t.Fatal(err)
	}
	if err := a.SetMediaControls(true); err != nil {
		t.Fatal(err)
	}
	if !a.settings.Get().UI.MediaControls || a.bridgeUp() {
		t.Errorf("stored %v, up=%v", a.settings.Get().UI.MediaControls, a.bridgeUp())
	}
}

// The row is offered where the build has a bridge, and the app with no
// settings store keeps the default and says the switch cannot be kept.
func TestMediaControlsWhereThereIsABridge(t *testing.T) {
	a := New(nil, nil, nil, nil, nil, "", nil)
	if a.HasMediaControls() != mpris.Supported {
		t.Errorf("HasMediaControls %v on a build whose bridge is supported=%v", a.HasMediaControls(), mpris.Supported)
	}
	if !a.mediaControlsOn() {
		t.Error("with no settings the app is out of the media controls")
	}
	opened := busStandIn(t, false)
	if err := a.SetMediaControls(false); !errors.Is(err, errNoSettings) {
		t.Errorf("with no settings the switch answered %v", err)
	}
	if *opened != 0 {
		t.Error("a switch that could not be kept was applied")
	}
}
