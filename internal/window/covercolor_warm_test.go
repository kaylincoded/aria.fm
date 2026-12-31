package window

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"testing"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// warmCover is a stand-in cover fading from top to bottom between two
// colors, with a pale disc, as the fixture's covers are drawn.
func warmCover(top, bottom string) image.Image {
	const n = 160
	a, b := theme.ParseHex(top), theme.ParseHex(bottom)
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		t := float64(y) / n
		for x := range n {
			r, g, bl := (a[0]+(b[0]-a[0])*t)*255, (a[1]+(b[1]-a[1])*t)*255, (a[2]+(b[2]-a[2])*t)*255
			if d := math.Hypot(float64(x-n/2), float64(y)-n*0.4); d < 26 {
				k := 1 - d/26
				r, g, bl = r+(255-r)*k, g+(240-g)*k, bl+(230-bl)*k
			}
			img.Set(x, y, color.RGBA{uint8(r), uint8(g), uint8(bl), 255})
		}
	}
	return img
}

// warmCovers are the yellows, olives and oranges a real library holds
// (aria.fm-4vgw): the fixture's own warm cover is fixtureSongs[2].
var warmCovers = []struct{ name, top, bottom string }{
	{"lemon", "#5a4c10", "#f0e040"},
	{"mustard", "#3a2408", "#d4a017"},
	{"olive", "#2a2410", "#8a8a30"},
	{"khaki", "#403828", "#b8b070"},
	{"amber", "#3a1a08", "#e08a1e"},
	{"orange", "#401008", "#f07020"},
	{"chartreuse", "#1e2808", "#a0c030"},
}

// TestCoverColorWarmCovers writes the Library under each warm cover, on
// aria.fm's dark ground and a light theme, for the eye (aria.fm-4vgw).
func TestCoverColorWarmCovers(t *testing.T) {
	if os.Getenv("ARIA_SHOTS") == "" {
		t.Skip("writes screenshots only; set ARIA_SHOTS")
	}
	for _, th := range []string{"", "builtin:catppuccin-latte"} {
		s, tt, _ := coverShell(t, 1280, 800)
		if th != "" {
			edit(s, tt, func() { s.applyTheme(th) })
		}
		label := map[string]string{"": "aria", "builtin:catppuccin-latte": "latte"}[th]
		playCoverTrack(s, tt, &fixtureSongs[2])
		tt.Advance(2 * coverFadeDur)
		settle(tt)
		shot(t, tt, fmt.Sprintf("warm-fixture-%s", label))
		for _, c := range warmCovers {
			url := "fixture:cover:" + c.name
			poke(s, func() { s.art.putImage(url, warmCover(c.top, c.bottom)) })
			tr := fixtureSongs[2]
			tr.Album.Images = []types.Image{{URL: url}}
			playCoverTrack(s, tt, &tr)
			tt.Advance(2 * coverFadeDur)
			settle(tt)
			shot(t, tt, fmt.Sprintf("warm-%s-%s", c.name, label))
		}
	}
}
