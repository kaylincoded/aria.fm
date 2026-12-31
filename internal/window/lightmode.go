package window

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// lightGround is whether the theme in use is a light one (aria.fm-4vgw):
// what was drawn for a dark ground alone, a dark halo or shadow, asks it.
// Color from the cover keeps a theme's polarity, so the theme's mode
// answers for the tinted ground too.
func (s *Shell) lightGround() bool { return s.theme().mode == "light" }

// heroScrim is the hero's legibility scrim, top to bottom. On a dark ground
// it is the artwork scrim, fixed black (aria.fm-3qjt). On a light one the
// page's text is dark, so black under it would bury it: the photo pales into
// the light ground instead, still there at the top (aria.fm-feha).
func (s *Shell) heroScrim() []ui.GradientStop { return heroScrimStops(&s.k, s.lightGround()) }

func heroScrimStops(k *theme.Tokens, light bool) []ui.GradientStop {
	if light {
		top := heroScrimLightAlpha(k)
		return []ui.GradientStop{
			{Color: theme.WithAlpha(k.Background, top), At: 0},
			{Color: theme.WithAlpha(k.Background, top+(1-top)*0.6), At: 0.55},
			{Color: k.Background, At: 1},
		}
	}
	return []ui.GradientStop{
		{Color: theme.WithAlpha(k.ScrimArtwork, 0.3), At: 0},
		{Color: theme.WithAlpha(k.ScrimArtwork, 0.7), At: 0.55},
		{Color: k.Background, At: 1},
	}
}

// heroScrimLightAlpha is the least of the light ground the hero's top wears
// for the theme's text to hold AA over the darkest photo there can be (an
// all-black cover at photoOpacity over the ground): a theme with near-black
// text keeps half the photo, a gray-text one (Solarized Light) little of it.
// At least heroScrimLightMin, so a cover never reads as a dark band.
func heroScrimLightAlpha(k *theme.Tokens) float32 {
	rgb := func(c style.Color) theme.RGB {
		return theme.RGB{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255}
	}
	bg, fg := rgb(k.Background), rgb(k.Foreground)
	for a := heroScrimLightMin; a < 1; a += 0.01 {
		// The scrim at a over the photo, itself (1-photoOpacity) ground.
		f := a + (1-a)*(1-photoOpacity)
		g := theme.RGB{bg[0] * f, bg[1] * f, bg[2] * f}
		if theme.Contrast(fg, g) >= heroScrimLightAA {
			return float32(a)
		}
	}
	return 1
}

const (
	heroScrimLightMin = 0.5
	// A hair over 4.5, for the 8-bit rounding of the drawn gradient.
	heroScrimLightAA = 4.6
)

// modalScrim is the tint behind a dialog, at alpha a of the theme's scrim:
// the TSX's bg-black/75 and its kin on a dark ground. On a light one that
// much black turns the page near-charcoal and reads as dirt around the
// dialog, so it takes lightScrimShare of it, which still dims the page
// well past the dialog's own ground (aria.fm-4vgw). A binding, so a theme
// picked while Preferences is open re-tints it.
func (s *Shell) modalScrim(a float32) func() style.Color {
	k := &s.k
	return s.color(func() style.Color {
		if s.lightGround() {
			return theme.WithAlpha(k.Scrim, a*lightScrimShare)
		}
		return theme.WithAlpha(k.Scrim, a)
	})
}

// lightScrimShare is how much of a dialog's scrim a light ground wears:
// black/75 becomes black/40, the dim light-mode dialogs commonly use.
const lightScrimShare = 0.533
