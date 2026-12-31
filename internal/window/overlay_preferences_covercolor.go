package window

import "github.com/egoist/mygo/ui"

// coverColorTitle is Appearance's switch over color from the cover
// (aria.fm-kw5t.1).
const coverColorTitle = "Color from the cover"

// What the row says under a theme that wears the cover, and under one that
// keeps its own colors (aria.fm-kw5t.7).
const (
	coverColorDesc    = "The window takes its colors from the artwork of the song playing."
	coverColorDescOff = "Works with the aria.fm and aria.fm (light) themes. The others keep their own colors."
)

// coverColorRow is the switch: on, the window takes its colors from the
// artwork of the song playing; off, it wears the theme's own ground. The
// window fades to the change at once, and it is kept with the settings; a
// save that fails fades back and says so.
//
// Under a theme that is not aria.fm's own it is disabled and shows off, as
// nothing takes the cover's color there (aria.fm-kw5t.7). The stored choice
// is untouched, and shows again with a theme it applies to.
func (s *Shell) coverColorRow(p *prefs) {
	native := s.when(func() bool { return s.theme().native })
	ui.DynamicOn(native, func(native bool) {
		desc := coverColorDesc
		if !native {
			desc = coverColorDescOff
		}
		s.prefsRow("cover-color", coverColorTitle, desc, func() {
			s.toggleSwitch("cover-color-toggle", func() bool { return native && !p.settings.UI.CoverColorOff }, coverColorTitle, func() {
				if !p.loaded || !native {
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
			}).Disabled(!native)
		})
	})
}
