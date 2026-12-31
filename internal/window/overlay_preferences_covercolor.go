package window

// coverColorTitle is Appearance's switch over color from the cover
// (aria.fm-kw5t.1).
const coverColorTitle = "Color from the cover"

// coverColorRow is the switch: on, the window takes its colors from the
// artwork of the song playing; off, it wears the theme's own ground and
// accent. The window fades to the change at once, and it is kept with the
// settings; a save that fails fades back and says so.
func (s *Shell) coverColorRow(p *prefs) {
	s.prefsRow("cover-color", coverColorTitle,
		"The window takes its colors from the artwork of the song playing.", func() {
			s.toggleSwitch("cover-color-toggle", func() bool { return !p.settings.UI.CoverColorOff }, coverColorTitle, func() {
				if !p.loaded {
					return
				}
				was := !p.settings.UI.CoverColorOff
				p.settings.UI.CoverColorOff = was
				s.setCoverColor(!was)
				s.prefsSave("SetCoverColor", "Couldn't save setting",
					func() {
						p.settings.UI.CoverColorOff = !was
						s.setCoverColor(was)
					},
					func() error { return s.b.SetCoverColor(!was) })
			})
		})
}
