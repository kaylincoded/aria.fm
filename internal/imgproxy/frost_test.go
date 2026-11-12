package imgproxy

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"testing"
)

// A 640x640 test hero: hard vertical edge, dark left / bright right.
func edgeImage(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 640, 640))
	for y := 0; y < 640; y++ {
		for x := 0; x < 640; x++ {
			c := color.RGBA{20, 20, 20, 255}
			if x >= 320 {
				c = color.RGBA{230, 230, 230, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The rendition is downsampled to the working width and its hard edge
// becomes a monotonic ramp spanning well over the blur radius — i.e. it
// is an actual Gaussian, not a resize.
func TestFrostRendition_BlursEdge(t *testing.T) {
	out, err := FrostRendition(edgeImage(t))
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	if b.Dx() != frostWidth || b.Dy() != frostWidth {
		t.Fatalf("want %dx%d rendition, got %dx%d", frostWidth, frostWidth, b.Dx(), b.Dy())
	}
	lum := func(x int) float64 {
		r, g, bl, _ := img.At(x, b.Dy()/2).RGBA()
		return float64(r>>8+g>>8+bl>>8) / 3
	}
	// Ramp width: pixels whose value sits clearly between the two plateaus.
	ramp := 0
	prev := lum(0)
	for x := 1; x < b.Dx(); x++ {
		v := lum(x)
		if v < prev-3 {
			t.Fatalf("luminance not monotonic at x=%d: %.1f -> %.1f", x, prev, v)
		}
		if v > 40 && v < 210 {
			ramp++
		}
		prev = v
	}
	if ramp < 12 { // ≈2σ at sigma 6.7px on a 320px rendition
		t.Fatalf("edge ramp only %d px wide — not blurred", ramp)
	}
	if len(out) >= len(edgeImage(t)) {
		t.Fatalf("rendition (%d bytes) should be smaller than the source", len(out))
	}
}

func TestFrostRendition_RejectsGarbage(t *testing.T) {
	if _, err := FrostRendition([]byte("not an image")); err == nil {
		t.Fatal("want decode error")
	}
}

// FrostImage's rendition is a JPEG, and asking for it leaves the original
// as it was: Image still returns the source bytes, from the cache. (The web
// handler's ?frost=1 test held the same two things over HTTP; that it is
// computed once is TestFrostImageIsCached.)
func TestFrostImageIsAJPEGAndLeavesTheOriginal(t *testing.T) {
	hero := edgeImage(t)
	hits := 0
	s := newTestService(t, rtFunc(func(r *http.Request) (*http.Response, error) {
		hits++
		return resp(200, "image/jpeg", string(hero)), nil
	}))
	const raw = "https://i.img.example/image/abc"
	frost, err := s.FrostImage(context.Background(), raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := jpeg.Decode(bytes.NewReader(frost)); err != nil {
		t.Fatalf("the rendition is not a JPEG: %v", err)
	}
	if bytes.Equal(frost, hero) {
		t.Fatal("the rendition is the original")
	}
	plain, err := s.Image(context.Background(), raw)
	if err != nil || !bytes.Equal(plain, hero) {
		t.Fatalf("Image no longer returns the original bytes (err %v)", err)
	}
	if hits != 1 {
		t.Fatalf("original fetched %d times, want 1", hits)
	}
}
