package window

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

// devicesShell is a shell with the devices panel open on the fixture's
// list.
func devicesShell(t *testing.T, w, h int) (*Shell, *ui.Tester, chan string) {
	t.Helper()
	s, tt, calls := newTestShell(t, w, h, false)
	edit(s, tt, func() { s.showPanel(panelDevices) })
	arrive(tt)
	return s, tt, calls
}

// inkIn is whether anything in r is drawn in the color.
func inkIn(tt *ui.Tester, r ui.Rect, c style.Color) bool {
	img, want := tt.Image(), toRGBA(c)
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if closeTo(img.RGBAAt(x, y), want) {
				return true
			}
		}
	}
	return false
}

// textsFrom is the texts from head on.
func textsFrom(t *testing.T, tt *ui.Tester, head string) []string {
	t.Helper()
	texts := tt.Texts()
	i := slices.Index(texts, head)
	if i < 0 {
		t.Fatalf("no %q in %q", head, texts)
	}
	return texts[i:]
}

// The bar's button opens the panel, which reads the list once and shows
// the device being listened on, then the others under one heading.
func TestDevicesPanelOpensFromTheBar(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	drain(calls)
	tap(t, tt, "Toggle devices")
	if !s.devicesOpen {
		t.Fatal("the bar's devices button didn't open the panel")
	}
	if got := called(calls); !slices.Equal(got, []string{"devices"}) {
		t.Errorf("opening the panel called %q", got)
	}
	got := textsFrom(t, tt, "LISTENING ON")
	want := []string{
		"LISTENING ON", "This computer", "aria.fm",
		"OTHER DEVICES",
		"Play on Kitchen speaker", "Kitchen speaker", "Speaker",
		"Play on Living room TV", "Living room TV", "TV",
		"Play on Pixel 9", "Pixel 9", "Phone",
		"Office speaker", deviceRestricted,
	}
	if !slices.Equal(got, want) {
		t.Errorf("the panel reads\n %q, want\n %q", got, want)
	}
	// The frames after ask for nothing more.
	settle(tt)
	if got := called(calls); len(got) != 0 {
		t.Errorf("the open panel kept calling the backend: %q", got)
	}
	shot(t, tt, "devices-1280")
	tap(t, tt, "Close devices")
	if s.devicesOpen || shows(tt, "LISTENING ON") {
		t.Errorf("the panel stayed up: open %v", s.devicesOpen)
	}
}

// The button stands just before the queue's, in the bar and in the
// narrow bar's More sheet, and opening the panel from the sheet shuts the
// sheet.
func TestDevicesButtonStandsBeforeTheQueues(t *testing.T) {
	for _, w := range []int{1600, 1280, 1024, 900, 768} {
		_, tt, _ := newTestShell(t, w, 800, false)
		arrive(tt)
		d, q := place(t, tt, "Toggle devices"), place(t, tt, "Toggle queue")
		// 8 apart at every width: with no lyrics button in the bar the
		// cell from md to lg has room for the lg's gap (aria.fm-0hrx.27).
		const gap = 8
		if d.X+d.W+gap != q.X || d.Y != q.Y || d.W != q.W || d.H != q.H {
			t.Errorf("%d wide: devices at %+v, the queue's at %+v", w, d, q)
		}
	}
	s, tt, _ := newTestShell(t, 420, 800, false)
	arrive(tt)
	if shows(tt, "Toggle devices") {
		t.Fatal("the narrow bar has a devices button outside its sheet")
	}
	tap(t, tt, "More controls")
	d, q := place(t, tt, "Toggle devices"), place(t, tt, "Toggle queue")
	if d.X >= q.X || d.Y != q.Y {
		t.Errorf("in the sheet: devices at %+v, the queue's at %+v", d, q)
	}
	shot(t, tt, "devices-sheet-420")
	tap(t, tt, "Toggle devices")
	if !s.devicesOpen || s.moreOpen {
		t.Errorf("from the sheet: panel %v, sheet %v", s.devicesOpen, s.moreOpen)
	}
	shot(t, tt, "devices-420")
}

// The bar's right side holds everything it is given at every width that
// has one: nothing is pushed past its own cell into the transport or the
// window's edge.
func TestBarRightSideHoldsTheDevicesButton(t *testing.T) {
	for _, w := range []int{1600, 1280, 1024, 1023, 900, 768} {
		_, tt, _ := newTestShell(t, w, 800, false)
		arrive(tt)
		vol := place(t, tt, "Volume")
		if right := vol.X + vol.W; right != float32(w)-16 {
			t.Errorf("%d wide: the volume ends at %.1f, the bar's padding at %d", w, right, w-16)
		}
		side := float32(barSideMD)
		first := place(t, tt, "Toggle devices")
		if w >= bpLG {
			side = barSideLG
			first = place(t, tt, "2:31 /")
		}
		if left := float32(w) - 16 - side; first.X < left {
			t.Errorf("%d wide: the right side starts at %.1f, %.1f outside its cell", w, first.X, left-first.X)
		}
		// The two sides are one width, so the transport stays centered.
		play := place(t, tt, "Pause")
		if c := play.X + play.W/2; c != float32(w)/2 {
			t.Errorf("%d wide: the transport is centered on %.1f", w, c)
		}
	}
}

// Choosing a device moves the sound there: the row says so while the move
// is made, no second move starts meanwhile, and the list read afterwards
// has that device first and this computer among the others, to bring the
// sound back.
func TestChoosingADeviceMovesTheSoundThere(t *testing.T) {
	s, tt, calls := devicesShell(t, 1280, 800)
	f := s.b.(*fixture)
	gate := make(chan struct{})
	f.devices.gate = gate
	drain(calls)
	tap(t, tt, "Play on Kitchen speaker")
	if got := called(calls); !slices.Equal(got, []string{"play-on:fixture-device-kitchen"}) {
		t.Fatalf("choosing the kitchen called %q", got)
	}
	if got := textsFrom(t, tt, "Kitchen speaker")[1]; got != "Connecting…" {
		t.Errorf("while the move is made the row says %q", got)
	}
	shot(t, tt, "devices-connecting")
	tap(t, tt, "Play on Pixel 9")
	if got := called(calls); len(got) != 0 {
		t.Errorf("a second device chosen mid-move called %q", got)
	}
	openGate(gate)
	arrive(tt)
	if got := called(calls); !slices.Equal(got, []string{"devices"}) {
		t.Errorf("after the move the panel called %q", got)
	}
	got := textsFrom(t, tt, "LISTENING ON")
	want := []string{"LISTENING ON", "Kitchen speaker", "Speaker", "OTHER DEVICES", "Play on This computer", "This computer", "aria.fm"}
	if !slices.Equal(got[:len(want)], want) {
		t.Errorf("after the move the panel reads %q", got)
	}
	shot(t, tt, "devices-moved")
	f.devices.gate = nil
	tap(t, tt, "Play on This computer")
	if got := called(calls); !slices.Equal(got, []string{"play-on:" + fixtureHere, "devices"}) {
		t.Errorf("bringing it back called %q", got)
	}
	if got := textsFrom(t, tt, "LISTENING ON")[1]; got != "This computer" {
		t.Errorf("brought back, the panel is listening on %q", got)
	}
}

// A move the music service refuses says so, and leaves the list as it was.
func TestAMoveRefusedSaysSo(t *testing.T) {
	s, tt, _ := devicesShell(t, 1280, 800)
	f := s.b.(*fixture)
	f.devices.moveErr = errors.New("refused")
	before := textsFrom(t, tt, "LISTENING ON")
	tap(t, tt, "Play on Kitchen speaker")
	if got := toastTexts(tt, "Could not play on Kitchen speaker"); len(got) != 1 {
		t.Errorf("a refused move toasts %q among %q", got, tt.Texts())
	}
	if shows(tt, "Connecting…") || devicesState(s).moving != "" {
		t.Error("the row is still connecting after the move was refused")
	}
	after := textsFrom(t, tt, "LISTENING ON")
	if !slices.Equal(after[:len(before)], before) {
		t.Errorf("after a refused move the panel reads %q", after)
	}
}

// The device being listened on is in the playing color and is no button;
// one that cannot be controlled is dimmed, says so, and takes no click.
func TestDeviceRowsSayWhatTheyAre(t *testing.T) {
	s, tt, calls := devicesShell(t, 1280, 800)
	on, other, held := place(t, tt, "This computer"), place(t, tt, "Pixel 9"), place(t, tt, "Office speaker")
	if !inkIn(tt, on, s.k.Primary) || inkIn(tt, on, s.k.Foreground) {
		t.Error("the device being listened on is not in the playing color")
	}
	if !inkIn(tt, other, s.k.Foreground) || inkIn(tt, other, s.k.Primary) {
		t.Error("another device is not in the text color")
	}
	if inkIn(tt, held, s.k.Foreground) || inkIn(tt, held, s.k.Primary) {
		t.Error("a device that cannot be controlled is not dimmed")
	}
	for _, name := range []string{"This computer", "Office speaker"} {
		if shows(tt, "Play on "+name) {
			t.Errorf("%q is a button", name)
		}
	}
	drain(calls)
	tt.ClickAt(ui.Point{X: held.X + held.W/2, Y: held.Y + held.H/2})
	tt.ClickAt(ui.Point{X: on.X + on.W/2, Y: on.Y + on.H/2})
	arrive(tt)
	if got := called(calls); len(got) != 0 {
		t.Errorf("rows that are no buttons called %q", got)
	}
}

// With nowhere else to play the panel says so and what to try, and offers
// no help page it does not have.
func TestNoOtherDevices(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	f := s.b.(*fixture)
	f.devices.use(fixtureDeviceList[:1])
	edit(s, tt, func() { s.showPanel(panelDevices) })
	arrive(tt)
	got := textsFrom(t, tt, "LISTENING ON")
	want := append([]string{"LISTENING ON", "This computer", "aria.fm", "No other devices found."}, devicesHelp...)
	if !slices.Equal(got[:min(len(got), len(want))], want) {
		t.Errorf("with no other device the panel reads %q", got)
	}
	for _, not := range []string{"OTHER DEVICES", "More help"} {
		if shows(tt, not) {
			t.Errorf("with no other device the panel shows %q", not)
		}
	}
	shot(t, tt, "devices-none")
	// Nothing listed at all, this computer not yet among them.
	f.devices.use(nil)
	f.devices.unregistered = true
	tt.Advance(devicesEvery)
	arrive(tt)
	if shows(tt, "LISTENING ON") || !shows(tt, "No other devices found.") {
		t.Errorf("with an empty list the panel reads %q", tt.Texts())
	}
}

// The list is split by what it says and nothing else: the active device
// is the one listened on; with none active it is this computer; with
// neither there is no such device.
func TestDevicesSplit(t *testing.T) {
	list := func(active string) []types.Device {
		out := slices.Clone(fixtureDeviceList)
		for i := range out {
			out[i].IsActive = out[i].ID == active
		}
		return out
	}
	for _, c := range []struct {
		name, here, active, on string
		others                 int
	}{
		{"this computer playing", fixtureHere, fixtureHere, fixtureHere, 4},
		{"the kitchen playing", fixtureHere, "fixture-device-kitchen", "fixture-device-kitchen", 4},
		{"nothing playing", fixtureHere, "", fixtureHere, 4},
		{"nothing playing, not registered", "", "", "", 5},
		{"the kitchen playing, not registered", "", "fixture-device-kitchen", "fixture-device-kitchen", 4},
	} {
		on, others := devicesSplit(&app.Devices{Here: c.here, List: list(c.active)})
		got := ""
		if on != nil {
			got = on.ID
		}
		if got != c.on || len(others) != c.others {
			t.Errorf("%s: listening on %q with %d others, want %q with %d", c.name, got, len(others), c.on, c.others)
		}
		for _, o := range others {
			if o == on {
				t.Errorf("%s: the device listened on is among the others", c.name)
			}
		}
	}
	if on, others := devicesSplit(&app.Devices{}); on != nil || len(others) != 0 {
		t.Errorf("an empty list: %+v, %d others", on, len(others))
	}
}

// A device is named as the music service names it, with its kind under
// it; this computer is named for what it is; a kind this app does not know
// is left unsaid.
func TestDeviceWords(t *testing.T) {
	for _, c := range []struct {
		d          types.Device
		name, kind string
	}{
		{types.Device{ID: fixtureHere, Name: "aria.fm", Type: "Computer"}, "This computer", "aria.fm"},
		{types.Device{ID: "a", Name: "Den", Type: "Computer"}, "Den", "Computer"},
		{types.Device{ID: "b", Name: "Pixel 9", Type: "Smartphone"}, "Pixel 9", "Phone"},
		{types.Device{ID: "c", Name: "Slate", Type: "tablet"}, "Slate", "Tablet"},
		{types.Device{ID: "d", Name: "Kitchen", Type: "CastAudio"}, "Kitchen", "Speaker"},
		{types.Device{ID: "e", Name: "Console", Type: "GameConsole"}, "Console", "Game console"},
		{types.Device{ID: "f", Name: "Hi-fi", Type: "AVR"}, "Hi-fi", "Receiver"},
		{types.Device{ID: "g", Name: "Thing", Type: "Hologram"}, "Thing", ""},
		{types.Device{ID: "h", Name: "Thing"}, "Thing", ""},
	} {
		if name, kind := deviceWords(&c.d, fixtureHere); name != c.name || kind != c.kind {
			t.Errorf("%+v reads %q, %q; want %q, %q", c.d, name, kind, c.name, c.kind)
		}
	}
	// Before this computer has an id nothing is called this computer.
	d := types.Device{Name: "Nameless", Type: "Speaker"}
	if name, _ := deviceWords(&d, ""); name != "Nameless" {
		t.Errorf("with no id here, a device with none reads %q", name)
	}
	// Every kind's glyph is one the app draws.
	for _, typ := range []string{"Computer", "Smartphone", "Tablet", "TV", "STB", "GameConsole", "Speaker", "AVR", "AudioDongle", "Automobile", "CastVideo", "CastAudio", ""} {
		glyph, _ := deviceKind(typ)
		if _, ok := lucideGen[glyph]; !ok {
			t.Errorf("%q is drawn with %q, which is no glyph", typ, glyph)
		}
	}
}

// A list that cannot be read says so and offers another try.
func TestDevicesThatCannotBeRead(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	f := s.b.(*fixture)
	f.devices.err = errors.New("down")
	edit(s, tt, func() { s.showPanel(panelDevices) })
	arrive(tt)
	if !shows(tt, "Couldn't load your devices") || shows(tt, "LISTENING ON") {
		t.Fatalf("with the list unreadable the panel reads %q", tt.Texts())
	}
	shot(t, tt, "devices-error")
	// The frame loop is no retry timer.
	drain(calls)
	tt.Advance(3 * devicesEvery)
	arrive(tt)
	if got := called(calls); len(got) != 0 {
		t.Errorf("a failed list was asked for again unasked: %q", got)
	}
	f.devices.mu.Lock()
	f.devices.err = nil
	f.devices.mu.Unlock()
	tap(t, tt, "Try again")
	if !shows(tt, "LISTENING ON") || shows(tt, "Couldn't load your devices") {
		t.Errorf("after trying again the panel reads %q", tt.Texts())
	}
}

// Devices come and go without telling this computer, so the open panel
// reads the list again every few seconds, and when it is opened again; the
// shut one asks for nothing.
func TestDevicesAreReadAgainWhileThePanelIsOpen(t *testing.T) {
	s, tt, calls := devicesShell(t, 1280, 800)
	f := s.b.(*fixture)
	drain(calls)
	// devicesShell left it a second old.
	tt.Advance(devicesEvery / 2)
	settle(tt)
	if got := called(calls); len(got) != 0 {
		t.Errorf("read again before %v had passed: %q", devicesEvery, got)
	}
	f.devices.use(append(slices.Clone(fixtureDeviceList), types.Device{ID: "fixture-device-car", Name: "Car", Type: "Automobile"}))
	tt.Advance(devicesEvery / 2)
	settle(tt)
	if got := called(calls); !slices.Equal(got, []string{"devices"}) {
		t.Errorf("after %v the open panel called %q", devicesEvery, got)
	}
	if !shows(tt, "Play on Car") {
		t.Errorf("a device that appeared is not in the panel: %q", tt.Texts())
	}
	edit(s, tt, func() { s.showPanel("") })
	arrive(tt)
	tt.Advance(3 * devicesEvery)
	arrive(tt)
	if got := called(calls); len(got) != 0 {
		t.Errorf("the shut panel called %q", got)
	}
	f.devices.use(fixtureDeviceList)
	edit(s, tt, func() { s.showPanel(panelDevices) })
	arrive(tt)
	if got := called(calls); !slices.Equal(got, []string{"devices"}) {
		t.Errorf("opened again, the panel called %q", got)
	}
	if shows(tt, "Play on Car") {
		t.Error("opened again, the panel shows a device that has gone")
	}
	// Opening it is itself a reason to look, however lately it looked.
	edit(s, tt, func() { s.showPanel("") })
	settle(tt)
	edit(s, tt, func() { s.showPanel(panelDevices) })
	settle(tt)
	if got := called(calls); !slices.Equal(got, []string{"devices"}) {
		t.Errorf("shut and opened at once, the panel called %q", got)
	}
}

// While another device plays, the button is in the playing color and says
// where, the resting bar says so in place of "Nothing playing", and the
// open panel reads its list again. When the sound is back, or the session
// ends, all of that goes.
func TestTheBarSaysWhereTheSoundIs(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, true)
	arrive(tt)
	kitchen := &types.Device{ID: "fixture-device-kitchen", Name: "Kitchen speaker", Type: "Speaker", IsActive: true}
	btn := place(t, tt, "Toggle devices")
	if inkIn(tt, btn, s.k.Primary) || !shows(tt, "Nothing playing") {
		t.Fatal("at rest the devices button is in the playing color, or the bar does not say nothing is playing")
	}
	pbEmitter(s).Emit(app.WireEvent("playback:elsewhere", kitchen))
	arrive(tt)
	btn = place(t, tt, "Toggle devices, playing on Kitchen speaker")
	if !inkIn(tt, btn, s.k.Primary) {
		t.Error("with the kitchen playing the devices button is not in the playing color")
	}
	if !shows(tt, "Playing on Kitchen speaker") || shows(tt, "Nothing playing") {
		t.Errorf("with the kitchen playing the bar reads %q", tt.Texts())
	}
	shot(t, tt, "devices-elsewhere-bar")
	// The open panel hears it too.
	s.b.(*fixture).devices.use([]types.Device{fixtureDeviceList[0], *kitchen})
	edit(s, tt, func() { s.showPanel(panelDevices) })
	arrive(tt)
	drain(calls)
	pbEmitter(s).Emit(app.PlayingElsewhere{})
	arrive(tt)
	if got := called(calls); !slices.Equal(got, []string{"devices"}) {
		t.Errorf("the sound moving under the open panel called %q", got)
	}
	edit(s, tt, func() { s.showPanel("") })
	arrive(tt)
	btn = place(t, tt, "Toggle devices")
	if inkIn(tt, btn, s.k.Primary) || !shows(tt, "Nothing playing") || s.playingElsewhere() != nil {
		t.Errorf("with the sound back the bar reads %q", tt.Texts())
	}
	pbEmitter(s).Emit(app.PlayingElsewhere{Device: kitchen})
	arrive(tt)
	edit(s, tt, func() { s.resetSession() })
	if s.playingElsewhere() != nil {
		t.Error("the next session starts out playing on the last one's device")
	}
}

// While another device plays, the bar's devices button says its name, as
// the frame's panel B draws it: in the playing color, the button grown
// leftward only, so its right edge, its height and everything to its right
// stay where they were. A long name is cut to its room and keeps clear of
// the bar's left cell; the whole name is in the button's label. Below lg
// the cell has no room for it.
func TestTheDevicesButtonNamesTheDevice(t *testing.T) {
	long := "The speaker at the far end of the long hall"
	for _, w := range []int{1600, 1280, 1024, 900, 768} {
		for _, name := range []string{"Kitchen speaker", long} {
			s, tt, _ := newTestShell(t, w, 800, true)
			arrive(tt)
			before := place(t, tt, "Toggle devices")
			queue, vol := place(t, tt, "Toggle queue"), place(t, tt, "Volume")
			if shows(tt, name) {
				t.Fatalf("%d wide: the bar names %q before anything plays there", w, name)
			}
			pbEmitter(s).Emit(app.PlayingElsewhere{Device: &types.Device{ID: "fixture-device-far", Name: name, Type: "Speaker", IsActive: true}})
			arrive(tt)
			btn := place(t, tt, "Toggle devices, playing on "+name)
			if w < bpLG {
				// From md to lg the cell has no room for a name: the
				// button keeps its size and takes the playing color.
				if btn != before || shows(tt, name) || !inkIn(tt, btn, s.k.Primary) {
					t.Errorf("%d wide, %q: the button went from %+v to %+v, named %v", w, name, before, btn, shows(tt, name))
				}
				continue
			}
			if btn.X+btn.W != before.X+before.W || btn.Y != before.Y || btn.H != before.H {
				t.Errorf("%d wide, %q: the button went from %+v to %+v", w, name, before, btn)
			}
			if btn.W <= before.W {
				t.Errorf("%d wide, %q: the button is no wider for the name (%+v)", w, name, btn)
			}
			if place(t, tt, "Toggle queue") != queue || place(t, tt, "Volume") != vol {
				t.Errorf("%d wide, %q: the name moved the controls to its right", w, name)
			}
			if !inkIn(tt, btn, s.k.Primary) {
				t.Errorf("%d wide, %q: the named button is not in the playing color", w, name)
			}
			// A long name is cut to the room it is given (the text keeps
			// the whole name; the drawing ends in an ellipsis).
			n := place(t, tt, name)
			if n.X < btn.X || n.X+n.W > btn.X+btn.W || n.W > deviceNameMax {
				t.Errorf("%d wide, %q: the name at %+v, the button at %+v", w, name, n, btn)
			}
			side := float32(barSideMD)
			if w >= bpLG {
				side = barSideLG
			}
			if btn.X < 16+side {
				t.Errorf("%d wide, %q: the button starts at %.1f, over the left cell's end at %.1f", w, name, btn.X, 16+side)
			}
			shot(t, tt, "devices-named-"+itoa(w))
		}
	}
}

// Alt+Shift+D opens and shuts the panel, as the frame has it.
func TestDevicesChord(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	arrive(tt)
	tt.Key(ui.Alt|ui.Shift, ui.KeyD)
	arrive(tt)
	if !s.devicesOpen {
		t.Fatal("Alt+Shift+D did not open the devices panel")
	}
	tt.Key(ui.Alt|ui.Shift, ui.KeyD)
	arrive(tt)
	if s.devicesOpen {
		t.Error("Alt+Shift+D did not shut the open panel")
	}
	edit(s, tt, func() { s.showPanel(panelQueue) })
	tt.Key(ui.Alt|ui.Shift, ui.KeyD)
	arrive(tt)
	if !s.devicesOpen || s.queueOpen {
		t.Errorf("over the queue: devices %v, queue %v", s.devicesOpen, s.queueOpen)
	}
}

// The panel's copy names no kind of control it does not have: nothing in
// it speaks of the volume, the transport or the network.
func TestDevicesCopyPromisesNothingItCannotDo(t *testing.T) {
	_, tt, _ := devicesShell(t, 1280, 800)
	copy := strings.ToLower(strings.Join(textsFrom(t, tt, "LISTENING ON"), "\n") + "\n" + strings.Join(devicesHelp, "\n"))
	for _, not := range []string{"volume", "control it", "remote", "wi-fi", "network", "cast"} {
		if strings.Contains(copy, not) {
			t.Errorf("the devices panel speaks of %q: %q", not, copy)
		}
	}
}

// TestDevicesScreenshots writes the panel at the widths the layout changes
// at, and holds it inside the window at each.
func TestDevicesScreenshots(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{1600, 900}, {1100, 760}, {800, 700}, {420, 760}, {340, 600}} {
		_, tt, _ := devicesShell(t, sz.w, sz.h)
		for _, text := range []string{"Devices", "This computer", "Kitchen speaker", deviceRestricted, "Close devices"} {
			if r := place(t, tt, text); r.X < float32(sz.w-320) || r.X+r.W > float32(sz.w) {
				t.Errorf("%dx%d: %q at %.0f..%.0f is outside the panel", sz.w, sz.h, text, r.X, r.X+r.W)
			}
		}
		shot(t, tt, fmt.Sprintf("devices-%dx%d", sz.w, sz.h))
	}
}
