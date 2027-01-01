package window

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aria.fm/internal/imgproxy"
)

// TestHeroPhotosSheet writes the artist and album pages over real photos,
// the .jpg files of the folder ARIA_HEROES names, on every light built-in
// and one dark one, for the eye (aria.fm-4vgw.4). The photos stay out of
// git: a drawn fixture cover has none of a photo's detail to lose, which is
// how a scrim that hid the photo passed every sheet before this one.
// ARIA_LIGHT_ONLY keeps to one theme.
func TestHeroPhotosSheet(t *testing.T) {
	dir := os.Getenv("ARIA_HEROES")
	if os.Getenv("ARIA_SHOTS") == "" || dir == "" {
		t.Skip("writes screenshots only; set ARIA_SHOTS and ARIA_HEROES")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.jpg"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no .jpg in %s: %v", dir, err)
	}
	only := os.Getenv("ARIA_LIGHT_ONLY")
	for _, ref := range themeChoices(resolveContext{}) {
		slug, mode := strings.TrimPrefix(ref.ref, "builtin:"), ref.mode
		if only != "" && !strings.Contains(","+only+",", ","+slug+",") ||
			only == "" && mode != "light" && slug != "catppuccin-mocha" {
			continue
		}
		for _, sz := range []struct{ w, h int }{{940, 710}, {420, 800}} {
			s, tt, _ := newTestShell(t, sz.w, sz.h, false)
			edit(s, tt, func() { s.applyTheme(ref.ref) })
			settle(tt)
			for _, f := range files {
				data, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				img, _, err := image.Decode(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				frosted, err := imgproxy.FrostRendition(data)
				if err != nil {
					t.Fatal(err)
				}
				frost, glass := decodeFrost(frosted)
				name := strings.TrimSuffix(filepath.Base(f), ".jpg")
				for _, page := range []struct {
					what string
					at   route
					url  string
				}{
					{"artist", route{kind: "artist", id: fixtureArtistID}, fixtureHeroURL},
					{"album", route{kind: "album", id: "al-1"}, "fixture:cover:1"},
				} {
					onShell(s, tt, func() { s.nav.reset("library") })
					settle(tt)
					poke(s, func() {
						delete(s.art.palettes, page.url)
						delete(s.art.m, "floor:"+page.url)
						delete(s.art.m, "print:"+page.url)
						s.art.putImage(page.url, img)
						s.art.m["frost:"+page.url], s.art.glass["frost:"+page.url] = frost, glass
					})
					edit(s, tt, func() { s.navigate(page.at) })
					tt.Advance(2 * time.Second)
					settle(tt)
					for _, y := range []float32{0, 420} {
						poke(s, func() {
							if page.what == "artist" {
								pageState(s, page.at, func() *artistState { return nil }).scroll.ScrollTo(0, y)
							} else {
								pageState(s, page.at, func() *albumState { return nil }).scroll.ScrollTo(0, y)
							}
						})
						tt.Advance(time.Second)
						settle(tt)
						shot(t, tt, fmt.Sprintf("hero-%s-%s-%s-%d-%.0f", slug, page.what, name, sz.w, y))
					}
				}
			}
		}
	}
}

// The print eases off by an even slope to a deeper photo at the far edge, a
// shade deeper and not the photo's own black, which read as fog over the
// rest of it. Two ways it did not (aria.fm-4vgw.4): laid in 3px strips a black
// photo showed fine vertical lines, and as a mask of more stops than MyGo
// draws the slope ended halfway and the far side stayed washed out.
func TestLightHeroPrintFadesEvenly(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	black := image.NewRGBA(image.Rect(0, 0, 640, 640))
	for i := range black.Pix {
		black.Pix[i] = 20
		if i%4 == 3 {
			black.Pix[i] = 255
		}
	}
	edit(s, tt, func() { s.applyTheme(nativeLightTheme) })
	poke(s, func() {
		delete(s.art.m, "print:"+fixtureHeroURL)
		s.art.putImage(fixtureHeroURL, black)
	})
	edit(s, tt, func() { s.navigate(route{kind: "artist", id: fixtureArtistID}) })
	tt.Advance(2 * time.Second)
	settle(tt)
	shot(t, tt, "hero-black-fade-1280")
	img := tt.Image()
	// A row over the header's text, across the page right of the sidebar.
	b := img.Bounds()
	y := int(58 * float32(b.Dy()) / 800)
	at := func(x int) int { return int(img.RGBAAt(x*b.Dx()/1280, y).G) }
	if far, near := at(1270), at(240); far < 70 || far > near-20 || near < 130 {
		t.Errorf("the photo is %d at the far edge and %d by the sidebar; want a light print that deepens a shade", far, near)
	}
	steps, wide := 0, 0
	for x := 241; x < 1270; x++ {
		switch d := at(x-1) - at(x); {
		case d < 0:
			t.Fatalf("the slope turns back at %d: %d to %d", x, at(x-1), at(x))
		case d > 1:
			wide++
		case d > 0:
			steps++
		}
	}
	if wide > 0 || steps < 20 {
		t.Errorf("the slope has %d steps of more than one level and %d small ones; want none and at least 20", wide, steps)
	}
}
