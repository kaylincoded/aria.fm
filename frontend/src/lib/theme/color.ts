// Colour primitives for the theme engine (aria.fm-0lnu).
//
// Two spaces, for two jobs. OKLCH because a palette's identity is its hue and
// chroma, and those have to survive being moved; WCAG relative luminance
// because the thing being preserved across themes is a set of CONTRAST RATIOS,
// and a ratio is what the eye is actually judging.
//
// Nothing here is a general colour library. It is the smallest set of
// conversions derive() needs, kept in one file so the maths is testable
// without a palette around it.

export type RGB = readonly [number, number, number]; // 0..1, sRGB
export type OKLCH = { L: number; C: number; h: number }; // h in degrees

const clamp01 = (v: number) => (v < 0 ? 0 : v > 1 ? 1 : v);

export function parseHex(hex: string): RGB {
  const h = hex.replace("#", "");
  const full =
    h.length === 3
      ? h
          .split("")
          .map((c) => c + c)
          .join("")
      : h.slice(0, 6);
  return [0, 2, 4].map((i) => parseInt(full.slice(i, i + 2), 16) / 255) as unknown as RGB;
}

export function toHex(rgb: RGB): string {
  return (
    "#" +
    rgb
      .map((v) =>
        Math.round(clamp01(v) * 255)
          .toString(16)
          .padStart(2, "0"),
      )
      .join("")
  );
}

const toLinear = (v: number) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
const toGamma = (v: number) => (v <= 0.0031308 ? v * 12.92 : 1.055 * v ** (1 / 2.4) - 0.055);

/** WCAG 2.1 relative luminance. */
export function luminance(rgb: RGB): number {
  const [r, g, b] = rgb.map(toLinear);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** WCAG 2.1 contrast ratio, 1..21. Order-independent. */
export function contrast(a: RGB, b: RGB): number {
  const la = luminance(a);
  const lb = luminance(b);
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
}

export function rgbToOklch(rgb: RGB): OKLCH {
  const [r, g, b] = rgb.map(toLinear);
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  const L = 0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s;
  const A = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s;
  const B = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s;
  return {
    L,
    C: Math.hypot(A, B),
    h: ((Math.atan2(B, A) * 180) / Math.PI + 360) % 360,
  };
}

/**
 * OKLCH back to sRGB, clamped into gamut.
 *
 * The clamp is why derive() never asks for a chroma it has not already
 * checked: out-of-gamut components come back silently desaturated rather than
 * failing, which is exactly how holding the rose's chroma while lifting its
 * lightness lost 29% of it on Nord and Everforest (docs/theming.md).
 */
export function oklchToRgb({ L, C, h }: OKLCH): RGB {
  const A = C * Math.cos((h * Math.PI) / 180);
  const B = C * Math.sin((h * Math.PI) / 180);
  const l = (L + 0.3963377774 * A + 0.2158037573 * B) ** 3;
  const m = (L - 0.1055613458 * A - 0.0638541728 * B) ** 3;
  const s = (L - 0.0894841775 * A - 1.291485548 * B) ** 3;
  const r = 4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s;
  const g = -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s;
  const b = -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s;
  return [toGamma(clamp01(r)), toGamma(clamp01(g)), toGamma(clamp01(b))] as const;
}

/** True when a ground is light enough that surfaces must step DOWN from it. */
export function isLight(ground: RGB): boolean {
  return rgbToOklch(ground).L > 0.5;
}

export interface FitResult {
  rgb: RGB;
  /** What was actually achieved. Differs from the target only at the ends of the range. */
  ratio: number;
}

/**
 * Find the colour at a given CONTRAST RATIO from a ground, carrying a chosen
 * hue and chroma.
 *
 * This is the heart of the engine, and it is a ratio search rather than a
 * lightness offset for a reason worth keeping: contrast is a ratio and a delta
 * is not. aria.fm's card sits ΔL 0.170 above its background, which is 1.10
 * against pure black but 1.87 against #1e1e2e and 2.03 against #2d353b — so
 * reusing the delta turns a barely-there separation into a visibly lighter
 * panel on every theme that is not aria.fm's own.
 *
 * Polarity is free: the search runs away from the ground, so a light theme
 * walks its surfaces down without the caller flipping any sign.
 */
export function fitToContrast(
  ground: RGB,
  target: number,
  chroma: number,
  hue: number,
): FitResult {
  const groundL = rgbToOklch(ground).L;
  const light = groundL > 0.5;
  // Contrast grows monotonically as L moves away from the ground, so bisect.
  let lo = light ? 0 : groundL;
  let hi = light ? groundL : 1;
  let best: FitResult = {
    rgb: oklchToRgb({ L: groundL, C: chroma, h: hue }),
    ratio: 1,
  };
  for (let i = 0; i < 40; i++) {
    const mid = (lo + hi) / 2;
    const rgb = oklchToRgb({ L: mid, C: chroma, h: hue });
    const ratio = contrast(rgb, ground);
    if (Math.abs(ratio - target) < Math.abs(best.ratio - target)) best = { rgb, ratio };
    // Moving away from the ground raises the ratio.
    if (ratio < target) {
      if (light) hi = mid;
      else lo = mid;
    } else {
      if (light) lo = mid;
      else hi = mid;
    }
  }
  return best;
}
