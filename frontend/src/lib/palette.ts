import { useEffect, useState } from "react";
import { Vibrant } from "node-vibrant/browser";

// Dominant-color extraction for the ambient shader backdrop (see
// components/ShaderBackdrop.tsx and the proposal docs/motion-and-shaders.md
// §3.1). We pull a small, stable set of stops from the now-front cover and
// feed them to the gradient as uniforms.
//
// Covers come from the same-origin Go image proxy (/img?u=...), so the
// canvas node-vibrant draws into is NOT tainted — pixel reads succeed without
// any CORS dance. Extraction is downscaled (maxDimension 96) and cached by
// src string, so each album is sampled at most once per session.

// Normalized linear-ish 0..1 RGB triplet (GLSL-ready).
export type RGB = [number, number, number];

export interface Palette {
  // Dark, desaturated base — fills most of the field. Tinted off pure black.
  a: RGB;
  // Primary vibrant accent — appears in sparse soft pools.
  b: RGB;
  // Secondary accent — lighter/cooler, layered under the primary.
  c: RGB;
}

const cache = new Map<string, Palette>();
const inflight = new Map<string, Promise<Palette | null>>();

function norm(rgb: number[]): RGB {
  return [rgb[0] / 255, rgb[1] / 255, rgb[2] / 255];
}

function scale([r, g, b]: RGB, f: number): RGB {
  return [r * f, g * f, b * f];
}

// Proposal §3.1 craft rule: "tint the darks; none of the 'blacks' should be
// pure black." Lift each channel to a small floor so the base reads as a deep
// color, not a void.
function tintDarks([r, g, b]: RGB, floor = 0.035): RGB {
  return [Math.max(r, floor), Math.max(g, floor), Math.max(b, floor)];
}

async function extract(src: string): Promise<Palette | null> {
  try {
    const pal = await Vibrant.from(src)
      .maxDimension(96) // downscale before quantizing — fast, plenty for color
      .quality(3)
      .getPalette();

    // Fallback chains: album art doesn't always yield every swatch.
    const base = pal.DarkMuted ?? pal.DarkVibrant ?? pal.Muted;
    const acc1 = pal.Vibrant ?? pal.LightVibrant ?? pal.Muted;
    const acc2 = pal.LightVibrant ?? pal.Muted ?? pal.Vibrant;
    if (!base || !acc1 || !acc2) return null;

    return {
      // Darken the base further for depth, then tint off black.
      a: tintDarks(scale(norm(base.rgb), 0.5)),
      b: norm(acc1.rgb),
      c: norm(acc2.rgb),
    };
  } catch {
    // WebGL/canvas read failure, decode error, etc. — caller falls back to the
    // static dark backdrop.
    return null;
  }
}

// Kick off extraction for a src without subscribing — lets callers pre-warm the
// palette on hover (proposal §3.1: "pre-warmed on grid-cell hover"). Safe to
// call repeatedly; dedupes via the cache + inflight maps.
export function warmPalette(src: string | undefined): void {
  if (!src || cache.has(src) || inflight.has(src)) return;
  const p = extract(src);
  inflight.set(src, p);
  p.then((res) => {
    inflight.delete(src);
    if (res) cache.set(src, res);
  });
}

// useAlbumPalette resolves the cover at `src` to a 3-stop Palette, cached by
// src. Returns null until the first extraction for a new src completes; while
// loading it intentionally returns null (not a stale palette) so the backdrop
// holds its current colors rather than flashing.
export function useAlbumPalette(src: string | undefined): Palette | null {
  const [pal, setPal] = useState<Palette | null>(() =>
    src ? cache.get(src) ?? null : null,
  );

  useEffect(() => {
    if (!src) {
      setPal(null);
      return;
    }
    const cached = cache.get(src);
    if (cached) {
      setPal(cached);
      return;
    }
    let alive = true;
    let p = inflight.get(src);
    if (!p) {
      p = extract(src);
      inflight.set(src, p);
    }
    p.then((res) => {
      inflight.delete(src);
      if (res) cache.set(src, res);
      if (alive) setPal(res);
    });
    return () => {
      alive = false;
    };
  }, [src]);

  return pal;
}
