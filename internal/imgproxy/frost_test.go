package imgproxy

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"net/url"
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

// ?frost=1 serves the rendition as JPEG, computes it once, and never
// re-fetches the original for it.
func TestServeHTTP_FrostCachedRendition(t *testing.T) {
	hero := edgeImage(t)
	hits := 0
	s := newTestService(t, rtFunc(func(r *http.Request) (*http.Response, error) {
		hits++
		return resp(200, "image/jpeg", string(hero)), nil
	}))
	get := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/?u="+url.QueryEscape("https://i.img.example/image/abc")+"&frost=1", nil)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		return rec
	}
	first := get()
	if first.Code != 200 || first.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("want 200 image/jpeg, got %d %s", first.Code, first.Header().Get("Content-Type"))
	}
	if _, err := jpeg.Decode(bytes.NewReader(first.Body.Bytes())); err != nil {
		t.Fatalf("body is not a JPEG: %v", err)
	}
	second := get()
	if hits != 1 {
		t.Fatalf("original fetched %d times, want 1", hits)
	}
	if !bytes.Equal(first.Body.Bytes(), second.Body.Bytes()) {
		t.Fatal("cached rendition differs from the first")
	}
	// The plain route still serves the original untouched.
	plain := do(s, "https://i.img.example/image/abc")
	if !bytes.Equal(plain.Body.Bytes(), hero) {
		t.Fatal("plain route no longer serves the original bytes")
	}
}
