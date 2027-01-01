package window

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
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
	// shown is whether the panel has been open since it last asked for the
	// list, asked when it last asked, and stale that the list in hand is
	// known to be behind: the sound has moved since it was read. wake is
	// when the open panel next wakes to ask again.
	shown, stale bool
	asked, wake  time.Time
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

func (s *Shell) devicesPanel() {
	ui.Show(s.when(func() bool { return s.devicesOpen }), s.devicesOpened)
}

// devicesPhase is where the panel's list is: on its way, failed, or in
// hand, which its body is made again for.
type devicesPhase int

const (
	devicesLoading devicesPhase = iota
	devicesFailed
	devicesLoaded
)

// devicesOpened is the panel while it is open: it mounts as it opens and
// goes as it closes.
func (s *Shell) devicesOpened() {
	c := ui.Current()
	k := &s.k
	st := devicesState(s)
	ui.OnCleanup(func() { st.shown = false })
	// The list in hand stands while a new one is read: when the panel
	// opens, when the sound has moved, and every few seconds it is open.
	// It is asked for as the state changes, and the panel wakes itself
	// when the next reading is due.
	phase := bind(s, func() devicesPhase {
		defer s.asking("panel:devices")()
		now := c.Now()
		_, done, err := load(s, devicesKey, fetchDevices)
		switch due := !st.shown || st.stale || now.Sub(st.asked) >= devicesEvery; {
		case !done:
			// The first reading is on its way, and is the one to count from.
			st.asked = now
		case err == nil && due:
			st.stale, st.asked = false, now
			renew(s, devicesKey, fetchDevices)
		}
		st.shown = true
		switch {
		case !done:
			return devicesLoading
		case err != nil:
			return devicesFailed
		}
		if next := st.asked.Add(devicesEvery); !next.Equal(st.wake) {
			st.wake = next
			c.After(next.Sub(now), s.act(func() {}))
		}
		return devicesLoaded
	})
	s.sidePanel("devices-panel", func() {
		ui.Row().Style(style.NoShrink(true), style.Padding(12, 16, 12, 16), style.Justify(style.SpaceBetween), style.Align(style.Center),
			style.BorderColor(s.color(func() style.Color { return k.Border })), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Icon(icon("monitor-speaker")).Style(style.FontSize(14), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
				textSM.on(ui.Text("Devices")).Style(style.FontWeight(500), style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
			})
			s.panelClose("close-devices", "Close devices", func() { s.devicesOpen = false })
		})
		body := textSM.on(ui.ScrollView().Key("devices-body")).Style(style.Grow(1), style.MinHeight(0), style.Padding(12, 16, 12, 16))
		// The gutter an overflow brought is let go when what the panel
		// shows changes, as the Preferences pane's is with its tab: a list
		// that shrinks to fit in a panel of the same size kept it
		// (aria.fm-gt8g.19).
		gutter := s.gutterWhileOverflowing("devices-body", body, bind(s, func() any { return s.devicesShown(st) }))
		body.Style(style.PaddingRight(func() float32 { return 16 + gutter() }))
		body.Children(func() {
			ui.DynamicOn(phase, func(ph devicesPhase) {
				switch ph {
				case devicesLoading:
					textXS.on(ui.Text("Looking for devices…")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.6) })))
				case devicesFailed:
					_, _, err := load(s, devicesKey, fetchDevices)
					s.emptyState("devices-error", thinIcon("monitor-speaker", 1.25), 32,
						"Couldn't load your devices", formatError(err, "Could not load devices"), func() {
							ui.ButtonBase().Key("retry").Style(style.Padding(8, 16, 8, 16), style.Radius(roundFull),
								s.themed(func() style.Attr {
									return style.Of(style.Background(s.frameFill(k.Secondary, 1)), style.Hover(style.Background(s.frameFill(theme.WithAlpha(k.Secondary, 0.8), 0.7))))
								})).Label("Try again").
								OnClick(s.act(func() {
									s.forget(devicesKey)
								})).Children(func() {
								textSM.on(ui.Text("Try again")).Style(style.TextColor(s.color(func() style.Color { return k.Foreground })))
							})
						})
				default:
					// The list as the panel shows it, made again when what it
					// shows changes, not at each reading of the same list.
					ui.DynamicOn(bind(s, func() string { return s.devicesShown(st) }), func(string) {
						if d, ok := peek[*app.Devices](s, devicesKey); ok && d != nil {
							s.devicesList(st, d)
						}
					})
				}
			})
		})
	})
}

// devicesShown is what the panel's list shows of the list in hand, as a
// key: the devices, which is active and which is this computer, and the
// one the sound is on its way to.
func (s *Shell) devicesShown(st *devicesPanel) string {
	var b strings.Builder
	b.WriteString(st.moving)
	if d, ok := peek[*app.Devices](s, devicesKey); ok && d != nil {
		b.WriteString("\x00" + d.Here)
		for _, dev := range d.List {
			fmt.Fprintf(&b, "\x00%s\x01%s\x01%s\x01%t\x01%t", dev.ID, dev.Name, dev.Type, dev.IsActive, dev.IsRestricted)
		}
	}
	return b.String()
}

// devicesList is the panel's body once the list is in hand.
func (s *Shell) devicesList(st *devicesPanel, d *app.Devices) {
	k := &s.k
	on, others := devicesSplit(d)
	if on != nil {
		ui.Column().Key("devices-on").Style(style.Margin(0, 0, 16, 0), style.Width(style.Fill)).Children(func() {
			s.queueHeading("Listening on", 8)
			s.deviceRow(st, on, d.Here, true)
		})
	}
	if len(others) == 0 {
		// What to try, in the order that usually works. The list is the
		// account's, not what answers on the local network, so the frame's
		// line about Wi-Fi would not be true here and is left out.
		ui.Column().Key("devices-none").Style(style.Padding(8, 4, 8, 4), style.Gap(8)).Children(func() {
			textSM.on(ui.Text("No other devices found.")).Style(style.TextColor(s.color(func() style.Color { return theme.WithAlpha(k.Foreground, 0.9) })))
			for _, line := range devicesHelp {
				textXS.on(ui.Text(line)).Style(style.LineHeight(1.6), style.TextColor(s.color(func() style.Color { return k.MutedForeground })))
			}
		})
		return
	}
	ui.Column().Key("devices-others").Style(style.Width(style.Fill)).Children(func() {
		s.queueHeading("Other devices", 8)
		ui.Column().Style(style.Gap(listGap)).Children(func() {
			for _, dev := range others {
				s.deviceRow(st, dev, d.Here, false)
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
// sound to it. The list remakes it when what it says changes
// (devicesShown).
func (s *Shell) deviceRow(st *devicesPanel, d *types.Device, here string, on bool) {
	k := &s.k
	name, kind := deviceWords(d, here)
	glyph, _ := deviceKind(d.Type)
	ink := func() style.Color { return k.Foreground }
	quiet := func() style.Color { return k.MutedForeground }
	switch {
	case on:
		ink = func() style.Color { return k.Primary }
	case d.IsRestricted:
		kind = deviceRestricted
		ink = func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.7) }
		quiet = ink
	case st.moving == d.ID:
		kind = "Connecting…"
	}
	inner := func() {
		ui.Box().Style(style.Width(36), style.Height(36), style.NoShrink(true), style.Radius(roundSM), style.Background(s.color(func() style.Color { return k.Secondary })), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			ui.Icon(icon(glyph)).Style(style.FontSize(16), style.TextColor(s.color(ink)))
		})
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			l := textSM.on(ui.Text(name).Key("device-name")).Style(style.TextColor(s.color(ink)), style.SingleLine(true), style.MinWidth(0))
			if on {
				l.Style(style.FontWeight(500))
			}
			if kind != "" {
				textXS.on(ui.Text(kind).Key("device-kind")).Style(style.TextColor(s.color(quiet)), style.SingleLine(true), style.MinWidth(0))
			}
		})
	}
	const padX, padY = 8, 7
	if on || d.IsRestricted {
		ui.Row().Key("device-"+d.ID).Style(style.Padding(padY, padX, padY, padX), style.Gap(12), style.Align(style.Center)).Children(inner)
		return
	}
	id := d.ID
	ui.ButtonBase().Key("device-"+d.ID).Style(style.Padding(padY, padX, padY, padX), style.Gap(12), style.Radius(roundSM), style.Justify(style.Start), style.Align(style.Center),
		s.themed(func() style.Attr {
			return style.Hover(style.Background(s.frameFill(theme.WithAlpha(k.Secondary, 0.6), 0.55)))
		})).Label("Play on " + name).
		OnClick(s.act(func() {
			if st.moving == "" {
				s.playOn(st, id, name)
			}
		})).Children(inner)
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
func (s *Shell) devicesButton(key string, size, pad float32, named func() bool) {
	k := &s.k
	on := bind(s, s.playingElsewhere)
	label := s.text(func() string {
		if d := on(); d != nil {
			return "Toggle devices, playing on " + d.Name
		}
		return "Toggle devices"
	})
	tip := s.text(func() string {
		if d := on(); d != nil {
			return "Playing on " + d.Name
		}
		return "Devices"
	})
	pill := func() bool { return named() && on() != nil }
	b := ui.ButtonBase().Key(key).Group().Style(style.NoShrink(true), s.themed(func() style.Attr {
		if pill() {
			// px-2.5, and the text's 16px line inside the plain button's
			// height: pad + glyph + pad.
			py := pad - (textXS.line-size)/2
			return style.Of(style.Padding(py, 10, py, 10), style.Radius(roundFull), style.Background(theme.WithAlpha(k.Primary, 0.12)))
		}
		return style.Of(style.Padding(pad), style.Radius(rounded))
	})).Label(label).Tooltip(tip)
	b.OnClick(s.act(func() {
		s.togglePanel(panelDevices)
		s.moreOpen = false
	}))
	ink := s.themed(func() style.Attr {
		if on() != nil {
			return style.TextColor(k.Primary)
		}
		return style.Of(style.TextColor(k.MutedForeground), style.GroupHover(style.TextColor(k.Foreground)))
	})
	b.Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Icon(icon("monitor-speaker")).Style(style.FontSize(size), ink)
			ui.Show(pill, func() {
				name := s.text(func() string {
					if d := on(); d != nil {
						return d.Name
					}
					return ""
				})
				textXS.on(ui.Text(name)).Style(ink, style.SingleLine(true), style.MaxWidth(deviceNameMax), style.Ellipsis("…"))
			})
		})
	})
}

// deviceNameMax is the most the bar gives a device's name. A longer name
// ends in an ellipsis; the whole name is in the button's tip and label.
const deviceNameMax = 96
