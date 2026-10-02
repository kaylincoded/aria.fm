package imgproxy

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// aria.fm-92k: the content type used to live in a .ct sidecar written beside
// every cached image, so a cache HIT cost two ReadFiles. It is derivable from
// the bytes, and the sidecars were not free — 10,097 of them holding ~10 bytes
// each occupied 40 MB, all of it block overhead.

func encoded(t *testing.T, kind string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	var err error
	switch kind {
	case "jpeg":
		err = jpeg.Encode(&buf, img, nil)
	case "png":
		err = png.Encode(&buf, img)
	case "gif":
		err = gif.Encode(&buf, img, nil)
	default:
		t.Fatalf("unknown kind %q", kind)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSniffTypeNamesRealImages(t *testing.T) {
	for kind, want := range map[string]string{
		"jpeg": "image/jpeg",
		"png":  "image/png",
		"gif":  "image/gif",
	} {
		if got := sniffType(encoded(t, kind)); got != want {
			t.Errorf("%s sniffed as %q, want %q", kind, got, want)
		}
	}
	// WebP by its magic bytes — Spotify serves it and no encoder ships in
	// the standard library.
	webp := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), make([]byte, 16)...)
	if got := sniffType(webp); got != "image/webp" {
		t.Errorf("webp sniffed as %q", got)
	}
}

// Anything unrecognisable falls back to image/jpeg rather than to
// application/octet-stream, which a browser refuses to render. The proxy's
// contract is that it never makes an image fail that would otherwise have
// loaded, so a wrong-but-renderable guess beats a correct refusal.
func TestSniffTypeFallsBackToJPEG(t *testing.T) {
	for name, body := range map[string][]byte{
		"empty":     {},
		"text":      []byte("this is not an image at all, it is prose"),
		"html":      []byte("<!doctype html><html></html>"),
		"zero-ish":  make([]byte, 64),
		"truncated": encoded(t, "png")[:2],
	} {
		if got := sniffType(body); got != "image/jpeg" {
			t.Errorf("%s sniffed as %q, want the image/jpeg fallback", name, got)
		}
	}
}

// The behaviour that matters: a cache hit reports the right type with no
// sidecar on disk, and the fetch does not go to the network.
func TestCacheHitTypesItselfWithNoSidecar(t *testing.T) {
	dir := t.TempDir()
	s := New("", testDomains)
	s.dir = dir

	const url = "https://i.img.example/image/whatever"
	body := encoded(t, "png")
	if err := os.WriteFile(filepath.Join(dir, hashName(url)), body, 0o644); err != nil {
		t.Fatal(err)
	}

	// No transport at all: a network attempt is a panic, not a silent pass.
	s.http = nil

	data, ctype, err := s.fetch(context.Background(), url)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if !bytes.Equal(data, body) {
		t.Error("returned bytes differ from the cached file")
	}
	if ctype != "image/png" {
		t.Errorf("ctype = %q, want image/png", ctype)
	}

	// And nothing new was written beside it.
	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(des) != 1 {
		names := make([]string, 0, len(des))
		for _, de := range des {
			names = append(names, de.Name())
		}
		t.Errorf("cache dir holds %v, want just the image", names)
	}
}
