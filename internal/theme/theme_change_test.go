package theme

import (
	"testing"

	s "github.com/egoist/mygo/style"
)

// The change colors read on the card of a dark palette and of a light
// one: a light palette takes the darker pair (aria.fm-wl67.28).
func TestChangeColorsReadOnEitherGround(t *testing.T) {
	light := map[string]string{}
	for _, token := range ThemeTokens {
		light[token] = "#202020"
	}
	light["background"], light["card"] = "#ffffff", "#f7f7f7"
	k, err := PaletteFrom(light)
	if err != nil {
		t.Fatal(err)
	}
	rgb := func(c s.Color) RGB { return RGB{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255} }
	for name, p := range map[string]Tokens{"dark": AriaTokens, "light": k} {
		ground := rgb(p.Card)
		for what, ink := range map[string]RGB{"positive": rgb(p.Positive), "negative": rgb(p.Negative)} {
			if got := Contrast(ink, ground); got < 4.5 {
				t.Errorf("%s palette: the %s ink is %.2f:1 on the card, want 4.5:1", name, what, got)
			}
		}
	}
	if k.Negative == AriaTokens.Negative || k.Positive == AriaTokens.Positive {
		t.Errorf("a light palette kept the dark change colors: %v %v", k.Positive, k.Negative)
	}
}
