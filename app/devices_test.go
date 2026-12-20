package app

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"aria.fm/internal/webapi"
	"aria.fm/pkg/types"
)

// The list is the music service's, with this computer's id beside it.
func TestDevicesListsThemWithThisOneNamed(t *testing.T) {
	list := []types.Device{{ID: "here", Name: "aria.fm", Type: "Computer", IsActive: true}, {ID: "kitchen", Name: "Kitchen", Type: "Speaker"}}
	f := newFakeAPI().returns("GetDevices", list)
	a := &App{ctx: context.Background(), api: f}
	a.ariaDeviceID = "here"
	got, err := a.Devices()
	if err != nil || got.Here != "here" || !reflect.DeepEqual(got.List, list) {
		t.Fatalf("devices: %+v err=%v", got, err)
	}
	// Before this computer has registered it has no id to name.
	a.ariaDeviceID = ""
	if got, err := a.Devices(); err != nil || got.Here != "" || len(got.List) != 2 {
		t.Errorf("devices before registering: %+v err=%v", got, err)
	}
	down := errors.New("down")
	f.fails("GetDevices", down)
	if got, err := a.Devices(); !errors.Is(err, down) || got != nil {
		t.Errorf("a list that cannot be read: %+v err=%v", got, err)
	}
}

// Moving the sound keeps it as it was: playing goes on playing, paused
// stays paused, and a state that cannot be read starts nothing.
func TestMovingTheSoundKeepsItAsItWas(t *testing.T) {
	for _, c := range []struct {
		name  string
		state *types.PlaybackState
		err   error
		want  []string
	}{
		{"playing here", &types.PlaybackState{Device: types.Device{ID: "here"}, IsPlaying: true},
			nil, []string{"GetPlaybackState()", "TransferPlayback(kitchen, true)"}},
		{"paused here", &types.PlaybackState{Device: types.Device{ID: "here"}},
			nil, []string{"GetPlaybackState()", "TransferPlayback(kitchen, false)"}},
		{"nothing playing anywhere", nil, nil, []string{"GetPlaybackState()", "TransferPlayback(kitchen, false)"}},
		{"a state that cannot be read", nil, errors.New("down"), []string{"GetPlaybackState()", "TransferPlayback(kitchen, false)"}},
		{"already there", &types.PlaybackState{Device: types.Device{ID: "kitchen"}, IsPlaying: true},
			nil, []string{"GetPlaybackState()"}},
	} {
		f := newFakeAPI().returns("GetPlaybackState", c.state)
		if c.err != nil {
			f.fails("GetPlaybackState", c.err)
		}
		a := &App{ctx: context.Background(), api: f}
		a.ariaDeviceID = "here"
		if err := a.moveTo("kitchen"); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if got := f.log(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: asked %v, want %v", c.name, got, c.want)
		}
	}
}

// A play that had not started here is dropped when the sound goes to
// another device, and kept when it comes to this one or the move fails.
func TestMovingAwayDropsThePlayThatHadNotStarted(t *testing.T) {
	pending := func() *App {
		a := &App{ctx: context.Background()}
		a.ariaDeviceID = "here"
		a.unplayed = &issuedPlay{opts: webapi.PlayOptions{DeviceID: "here"}}
		return a
	}
	a := pending()
	a.api = newFakeAPI()
	if err := a.moveTo("kitchen"); err != nil || a.unplayed != nil {
		t.Errorf("moved away: err=%v, the play still waits: %v", err, a.unplayed != nil)
	}
	a = pending()
	a.api = newFakeAPI()
	if err := a.moveTo("here"); err != nil || a.unplayed == nil {
		t.Errorf("moved here: err=%v, the play was dropped: %v", err, a.unplayed == nil)
	}
	a = pending()
	refused := errors.New("refused")
	a.api = newFakeAPI().fails("TransferPlayback", refused)
	if err := a.moveTo("kitchen"); !errors.Is(err, refused) || a.unplayed == nil {
		t.Errorf("a move refused: err=%v, the play was dropped: %v", err, a.unplayed == nil)
	}
	f := newFakeAPI()
	a.api = f
	if err := a.moveTo(""); err == nil || len(f.log()) != 0 {
		t.Errorf("no device: err=%v, asked %v", err, f.log())
	}
}

// The sound is elsewhere when a poll finds another device active, playing
// or paused (aria.fm-0hrx.42: a play goes there), and only when this
// computer's own id is known.
func TestWhereAPollFindsTheSound(t *testing.T) {
	kitchen := types.Device{ID: "kitchen", Name: "Kitchen speaker", Type: "Speaker", IsActive: true}
	there := &types.PlaybackState{Device: kitchen, IsPlaying: true}
	paused := &types.PlaybackState{Device: kitchen}
	nameless := &types.PlaybackState{IsPlaying: true}
	for _, c := range []struct {
		name  string
		d     pollDecision
		in    pollInputs
		want  *types.Device
		known bool
	}{
		{"a poll that learned nothing", pollSkip, pollInputs{ariaDeviceID: "here", ps: there}, nil, false},
		{"another device playing", pollBlankRemote, pollInputs{ariaDeviceID: "here", ps: there}, &kitchen, true},
		{"another device paused", pollBlankRemote, pollInputs{ariaDeviceID: "here", ps: paused}, &kitchen, true},
		{"a device with no id", pollBlankRemote, pollInputs{ariaDeviceID: "here", ps: nameless}, nil, true},
		{"this computer not registered yet", pollBlankRemote, pollInputs{ps: there}, nil, false},
		{"playing here", pollPublish, pollInputs{ariaDeviceID: "here", ps: &types.PlaybackState{Device: types.Device{ID: "here"}, IsPlaying: true}}, nil, true},
		{"nothing playing", pollFreeze, pollInputs{ariaDeviceID: "here"}, nil, true},
		{"the list ended", pollBlankEnded, pollInputs{ariaDeviceID: "here", ps: there}, nil, true},
		{"the queue ran out", pollBlankExhausted, pollInputs{ariaDeviceID: "here", ps: there}, nil, true},
	} {
		got, known := elsewhereOf(c.d, c.in)
		if known != c.known || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v known=%v, want %+v known=%v", c.name, got, known, c.want, c.known)
		}
	}
}

// The window hears where the sound is when that changes, and not on every
// poll that finds it where it was.
func TestTheWindowHearsWhereTheSoundIsOnceEachChange(t *testing.T) {
	// Only playback:elsewhere is counted: becoming a device's remote also
	// moves the slider to its volume (aria.fm-0hrx.43).
	em := &recordingEmitter{}
	a := &App{emit: em}
	kitchen := types.Device{ID: "kitchen", Name: "Kitchen speaker"}
	in := pollInputs{ariaDeviceID: "here", ps: &types.PlaybackState{Device: kitchen, IsPlaying: true}}

	a.noteElsewhere(pollPublish, pollInputs{ariaDeviceID: "here"})
	if em.countOf("playback:elsewhere") != 0 {
		t.Fatalf("playing here from the start emitted %d events", em.countOf("playback:elsewhere"))
	}
	a.noteElsewhere(pollBlankRemote, in)
	a.noteElsewhere(pollBlankRemote, in)
	a.noteElsewhere(pollSkip, in)
	data, ok := em.last("playback:elsewhere")
	if dev, _ := data.(*types.Device); !ok || em.countOf("playback:elsewhere") != 1 || dev == nil || dev.Name != "Kitchen speaker" {
		t.Fatalf("after three polls of the kitchen: %d events, last %+v", em.countOf("playback:elsewhere"), data)
	}
	// Renamed, it is said again; the same device under the same name is not.
	renamed := in
	renamed.ps = &types.PlaybackState{Device: types.Device{ID: "kitchen", Name: "Kitchen"}, IsPlaying: true}
	a.noteElsewhere(pollBlankRemote, renamed)
	if em.countOf("playback:elsewhere") != 2 {
		t.Errorf("a renamed device: %d events, want 2", em.countOf("playback:elsewhere"))
	}
	a.noteElsewhere(pollPublish, pollInputs{ariaDeviceID: "here"})
	a.noteElsewhere(pollPublish, pollInputs{ariaDeviceID: "here"})
	data, _ = em.last("playback:elsewhere")
	if dev, _ := data.(*types.Device); em.countOf("playback:elsewhere") != 3 || dev != nil {
		t.Errorf("back here: %d events, last %+v", em.countOf("playback:elsewhere"), data)
	}
	// Signing out forgets it, and says so once.
	a.noteElsewhere(pollBlankRemote, in)
	a.setElsewhere(nil)
	a.setElsewhere(nil)
	if em.countOf("playback:elsewhere") != 5 || a.elsewhere != nil {
		t.Errorf("forgotten: %d events, still %+v", em.countOf("playback:elsewhere"), a.elsewhere)
	}
	if ev := WireEvent("playback:elsewhere", &kitchen); !reflect.DeepEqual(ev, PlayingElsewhere{&kitchen}) || ev.EventName() != "playback:elsewhere" || ev.Payload() != any(&kitchen) {
		t.Errorf("the event on the wire: %+v", ev)
	}
}

// The poll is what finds the sound: another device playing is told to the
// window, the bar mirrors it (aria.fm-0hrx.42; it was blanked before), a
// device that takes no commands still blanks it, and the sound back here is
// told too.
func TestThePollTellsWhereTheSoundIs(t *testing.T) {
	a, _, em, _ := lifecycleApp(t)
	api := &scriptedPlayback{fakeAPI: newFakeAPI()}
	a.api = api
	a.sessionState = SessionConnected
	a.ariaDeviceID = "here"
	kitchen := types.Device{ID: "kitchen", Name: "Kitchen speaker", Type: "Speaker", IsActive: true}
	track := &types.Track{URI: "track:1", Name: "One", DurationMs: 200_000}

	api.set(&types.PlaybackState{Device: kitchen, IsPlaying: true, Item: track})
	a.pollPlayback()
	data, ok := em.last("playback:elsewhere")
	if dev, _ := data.(*types.Device); !ok || dev == nil || *dev != kitchen {
		t.Fatalf("with the kitchen playing the window heard %+v (%v)", data, ok)
	}
	state, _ := em.last("playback:state")
	if ps, _ := state.(*types.PlaybackState); ps == nil || ps.Item == nil || ps.Item.URI != track.URI || ps.Device.ID != "kitchen" {
		t.Errorf("the bar shows %+v while the kitchen plays, want the kitchen's track", state)
	}

	restricted := kitchen
	restricted.IsRestricted = true
	api.set(&types.PlaybackState{Device: restricted, IsPlaying: true, Item: track})
	a.pollPlayback()
	state, _ = em.last("playback:state")
	if ps, _ := state.(*types.PlaybackState); ps != nil && ps.Item != nil {
		t.Errorf("the bar shows %+v while a device aria.fm cannot control plays", ps.Item)
	}

	api.set(&types.PlaybackState{Device: types.Device{ID: "here"}, IsPlaying: true, Item: track})
	a.pollPlayback()
	data, _ = em.last("playback:elsewhere")
	if dev, _ := data.(*types.Device); dev != nil {
		t.Errorf("with the sound back here the window still hears %+v", dev)
	}
}

// PlayOn is the move, and a move refused is the caller's to say.
func TestPlayOn(t *testing.T) {
	a, _, _, _ := lifecycleApp(t)
	api := &scriptedPlayback{fakeAPI: newFakeAPI()}
	a.api = api
	a.ariaDeviceID = "here"
	api.set(&types.PlaybackState{Device: types.Device{ID: "here"}, IsPlaying: true})
	if err := a.PlayOn("kitchen"); err != nil {
		t.Fatal(err)
	}
	if got := api.log(); !reflect.DeepEqual(got, []string{"TransferPlayback(kitchen, true)"}) {
		t.Errorf("playing on the kitchen asked %v", got)
	}
	refused := errors.New("refused")
	api.fails("TransferPlayback", refused)
	if err := a.PlayOn("tv"); !errors.Is(err, refused) {
		t.Errorf("a move refused returned %v", err)
	}
}

// Whoever signs in next is listening nowhere yet.
func TestSigningOutForgetsWhereTheSoundWas(t *testing.T) {
	a, _, _, _ := credApp(t)
	em := a.emit.(*recordingEmitter)
	a.setElsewhere(&types.Device{ID: "kitchen", Name: "Kitchen speaker"})
	if err := a.SignOut(); err != nil {
		t.Fatal(err)
	}
	data, ok := em.last("playback:elsewhere")
	if dev, _ := data.(*types.Device); !ok || dev != nil || a.elsewhere != nil {
		t.Errorf("after signing out the sound is still on %+v", a.elsewhere)
	}
}
