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
	"aria.fm/internal/theme"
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
	for _, e := range theme.Catalog {
		slug := e.Doc.Slug
		if only != "" && !strings.Contains(","+only+",", ","+slug+",") ||
			only == "" && e.Doc.Mode != "light" && slug != "catppuccin-mocha" {
			continue
		}
		for _, sz := range []struct{ w, h int }{{940, 710}, {420, 800}} {
			s, tt, _ := newTestShell(t, sz.w, sz.h, false)
			edit(s, tt, func() { s.applyTheme("builtin:" + slug) })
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
