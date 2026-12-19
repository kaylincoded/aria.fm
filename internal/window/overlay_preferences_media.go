package window

// mediaControlsRow is General's switch over the system's media controls
// (aria.fm-0hrx.22): the desktop's media panel and its media keys, which
// the app is in unless the listener takes it out. It turns the bridge on or
// off at once and is kept with the settings.
//
// The bridge is the MPRIS one, so the row is drawn on Linux and nowhere
// else: a switch that turned nothing would be a lie. macOS shows the song
// in Now Playing through the window toolkit, which this does not switch,
// and Windows has no bridge at all.
func (s *Shell) mediaControlsRow(p *prefs) {
	if !p.mediaControls {
		return
	}
	const title = "Show in the system's media controls"
	s.prefsRow("media-controls", title,
		"The song, its artwork and play, pause and skip, in the desktop's own media panel and on media keys.", func() {
			s.toggleSwitch("media-controls-toggle", func() bool { return p.settings.UI.MediaControls }, title, func() {
				if !p.loaded {
					return
				}
				on := p.settings.UI.MediaControls
				p.settings.UI.MediaControls = !on
				s.prefsSave("SetMediaControls", "Couldn't save setting",
					func() { p.settings.UI.MediaControls = on },
					func() error { return s.b.SetMediaControls(!on) })
			})
		})
}
