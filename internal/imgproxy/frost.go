package imgproxy

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // register the PNG decoder alongside JPEG
	"math"
)

// Frost renditions (aria.fm-zdr6). The track-list panels on artist and
// album pages show a heavily blurred copy of the hero behind their rows,
// clipped to the panel. Blurring it in CSS meant a full-window Gaussian
// on every scroll frame; this does the Gaussian ONCE, here, and the
// frontend renders the result as a plain image. Cached on disk beside the
// original as <hash>.frost, so each hero pays for it a single time.
//
// The look to match is CSS blur(24px) on the hero rendered ~1125px tall:
// a radius of ~2% of the image. Done at a reduced working width the
// kernel is small and the encode is tiny; upscaling a properly blurred
// image stays smooth because the blur already removed everything the
// upscale could alias on (a plain thumbnail upscale keeps its JPEG
// speckle — measured, and rejected).
const (
	frostWidth   = 320   // working width the rendition is produced at
	frostSigma   = 0.021 // Gaussian sigma as a fraction of the longer side
	frostQuality = 82    // JPEG quality of the encoded rendition
)

// FrostRendition decodes data, downsamples it to frostWidth, Gaussian-blurs
// it and re-encodes it as JPEG. Exported for cmd/frost-probe.
func FrostRendition(data []byte) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("imgproxy: decode for frost: %w", err)
	}
	small := Downsample(src, frostWidth)
	b := small.Bounds()
	longer := b.Dx()
	if b.Dy() > longer {
		longer = b.Dy()
	}
	blurred := gaussianBlur(small, frostSigma*float64(longer))
	var out bytes.Buffer
	if err := jpeg.Encode(&out, blurred, &jpeg.Options{Quality: frostQuality}); err != nil {
		return nil, fmt.Errorf("imgproxy: encode frost: %w", err)
	}
	return out.Bytes(), nil
}

// Downsample box-averages src to the given width (aspect preserved). Never
// upsamples: a source narrower than width is copied as-is. Area averaging,
// not point sampling, so the result carries no aliasing for a later blur to
// smear into false detail.
//
// Exported for internal/backdrop (aria.fm-z9zq), which fits a user's image to
// a maximum width and wants the same filter rather than a second copy of it.
func Downsample(src image.Image, width int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= width {
		out := image.NewRGBA(image.Rect(0, 0, sw, sh))
		for y := 0; y < sh; y++ {
			for x := 0; x < sw; x++ {
				out.Set(x, y, src.At(sb.Min.X+x, sb.Min.Y+y))
			}
		}
		return out
	}
	dw := width
	dh := int(math.Round(float64(sh) * float64(dw) / float64(sw)))
	if dh < 1 {
		dh = 1
	}
	out := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		y0 := sb.Min.Y + y*sh/dh
		y1 := sb.Min.Y + (y+1)*sh/dh
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < dw; x++ {
			x0 := sb.Min.X + x*sw/dw
			x1 := sb.Min.X + (x+1)*sw/dw
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, b, n uint64
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					cr, cg, cb, _ := src.At(xx, yy).RGBA()
					r += uint64(cr >> 8)
					g += uint64(cg >> 8)
					b += uint64(cb >> 8)
					n++
				}
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r / n), uint8(g / n), uint8(b / n), 255})
		}
	}
	return out
}

// gaussianBlur applies a separable Gaussian of the given sigma (pixels),
// clamping at the edges so borders don't darken.
func gaussianBlur(src *image.RGBA, sigma float64) *image.RGBA {
	if sigma <= 0 {
		return src
	}
	radius := int(math.Ceil(sigma * 3))
	kernel := make([]float64, 2*radius+1)
	var sum float64
	for i := -radius; i <= radius; i++ {
		v := math.Exp(-float64(i*i) / (2 * sigma * sigma))
		kernel[i+radius] = v
		sum += v
	}
	for i := range kernel {
		kernel[i] /= sum
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	tmp := image.NewRGBA(b)
	out := image.NewRGBA(b)
	clamp := func(v, hi int) int {
		if v < 0 {
			return 0
		}
		if v >= hi {
			return hi - 1
		}
		return v
	}
	// Horizontal pass.
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var r, g, bl float64
			for k := -radius; k <= radius; k++ {
				i := src.PixOffset(clamp(x+k, w), y)
				kv := kernel[k+radius]
				r += float64(src.Pix[i]) * kv
				g += float64(src.Pix[i+1]) * kv
				bl += float64(src.Pix[i+2]) * kv
			}
			o := tmp.PixOffset(x, y)
			tmp.Pix[o], tmp.Pix[o+1], tmp.Pix[o+2], tmp.Pix[o+3] = uint8(r+0.5), uint8(g+0.5), uint8(bl+0.5), 255
		}
	}
	// Vertical pass.
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var r, g, bl float64
			for k := -radius; k <= radius; k++ {
				i := tmp.PixOffset(x, clamp(y+k, h))
				kv := kernel[k+radius]
				r += float64(tmp.Pix[i]) * kv
				g += float64(tmp.Pix[i+1]) * kv
				bl += float64(tmp.Pix[i+2]) * kv
			}
			o := out.PixOffset(x, y)
			out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = uint8(r+0.5), uint8(g+0.5), uint8(bl+0.5), 255
		}
	}
	return out
}
