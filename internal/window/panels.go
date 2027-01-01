package window

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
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

// dockPageNeed is the least room a docked panel leaves the page: sm's
// width, so a page beside a docked panel never draws its narrow layouts
// (aria.fm-krzw).
const dockPageNeed = bpSM

// docked reports whether the open side panel stands beside the page
// rather than over it: where the window leaves the page dockPageNeed
// beside it. Narrower, the panel lies over the page as the TSX's fixed
// w-80 did, since pushing would leave the page a sliver (aria.fm-krzw).
func (s *Shell) docked() bool {
	return s.openPanel() != "" && !s.lyricsOpen && s.winW >= bpXS && s.pageWidthUndocked()-panelW >= dockPageNeed
}

// layoutW is the window's width as a page's own column counts read it:
// less a docked panel, so a page beside one lays out as it would in a
// window that much narrower. Its sm/md/lg switches stay the window's, as
// the TSX's are; docking leaves the page at least sm (aria.fm-krzw).
func (s *Shell) layoutW() float32 {
	if s.docked() {
		return s.winW - panelW
	}
	return s.winW
}

// panelW is a side panel's width, the TSX's w-80 (in a narrower window it is
// the window's, aria.fm-qklm); panelShade is the room left of it that its
// shadow falls in.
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
// through. The shell draws it after the bar, whose height as it moves it
// follows (barTop).
func (s *Shell) sidePanel(key string, fn func()) {
	k := &s.k
	ui.Box().Key(key+"-frame").Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(s.barTop), style.Width(panelW+panelShade), style.Overflow(style.Clip)).PassThrough(true).Children(func() {
		ui.Column().Key(key).Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Width(bind(s, func() float32 { return min(panelW, s.winW) })),
			style.Background(s.color(func() style.Color { return k.Chrome })), style.BorderColor(s.color(func() style.Color { return k.Border })),
			style.Shadow(style.BoxShadow{X: 0, Y: 25, Blur: 50, Spread: -12, Color: style.RGBA(0, 0, 0, 0.25)}), style.BorderWidth(0, 0, 0, 1)).
			// The panel takes the presses on what in it is no button, as
			// the aside does in the DOM: 1.0 hands a press to the
			// innermost element under it that takes one, and the page
			// row under the panel took it (aria.fm-gt8g).
			OnPress(func(bool) {}).Children(fn)
	})
}

// panelClose is a side panel's close button, the x at its header's end,
// brightening under the pointer; close is what it does, as a handler.
func (s *Shell) panelClose(key, label string, close func()) {
	k := &s.k
	b := ui.ButtonBase().Key(key).Group().Style(style.Padding(4), style.Radius(rounded)).Label(label).Tooltip(label)
	b.OnClick(s.act(close))
	b.Children(func() {
		ui.Icon(icon("x")).Style(style.FontSize(16), s.inkOf(func() style.Color { return theme.WithAlpha(k.MutedForeground, 0.8) }, func() style.Color { return k.Foreground }))
	})
}
