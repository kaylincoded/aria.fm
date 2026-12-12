package window

// The side panels stand in one place, the queue's, so one is open at a
// time: opening another closes it (aria.fm-0hrx.24).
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
