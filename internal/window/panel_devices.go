package window

import (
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

func (s *Shell) devicesPanel(_ float32) {
	c := ui.Current()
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
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(devicesEvery - now.Sub(st.asked))
	}
	s.sidePanel("devices-panel", func() {
		// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.NoShrink(true), style.Padding(12, 16, 12, 16), style.Justify(style.SpaceBetween), style.Align(style.Center), style.BorderColor(k.Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon("monitor-speaker")).Style(style.FontSize(14), style.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textSM.on(ui.Text("Devices")).Style(style.FontWeight(500), style.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
			})
			b := ui.ButtonBase().Key("close-devices").Style(style.Padding(4), style.Radius(rounded)).Label("Close devices")
			ink := theme.WithAlpha(k.MutedForeground, 0.8)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				ink = k.Foreground
			}
			// TODO(mygo 1.0): this handler changes s.devicesOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				s.devicesOpen = false
			})
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon("x")).Style(style.FontSize(16), style.TextColor(ink))
			})
		})
		body := textSM.on(ui.ScrollView().Key("devices-body")).Style(style.Grow(1), style.MinHeight(0), style.Padding(12, 16, 12, 16))
		// TODO(mygo 1.0): .PaddingEnd is an attribute now: put s.PaddingEnd(…) in the element's Style, given a signal or a function of the state
		body.PaddingEnd(16 + s.gutterWhileOverflowing("devices-body", body))
		body.Children(func() {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case !done:
				// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.MutedForeground, 0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text("Looking for devices…")).Style(style.TextColor(theme.WithAlpha(k.MutedForeground, 0.6)))
			case err != nil:
				s.emptyState("devices-error", thinIcon("monitor-speaker", 1.25), 32,
					"Couldn't load your devices", formatError(err, "Could not load devices"), func() {
						b := ui.ButtonBase().Key("retry").Style(style.Padding(8, 16, 8, 16), style.Radius(roundFull)).Label("Try again")
						bg := k.Secondary
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if b.Hovered() {
							bg = theme.WithAlpha(k.Secondary, 0.8)
						}
						b.OnClick(func() {
							s.forget(devicesKey)
						})
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						b.Background(bg).Children(func() {
							// TODO(mygo 1.0): .TextColor(k.Foreground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							textSM.on(ui.Text("Try again")).Style(style.TextColor(k.Foreground))
						})
					})
			default:
				s.devicesList(st, d)
			}
		})
	})
}

// devicesList is the panel's body once the list is in hand.
func (s *Shell) devicesList(st *devicesPanel, d *app.Devices) {
	k := &s.k
	on, others := devicesSplit(d)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if on != nil {
		ui.Column().Key("devices-on").Style(style.Margin(0, 0, 16, 0), style.Width(style.Fill)).Children(func() {
			s.queueHeading("Listening on", 8)
			s.deviceRow(st, on, d.Here, true)
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(others) == 0 {
		// What to try, in the order that usually works. The list is the
		// account's, not what answers on the local network, so the frame's
		// line about Wi-Fi would not be true here and is left out.
		ui.Column().Key("devices-none").Style(style.Padding(8, 4, 8, 4), style.Gap(8)).Children(func() {
			// TODO(mygo 1.0): .TextColor(theme.WithAlpha(k.Foreground, 0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			textSM.on(ui.Text("No other devices found.")).Style(style.TextColor(theme.WithAlpha(k.Foreground, 0.9)))
			for _, line := range devicesHelp {
				// TODO(mygo 1.0): .TextColor(k.MutedForeground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(line)).Style(style.LineHeight(1.6), style.TextColor(k.MutedForeground))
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
// sound to it.
func (s *Shell) deviceRow(st *devicesPanel, d *types.Device, here string, on bool) {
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
		// TODO(mygo 1.0): .Background(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(36), style.Height(36), style.NoShrink(true), style.Radius(roundSM), style.Background(k.Secondary), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon(glyph)).Style(style.FontSize(16), style.TextColor(ink))
		})
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			l := textSM.on(ui.Text(name).Key("device-name")).Style(style.TextColor(ink), style.SingleLine(true), style.MinWidth(0))
			if on {
				// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
				l.FontWeight(500)
			}
			if kind != "" {
				// TODO(mygo 1.0): .TextColor(quiet) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(kind).Key("device-kind")).Style(style.TextColor(quiet), style.SingleLine(true), style.MinWidth(0))
			}
		})
	}
	const padX, padY = 8, 7
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if on || d.IsRestricted {
		ui.Row().Key("device-"+d.ID).Style(style.Padding(padY, padX, padY, padX), style.Gap(12), style.Align(style.Center)).Children(inner)
		return
	}
	b := ui.ButtonBase().Key("device-"+d.ID).Style(style.Padding(padY, padX, padY, padX), style.Gap(12), style.Radius(roundSM), style.Justify(style.Start), style.Align(style.Center)).Label("Play on " + name)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(theme.WithAlpha(k.Secondary, 0.6))
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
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
func (s *Shell) devicesButton(key string, size, pad float32, named bool) {
	k := &s.k
	label, tip := "Toggle devices", "Devices"
	ink := k.MutedForeground
	on := s.playingElsewhere()
	if on != nil {
		label += ", playing on " + on.Name
		tip = "Playing on " + on.Name
	}
	b := ui.ButtonBase().Key(key).Style(style.Padding(pad), style.Radius(rounded), style.NoShrink(true)).Label(label).Tooltip(tip)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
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
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .PaddingY is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .PaddingX is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		b.PaddingX(10).PaddingY(pad - (textXS.line-size)/2).Radius(roundFull).Background(theme.WithAlpha(k.Primary, 0.12))
	}
	// TODO(mygo 1.0): this handler changes s.moreOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		s.togglePanel(panelDevices)
		s.moreOpen = false
	})
	b.Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon("monitor-speaker")).Style(style.FontSize(size), style.TextColor(ink))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if pill {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				textXS.on(ui.Text(on.Name)).Style(style.TextColor(ink), style.SingleLine(true), style.MaxWidth(deviceNameMax), style.Ellipsis("…"))
			}
		})
	})
}

// deviceNameMax is the most the bar gives a device's name. A longer name
// ends in an ellipsis; the whole name is in the button's tip and label.
const deviceNameMax = 96
