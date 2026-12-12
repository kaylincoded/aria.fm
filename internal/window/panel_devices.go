package window

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

func init() { registerPanel(panelDevices, (*Shell).devicesPanel) }

// The devices panel (aria.fm-0hrx.5): where the sound is, and moving it.
// It stands where the queue does and is built from its parts: the device
// being listened on first, then the others the music service lists for the
// account, each a row that moves the sound there.
//
// What a row cannot promise is left unsaid: aria.fm's transport, seek bar
// and volume speak to this computer's player, so while another device plays
// the bar is at rest and says where the sound is.

const (
	devicesKey = "devices"
	// devicesEvery is how often the open panel asks for the list again:
	// devices come and go without telling this computer.
	devicesEvery = 5 * time.Second
)

// devicesPanel is what the panel keeps between frames.
type devicesPanel struct {
	// elsewhere is the device the sound is coming out of when it is not
	// this computer (app.PlayingElsewhere), nil otherwise. The bar reads it
	// with the panel shut.
	elsewhere *types.Device
	// moving is the id of the device the sound is on its way to, "" with
	// no move under way.
	moving string
	// shown is whether the panel was open the frame before, asked when it
	// last asked for the list, and stale that the list in hand is known to
	// be behind: the sound has moved since it was read.
	shown, stale bool
	asked        time.Time
}

func devicesState(s *Shell) *devicesPanel {
	return featureState(s, "devices", func() *devicesPanel { return &devicesPanel{} })
}

// playingElsewhere is the device the sound is on when it is not this
// computer, nil when it is here or nowhere.
func (s *Shell) playingElsewhere() *types.Device { return devicesState(s).elsewhere }

// setElsewhere takes the app's word on where the sound is. The panel's
// list is behind then: the device at its head has changed.
func (s *Shell) setElsewhere(d *types.Device) {
	st := devicesState(s)
	st.elsewhere, st.stale = d, true
}

func fetchDevices(b Backend) (*app.Devices, error) { return b.Devices() }

// deviceKind is the glyph and the word for a device of the type the music
// service gives it. A type this does not know is drawn as a speaker and
// called nothing.
func deviceKind(typ string) (glyph, word string) {
	switch strings.ToLower(typ) {
	case "computer":
		return "laptop", "Computer"
	case "smartphone":
		return "smartphone", "Phone"
	case "tablet":
		return "smartphone", "Tablet"
	case "tv", "castvideo":
		return "tv", "TV"
	case "stb":
		return "tv", "Set-top box"
	case "gameconsole":
		return "tv", "Game console"
	case "speaker", "castaudio":
		return "speaker", "Speaker"
	case "avr":
		return "speaker", "Receiver"
	case "audiodongle":
		return "speaker", "Audio adapter"
	case "automobile":
		return "speaker", "Car"
	}
	return "speaker", ""
}

// deviceWords is a device's name and the line under it as the panel says
// them: this computer by what it is, not by the name it registered under.
func deviceWords(d *types.Device, here string) (name, kind string) {
	if d.ID == here && here != "" {
		return "This computer", "aria.fm"
	}
	_, kind = deviceKind(d.Type)
	return d.Name, kind
}

// devicesSplit is the list as the panel shows it: the device being
// listened on, then the rest in the service's order. That is the active
// device, or this computer when none is active: sound started now comes
// out here.
func devicesSplit(d *app.Devices) (on *types.Device, others []*types.Device) {
	for i := range d.List {
		if d.List[i].IsActive {
			on = &d.List[i]
			break
		}
	}
	if on == nil && d.Here != "" {
		for i := range d.List {
			if d.List[i].ID == d.Here {
				on = &d.List[i]
				break
			}
		}
	}
	for i := range d.List {
		if &d.List[i] != on {
			others = append(others, &d.List[i])
		}
	}
	return on, others
}

func (s *Shell) devicesPanel(c *ui.Context, _ float32) {
	k := &s.k
	st := devicesState(s)
	if !s.devicesOpen {
		st.shown = false
		return
	}
	defer s.asking("panel:devices")()
	// The list in hand stands while a new one is read: when the panel
	// opens, when the sound has moved, and every few seconds it is open.
	now := c.Now()
	d, done, err := load(s, devicesKey, fetchDevices)
	switch due := !st.shown || st.stale || now.Sub(st.asked) >= devicesEvery; {
	case !done:
		// The first reading is on its way, and is the one to count from.
		st.asked = now
	case err == nil && due:
		st.stale, st.asked = false, now
		renew(s, devicesKey, fetchDevices)
	}
	st.shown = true
	if done && err == nil {
		c.After(devicesEvery - now.Sub(st.asked))
	}
	ui.Column(c.Key("devices-panel")).Absolute().Top(0).Right(0).Bottom(0).Width(320).Background(k.Card).
		BorderWidth(0, 0, 0, 1).BorderColor(k.Border).
		Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, 0.25)).Children(func() {
		ui.Row(c).Shrink(0).PaddingX(16).PaddingY(12).Justify(ui.SpaceBetween).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(k.Border).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icon("monitor-speaker")).FontSize(14).TextColor(theme.WithAlpha(k.Foreground, 0.9))
				textSM.on(ui.Text(c, "Devices")).FontWeight(500).TextColor(theme.WithAlpha(k.Foreground, 0.9))
			})
			b := ui.ButtonBase(c.Key("close-devices")).Padding(4).Radius(rounded).Label("Close devices")
			ink := theme.WithAlpha(k.MutedForeground, 0.8)
			if b.Hovered() {
				ink = k.Foreground
			}
			if b.Clicked() {
				s.devicesOpen = false
			}
			b.Children(func() { ui.Icon(c, icon("x")).FontSize(16).TextColor(ink) })
		})
		body := textSM.on(ui.Scroll(c.Key("devices-body"))).Grow(1).MinHeight(0).PaddingX(16).PaddingY(12)
		body.PaddingEnd(16 + s.gutterWhileOverflowing(c, "devices-body", body))
		body.Children(func() {
			switch {
			case !done:
				textXS.on(ui.Text(c, "Looking for devices…")).TextColor(theme.WithAlpha(k.MutedForeground, 0.6))
			case err != nil:
				s.emptyState(c, "devices-error", thinIcon("monitor-speaker", 1.25), 32,
					"Couldn't load your devices", formatError(err, "Could not load devices"), func() {
						b := ui.ButtonBase(c.Key("retry")).PaddingX(16).PaddingY(8).Radius(roundFull).Label("Try again")
						bg := k.Secondary
						if b.Hovered() {
							bg = theme.WithAlpha(k.Secondary, 0.8)
						}
						if b.Clicked() {
							s.forget(devicesKey)
						}
						b.Background(bg).Children(func() {
							textSM.on(ui.Text(c, "Try again")).TextColor(k.Foreground)
						})
					})
			default:
				s.devicesList(c, st, d)
			}
		})
	})
}

// devicesList is the panel's body once the list is in hand.
func (s *Shell) devicesList(c *ui.Context, st *devicesPanel, d *app.Devices) {
	k := &s.k
	on, others := devicesSplit(d)
	if on != nil {
		ui.Column(c.Key("devices-on")).Margin(0, 0, 16, 0).FillWidth().Children(func() {
			s.queueHeading(c, "Listening on", 8)
			s.deviceRow(c, st, on, d.Here, true)
		})
	}
	if len(others) == 0 {
		// What to try, in the order that usually works. The list is the
		// account's, not what answers on the local network, so the frame's
		// line about Wi-Fi would not be true here and is left out.
		ui.Column(c.Key("devices-none")).PaddingX(4).PaddingY(8).Gap(8).Children(func() {
			textSM.on(ui.Text(c, "No other devices found.")).TextColor(theme.WithAlpha(k.Foreground, 0.9))
			for _, line := range devicesHelp {
				textXS.on(ui.Text(c, line)).LineHeight(1.6).TextColor(k.MutedForeground)
			}
		})
		return
	}
	ui.Column(c.Key("devices-others")).FillWidth().Children(func() {
		s.queueHeading(c, "Other devices", 8)
		ui.Column(c).Gap(listGap).Children(func() {
			for _, dev := range others {
				s.deviceRow(c, st, dev, d.Here, false)
			}
		})
	})
}

// devicesHelp is what the panel suggests when the account has nowhere else
// to play.
var devicesHelp = []string{
	"Play something on the other device from its own app, then look again.",
	"Turn the speaker off and on.",
}

// deviceRestricted is what a device that takes no orders from another says
// in place of its kind.
const deviceRestricted = "Can't be controlled from here"

// deviceRow is one device: its glyph, its name and a line about it. The
// one being listened on is in the playing color and is not a button; one
// that cannot be controlled is dimmed and says so; any other moves the
// sound to it.
func (s *Shell) deviceRow(c *ui.Context, st *devicesPanel, d *types.Device, here string, on bool) {
	k := &s.k
	name, kind := deviceWords(d, here)
	glyph, _ := deviceKind(d.Type)
	ink, quiet := k.Foreground, k.MutedForeground
	switch {
	case on:
		ink = k.Primary
	case d.IsRestricted:
		kind = deviceRestricted
		ink, quiet = theme.WithAlpha(k.MutedForeground, 0.7), theme.WithAlpha(k.MutedForeground, 0.7)
	case st.moving == d.ID:
		kind = "Connecting…"
	}
	inner := func() {
		ui.Box(c).Size(36, 36).Shrink(0).Radius(roundSM).Background(k.Secondary).
			Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon(glyph)).FontSize(16).TextColor(ink)
		})
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			l := textSM.on(ui.Text(c.Key("device-name"), name)).TextColor(ink).SingleLine().MinWidth(0)
			if on {
				l.FontWeight(500)
			}
			if kind != "" {
				textXS.on(ui.Text(c.Key("device-kind"), kind)).TextColor(quiet).SingleLine().MinWidth(0)
			}
		})
	}
	const padX, padY = 8, 7
	if on || d.IsRestricted {
		ui.Row(c.Key("device-" + d.ID)).PaddingX(padX).PaddingY(padY).Gap(12).AlignItems(ui.Center).Children(inner)
		return
	}
	b := ui.ButtonBase(c.Key("device-" + d.ID)).PaddingX(padX).PaddingY(padY).Gap(12).Radius(roundSM).
		Justify(ui.Start).AlignItems(ui.Center).Label("Play on " + name)
	if b.Hovered() {
		b.Background(theme.WithAlpha(k.Secondary, 0.6))
	}
	if b.Clicked() && st.moving == "" {
		s.playOn(st, d.ID, name)
	}
	b.Children(inner)
}

// playOn moves the sound to a device and reads the list again when the
// move has been made, or says why it was not.
func (s *Shell) playOn(st *devicesPanel, id, name string) {
	st.moving = id
	b := s.b
	epoch := s.epoch
	background(func() {
		err := b.PlayOn(id)
		if err != nil {
			logQuiet("play-on", err)
		}
		s.update(func() {
			if s.epoch != epoch {
				return
			}
			st := devicesState(s)
			st.moving, st.stale = "", true
			if err != nil {
				s.toast(formatError(err, "Could not play on "+name), toastError, "")
			}
		})
	})
}

// devicesButton toggles the devices panel. While another device plays it
// is in the playing color and its tip says where; named, it also says the
// device's name beside the glyph on a tint of that color, as the frame's
// panel B draws it in the bar (aria.fm-0hrx.5). The bar's cluster is set
// from the right, so the name grows the button leftward and nothing to its
// right moves; the button's height is the plain one's.
func (s *Shell) devicesButton(c *ui.Context, key string, size, pad float32, named bool) {
	k := &s.k
	label, tip := "Toggle devices", "Devices"
	ink := k.MutedForeground
	on := s.playingElsewhere()
	if on != nil {
		label += ", playing on " + on.Name
		tip = "Playing on " + on.Name
	}
	b := ui.ButtonBase(c.Key(key)).Padding(pad).Radius(rounded).Label(label).Tooltip(tip).Shrink(0)
	switch {
	case on != nil:
		ink = k.Primary
	case b.Hovered():
		ink = k.Foreground
	}
	pill := named && on != nil
	if pill {
		// px-2.5, and the text's 16px line inside the plain button's
		// height: pad + glyph + pad.
		b.PaddingX(10).PaddingY(pad - (textXS.line-size)/2).Radius(roundFull).Background(theme.WithAlpha(k.Primary, 0.12))
	}
	if b.Clicked() {
		s.togglePanel(panelDevices)
		s.moreOpen = false
	}
	b.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon("monitor-speaker")).FontSize(size).TextColor(ink)
			if pill {
				textXS.on(ui.Text(c, on.Name)).TextColor(ink).SingleLine().MaxWidth(deviceNameMax).Ellipsis("…")
			}
		})
	})
}

// deviceNameMax is the most the bar gives a device's name. A longer name
// ends in an ellipsis; the whole name is in the button's tip and label.
const deviceNameMax = 96
