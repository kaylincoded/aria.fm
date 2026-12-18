package report

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"testing"
)

// noisy is a PNG that compresses badly, as a busy window does.
func noisy(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewPCG(1, 2))
	for i := range img.Pix {
		img.Pix[i] = byte(r.IntN(256))
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestAScreenshotThatFitsIsSentAsItIs(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 40))
	img.Set(1, 1, color.White)
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	got, err := FitScreenshot(b.Bytes(), LimitScreenshot)
	if err != nil || !bytes.Equal(got, b.Bytes()) {
		t.Fatalf("a small screenshot changed (%v)", err)
	}
}

func TestATooLargeScreenshotIsScaledUntilItFits(t *testing.T) {
	big := noisy(t, 800, 600) // about 1.9 MB of noise
	const limit = 400_000
	if len(big) <= limit {
		t.Fatalf("fixture too small: %d", len(big))
	}
	got, err := FitScreenshot(big, limit)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > limit {
		t.Fatalf("%d bytes, want at most %d", len(got), limit)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width >= 800 || cfg.Width*3 != cfg.Height*4 {
		t.Errorf("scaled to %dx%d; want smaller, same 4:3", cfg.Width, cfg.Height)
	}
}

func TestAScreenshotThatIsNotAPNGIsRefused(t *testing.T) {
	if _, err := FitScreenshot([]byte("not a png"), LimitScreenshot); err == nil {
		t.Fatal("want an error")
	}
}
