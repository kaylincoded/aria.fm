package window

import (
	"encoding/base64"
	"encoding/json"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// testdata/vibrant holds node-vibrant 4.0.4's own output for each image:
// its default filter, MMCQ at 64 colors and DefaultGenerator, run in Node by
// the scratch script vibrant-golden.mjs. The port has to give the same
// swatches, in the same order, and the same six-color palette.
type goldenSwatch struct {
	RGB        [3]float64 `json:"rgb"`
	Population int        `json:"population"`
}

type golden struct {
	W, H     int
	Pixels   string
	Swatches []goldenSwatch
	Palette  map[string]*goldenSwatch
}

func TestVibrantMatchesNodeVibrant(t *testing.T) {
	files, _ := filepath.Glob("testdata/vibrant/*.json")
	if len(files) == 0 {
		t.Fatal("no golden files")
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var g golden
			if err := json.Unmarshal(raw, &g); err != nil {
				t.Fatal(err)
			}
			pix, _ := base64.StdEncoding.DecodeString(g.Pixels)
			vibrantFilter(pix)
			sw := mmcq(pix)
			if len(sw) != len(g.Swatches) {
				t.Fatalf("%d swatches, node-vibrant %d", len(sw), len(g.Swatches))
			}
			for i, s := range sw {
				if s.rgb != g.Swatches[i].RGB || s.population != g.Swatches[i].Population {
					t.Fatalf("swatch %d: %v ×%d, node-vibrant %v ×%d", i, s.rgb, s.population, g.Swatches[i].RGB, g.Swatches[i].Population)
				}
			}
			p := defaultGenerator(sw)
			for name, got := range map[string]*swatch{
				"Vibrant": p.Vibrant, "DarkVibrant": p.DarkVibrant, "LightVibrant": p.LightVibrant,
				"Muted": p.Muted, "DarkMuted": p.DarkMuted, "LightMuted": p.LightMuted,
			} {
				want := g.Palette[name]
				if (got == nil) != (want == nil) {
					t.Errorf("%s: %v, node-vibrant %v", name, got, want)
					continue
				}
				if got == nil {
					continue
				}
				for i := range 3 {
					if math.Abs(got.rgb[i]-want.RGB[i]) > 1e-9 {
						t.Errorf("%s: %v, node-vibrant %v", name, got.rgb, want.RGB)
						break
					}
				}
				if got.population != want.Population {
					t.Errorf("%s population %d, node-vibrant %d", name, got.population, want.Population)
				}
			}
		})
	}
}

// albumPalette maps the generator onto lib/palette.ts's three stops: the
// base darkened by half and floored at 0.035, the accents as they are.
func TestAlbumPaletteStops(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	for y := range 100 {
		for x := range 200 {
			i := img.PixOffset(x, y)
			if x < 100 {
				copy(img.Pix[i:], []uint8{220, 60, 40, 255})
			} else {
				copy(img.Pix[i:], []uint8{10, 12, 30, 255})
			}
		}
	}
	p, ok := albumPalette(img)
	if !ok {
		t.Fatal("no palette")
	}
	for _, v := range p.a {
		if v < 0.035 || v > 0.5 {
			t.Errorf("base %v: not darkened and floored", p.a)
		}
	}
	if p.b == ([3]float32{}) || p.c == ([3]float32{}) {
		t.Errorf("accents %v %v", p.b, p.c)
	}
	if _, ok := albumPalette(image.NewNRGBA(image.Rect(0, 0, 10, 10))); ok {
		t.Error("a fully transparent cover gave a palette")
	}
}
