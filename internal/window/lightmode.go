package window

// lightGround is whether the theme in use is a light one (aria.fm-4vgw):
// what was drawn for a dark ground alone, a dark halo or shadow, asks it.
// Color from the cover keeps a theme's polarity, so the theme's mode
// answers for the tinted ground too.
func (s *Shell) lightGround() bool { return s.theme().mode == "light" }
