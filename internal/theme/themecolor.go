package theme

import (
	"math"
	"strconv"
	"strings"
)

// Color primitives for the theme engine, lib/theme/color.ts (aria.fm-0lnu).
//
// OKLCH carries a palette's hue and chroma; WCAG relative luminance measures
// the contrast ratios that are preserved across themes. Only what derive
// needs.

// RGB is sRGB, each component 0..1; oklch's h is in degrees.
type RGB [3]float64

type oklch struct{ L, C, H float64 }

// Oklch is the color of OKLCH lightness l, chroma c and hue h in degrees.
func Oklch(l, c, h float64) RGB { return OklchToRgb(oklch{L: l, C: c, H: h}) }

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// ParseHex takes #rgb, #rrggbb or #rrggbbaa, the only forms a theme
// document may write; alpha is dropped, as v0.8.2's lib/theme did.
func ParseHex(hex string) RGB {
	h := strings.TrimPrefix(hex, "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) > 6 {
		h = h[:6]
	}
	var out RGB
	for i := range 3 {
		v, _ := strconv.ParseUint(h[i*2:i*2+2], 16, 8)
		out[i] = float64(v) / 255
	}
	return out
}

func ToHex(c RGB) string {
	var b strings.Builder
	b.WriteByte('#')
	for _, v := range c {
		s := strconv.FormatInt(int64(math.Round(clamp01(v)*255)), 16)
		if len(s) == 1 {
			b.WriteByte('0')
		}
		b.WriteString(s)
	}
	return b.String()
}

func toLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func toGamma(v float64) float64 {
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

// Luminance is WCAG 2.1 relative Luminance.
func Luminance(c RGB) float64 {
	r, g, b := toLinear(c[0]), toLinear(c[1]), toLinear(c[2])
	return 0.2126*r + 0.7152*g + 0.0722*b
}

// Contrast is the WCAG 2.1 Contrast ratio, 1..21. Order-independent.
func Contrast(a, b RGB) float64 {
	la, lb := Luminance(a), Luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

func RgbToOklch(c RGB) oklch {
	r, g, b := toLinear(c[0]), toLinear(c[1]), toLinear(c[2])
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	L := 0.2104542553*l + 0.793617785*m - 0.0040720468*s
	A := 1.9779984951*l - 2.428592205*m + 0.4505937099*s
	B := 0.0259040371*l + 0.7827717662*m - 0.808675766*s
	return oklch{L: L, C: math.Hypot(A, B), H: math.Mod(math.Atan2(B, A)*180/math.Pi+360, 360)}
}

// OklchToRgb is OKLCH back to sRGB, clamped into gamut. Out-of-gamut
// components come back silently desaturated rather than failing, so derive
// never asks for a chroma it has not checked (docs/theming.md).
func OklchToRgb(c oklch) RGB {
	A := c.C * math.Cos(c.H*math.Pi/180)
	B := c.C * math.Sin(c.H*math.Pi/180)
	l := c.L + 0.3963377774*A + 0.2158037573*B
	m := c.L - 0.1055613458*A - 0.0638541728*B
	s := c.L - 0.0894841775*A - 1.291485548*B
	l, m, s = l*l*l, m*m*m, s*s*s
	r := 4.0767416621*l - 3.3077115913*m + 0.2309699292*s
	g := -1.2684380046*l + 2.6097574011*m - 0.3413193965*s
	b := -0.0041960863*l - 0.7034186147*m + 1.707614701*s
	return RGB{toGamma(clamp01(r)), toGamma(clamp01(g)), toGamma(clamp01(b))}
}

// IsLight is true when a ground is light enough that surfaces must step
// DOWN from it.
func IsLight(ground RGB) bool { return RgbToOklch(ground).L > 0.5 }

// fitResult is a fitted color and the ratio it actually reached, which
// differs from the target only at the ends of the range.
type fitResult struct {
	c     RGB
	Ratio float64
}

// FitToContrast finds the color at a given CONTRAST RATIO from a ground,
// carrying a chosen hue and chroma.
//
// A ratio search, not a lightness offset: the same ΔL is 1.10 against black
// but 1.87 against #1e1e2e, so a reused delta makes panels visibly lighter
// on other themes. The search runs away from the ground, so light themes
// walk surfaces down without a sign flip.
func FitToContrast(ground RGB, target, chroma, hue float64) fitResult {
	groundL := RgbToOklch(ground).L
	light := groundL > 0.5
	// Contrast grows monotonically as L moves away from the ground, so bisect.
	lo, hi := groundL, 1.0
	if light {
		lo, hi = 0, groundL
	}
	best := fitResult{c: OklchToRgb(oklch{L: groundL, C: chroma, H: hue}), Ratio: 1}
	for range 40 {
		mid := (lo + hi) / 2
		c := OklchToRgb(oklch{L: mid, C: chroma, H: hue})
		ratio := Contrast(c, ground)
		if math.Abs(ratio-target) < math.Abs(best.Ratio-target) {
			best = fitResult{c: c, Ratio: ratio}
		}
		// Moving away from the ground raises the ratio, which is down
		// the lightness scale on a light ground and up on a dark one.
		if (ratio < target) == light {
			hi = mid
		} else {
			lo = mid
		}
	}
	return best
}
