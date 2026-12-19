package window

import (
	"testing"

	"aria.fm/pkg/types"
)

// HeroBackdrop.tsx: the layer resolves the hero's palette (useAlbumPalette)
// for the instant floor under the photo and the shader field screened over
// it.
func TestHeroUsesTheCoverPalette(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "album", id: "al-1"})
	retouch(s)
	settle(tt)
	url := s.hero().shown
	if url == "" {
		t.Fatal("no hero")
	}
	p := s.art.palette(url)
	if p == nil {
		t.Fatalf("no palette for %s", url)
	}
	f := featureState(s, "shader:hero", func() *shaderField { return nil })
	if f == nil || f.target != *p {
		t.Fatalf("the shader field chases %v, want the cover's %v", f, *p)
	}
}

// warmAlbum warms the hero's palette with its photo (imageCache.warmHero),
// so the backdrop color doesn't land a beat after the photo.
func TestWarmAlbumWarmsThePalette(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.warmAlbum("al-1")
	retouch(s)
	settle(tt)
	s.warmAlbum("al-1")
	retouch(s)
	a, _ := peek[*types.Album](s, "album:al-1")
	if _, asked := s.art.palettes[artURL(a.Images, "large")]; !asked {
		t.Fatal("the palette wasn't warmed")
	}
}
