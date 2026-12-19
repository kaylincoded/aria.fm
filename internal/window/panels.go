package window

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// The side panels stand in one place, the queue's, so one is open at a
	// time: opening another closes it (aria.fm-0hrx.24).
)

const (
	panelQueue      = "queue"
	panelDevices    = "devices"
	panelNowPlaying = "now-playing"
)

// panelOrder is the order the panels are drawn in. Only one is open, so it
// decides nothing a listener sees.
var panelOrder = []string{panelQueue, panelDevices, panelNowPlaying}

// panelFlag is the switch behind a panel's name, or nil for a name that is
// no panel's.
func (s *Shell) panelFlag(name string) *bool {
	switch name {
	case panelQueue:
		return &s.queueOpen
	case panelDevices:
		return &s.devicesOpen
	case panelNowPlaying:
		return &s.nowPlayingOpen
	}
	return nil
}

// openPanel is the name of the panel that is open, or "" with none.
func (s *Shell) openPanel() string {
	for _, name := range panelOrder {
		if *s.panelFlag(name) {
			return name
		}
	}
	return ""
}

// showPanel opens the named panel and closes the others. "" closes them
// all.
func (s *Shell) showPanel(name string) {
	for _, other := range panelOrder {
		*s.panelFlag(other) = other == name
	}
}

// togglePanel opens the named panel, or closes it if it is the one open.
func (s *Shell) togglePanel(name string) {
	if s.openPanel() == name {
		name = ""
	}
	s.showPanel(name)
}

// panelW is a side panel's width, the TSX's w-80; panelShade is the room
// left of it that its shadow falls in.
const (
	panelW     = 320
	panelShade = 64
)

// sidePanel is the frame the side panels share: panelW wide at the
// window's right, lying over the page rather than squeezing it, which
// below sm would leave the page a sliver. It runs from the window's top
// down to the bar's top edge, where the sidebar ends too, and leaves the
// bar whole (aria.fm-0hrx.25): the TSX's fixed h-full ran it over the bar.
// Its shadow falls on the page beside it and is cut at the bar, which it
// does not darken; the room the shadow is drawn in lets the pointer
// through. The shell draws it after the bar, which sets barNow.
func (s *Shell) sidePanel(key string, fn func()) {
	k := &s.k
	// TODO(mygo 1.0): .Bottom(s.barNow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key(key+"-frame").Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(s.barNow), style.Width(panelW+panelShade), style.Overflow(style.Clip)).PassThrough(true).Children(func() {
		// TODO(mygo 1.0): .Background(k.Card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(k.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key(key).Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Width(panelW), style.Background(k.Card), style.BorderColor(k.Border), style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)}), style.BorderWidth(0, 0, 0, 1)).Children(fn)
	})
}
