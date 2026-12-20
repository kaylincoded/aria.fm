package report

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
)

// MaxScreenshotSide is the widest or tallest screenshot report.aria.fm takes
// (src/png.ts in the report service).
const MaxScreenshotSide = 4096

// FitScreenshot returns the window's PNG as it is when it is within max
// bytes and MaxScreenshotSide on each side, or halved until it is: a HiDPI
// window full of artwork can pass the service's 3 MB (aria.fm-gxdu.6), and a
// 5K one is too wide for it however small it compresses (aria.fm-gxdu.8.6).
// Halving averages each 2×2 block, so text stays readable as far as it can.
func FitScreenshot(pngData []byte, max int) ([]byte, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(pngData))
	if err != nil {
		return nil, err
	}
	fits := func(w, h, n int) bool { return n <= max && w <= MaxScreenshotSide && h <= MaxScreenshotSide }
	if fits(cfg.Width, cfg.Height, len(pngData)) {
		return pngData, nil
	}
	src, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		return nil, err
	}
	img := image.NewRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	for img.Bounds().Dx() > 1 && img.Bounds().Dy() > 1 {
		img = halve(img)
		var b bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, img); err != nil {
			return nil, err
		}
		if fits(img.Bounds().Dx(), img.Bounds().Dy(), b.Len()) {
			return b.Bytes(), nil
		}
	}
	return nil, errors.New("report: screenshot cannot be made small enough")
}

// halve is a 2×2 box filter.
func halve(src *image.RGBA) *image.RGBA {
	w, h := src.Bounds().Dx()/2, src.Bounds().Dy()/2
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var sum [4]int
			for dy := 0; dy < 2; dy++ {
				i := src.PixOffset(src.Bounds().Min.X+2*x, src.Bounds().Min.Y+2*y+dy)
				for c := 0; c < 8; c++ {
					sum[c%4] += int(src.Pix[i+c])
				}
			}
			j := dst.PixOffset(x, y)
			for c := 0; c < 4; c++ {
				dst.Pix[j+c] = uint8(sum[c] / 4)
			}
		}
	}
	return dst
}
