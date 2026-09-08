import { useEffect, useRef } from "react";
import { Renderer, Triangle, Program, Mesh } from "ogl";
import type { Palette, RGB } from "../lib/palette";

// The ambient album-art gradient — the headline shader from
// docs/motion-and-shaders.md §3.1. A single fullscreen triangle (no scene
// graph) drifts a slow, organic color field sampled from the now-playing
// cover, so the detail backdrop "breathes" the album's palette.
//
// One WebGL context, mounted once for the life of the component (which itself
// only lives while a detail route is on screen — HeroBackdropLayer owns it).
// Uniforms are mutated via refs; the renderer is never recreated on prop
// change. Colors lerp toward their target each frame so a track change
// cross-fades the field instead of cutting.
//
// Perf guardrails (§5): DPR capped at 1.5 (fractional Wayland scaling reports
// 2x+, invisible for a soft gradient); rAF paused on document.hidden and
// window blur (Wayland can fully occlude); time delta clamped so a
// backgrounded tab can't make the field jump on resume. prefers-reduced-motion
// freezes the field to a single static frame (still colored — just not moving).

// --- defaults: a calm deep slate, used before a palette resolves ---
const DEFAULT: Palette = {
  a: [0.04, 0.045, 0.06],
  b: [0.09, 0.10, 0.14],
  c: [0.06, 0.07, 0.10],
};

const vertex = /* glsl */ `
  attribute vec2 uv;
  attribute vec2 position;
  varying vec2 vUv;
  void main() {
    vUv = uv;
    gl_Position = vec4(position, 0.0, 1.0);
  }
`;

// Ashima 3D simplex noise (public domain) + the Stripe-style color pooling.
const fragment = /* glsl */ `
  precision highp float;
  varying vec2 vUv;
  uniform vec2 uRes;
  uniform float uTime;
  uniform float uAudio;   // reserved for P2 audio reactivity; 0 for now
  uniform vec3 uColorA;   // dark base
  uniform vec3 uColorB;   // primary accent
  uniform vec3 uColorC;   // secondary accent

  vec3 mod289(vec3 x){ return x - floor(x * (1.0/289.0)) * 289.0; }
  vec4 mod289(vec4 x){ return x - floor(x * (1.0/289.0)) * 289.0; }
  vec4 permute(vec4 x){ return mod289(((x*34.0)+1.0)*x); }
  vec4 taylorInvSqrt(vec4 r){ return 1.79284291400159 - 0.85373472095314 * r; }

  float snoise(vec3 v){
    const vec2 C = vec2(1.0/6.0, 1.0/3.0);
    const vec4 D = vec4(0.0, 0.5, 1.0, 2.0);
    vec3 i  = floor(v + dot(v, C.yyy));
    vec3 x0 = v - i + dot(i, C.xxx);
    vec3 g = step(x0.yzx, x0.xyz);
    vec3 l = 1.0 - g;
    vec3 i1 = min(g.xyz, l.zxy);
    vec3 i2 = max(g.xyz, l.zxy);
    vec3 x1 = x0 - i1 + C.xxx;
    vec3 x2 = x0 - i2 + C.yyy;
    vec3 x3 = x0 - D.yyy;
    i = mod289(i);
    vec4 p = permute(permute(permute(
              i.z + vec4(0.0, i1.z, i2.z, 1.0))
            + i.y + vec4(0.0, i1.y, i2.y, 1.0))
            + i.x + vec4(0.0, i1.x, i2.x, 1.0));
    float n_ = 0.142857142857;
    vec3 ns = n_ * D.wyz - D.xzx;
    vec4 j = p - 49.0 * floor(p * ns.z * ns.z);
    vec4 x_ = floor(j * ns.z);
    vec4 y_ = floor(j - 7.0 * x_);
    vec4 x = x_ * ns.x + ns.yyyy;
    vec4 y = y_ * ns.x + ns.yyyy;
    vec4 h = 1.0 - abs(x) - abs(y);
    vec4 b0 = vec4(x.xy, y.xy);
    vec4 b1 = vec4(x.zw, y.zw);
    vec4 s0 = floor(b0) * 2.0 + 1.0;
    vec4 s1 = floor(b1) * 2.0 + 1.0;
    vec4 sh = -step(h, vec4(0.0));
    vec4 a0 = b0.xzyw + s0.xzyw * sh.xxyy;
    vec4 a1 = b1.xzyw + s1.xzyw * sh.zzww;
    vec3 p0 = vec3(a0.xy, h.x);
    vec3 p1 = vec3(a0.zw, h.y);
    vec3 p2 = vec3(a1.xy, h.z);
    vec3 p3 = vec3(a1.zw, h.w);
    vec4 norm = taylorInvSqrt(vec4(dot(p0,p0), dot(p1,p1), dot(p2,p2), dot(p3,p3)));
    p0 *= norm.x; p1 *= norm.y; p2 *= norm.z; p3 *= norm.w;
    vec4 m = max(0.6 - vec4(dot(x0,x0), dot(x1,x1), dot(x2,x2), dot(x3,x3)), 0.0);
    m = m * m;
    return 42.0 * dot(m*m, vec4(dot(p0,x0), dot(p1,x1), dot(p2,x2), dot(p3,x3)));
  }

  // Interleaved-gradient noise — one-line, texture-free dither (§3.2).
  float ign(vec2 p){
    return fract(52.9829189 * fract(dot(p, vec2(0.06711056, 0.00583715))));
  }

  void main() {
    // Aspect-correct so pools stay round on wide windows.
    vec2 p = vUv;
    p.x *= uRes.x / uRes.y;

    // Slow time (proposal: speed reads as premium when slow). Audio nudges it.
    float t = uTime * 0.05 * (1.0 + uAudio * 0.4);

    // Low spatial frequency, two layers at different scales/phases.
    float n1 = snoise(vec3(p * 1.5, t));
    float n2 = snoise(vec3(p * 2.4 + 7.3, t * 0.8 + 3.1));

    vec3 col = uColorA;

    // Sparse soft pools: smoothstep-gate then pow so accents appear in a few
    // soft blooms rather than an even wash (the Stripe recipe).
    float m1 = pow(smoothstep(0.0, 0.75, n1), 3.0);
    col = mix(col, uColorB, m1 * 0.85);

    float m2 = pow(smoothstep(0.10, 0.85, n2), 4.0);
    col = mix(col, uColorC, m2 * 0.65);

    // Radial fade toward the base at the edges — bleed, not a hard rectangle.
    float vig = smoothstep(1.15, 0.25, length(vUv - 0.5));
    col = mix(uColorA, col, vig);

    // Reserved audio swell (no-op while uAudio == 0).
    col += col * uAudio * 0.12;

    // Anti-banding dither: +-1/2 of one 8-bit step.
    col += (1.0 / 255.0) * ign(gl_FragCoord.xy) - (0.5 / 255.0);

    // Subtle animated film grain.
    col += (ign(gl_FragCoord.xy + fract(uTime) * 100.0) - 0.5) * 0.022;

    gl_FragColor = vec4(col, 1.0);
  }
`;

function prefersReducedMotion(): boolean {
  return (
    typeof window !== "undefined" &&
    !!window.matchMedia?.("(prefers-reduced-motion: reduce)").matches
  );
}

interface Props {
  // Target stops; null while a cover's palette is still resolving (the field
  // then holds its current colors rather than snapping to the default).
  colors: Palette | null;
  // CSS mix-blend-mode for the canvas against layers behind it. "screen" lets
  // the dark base drop out so only the bright accent pools add colored light
  // over the cover photo. Default "normal" (opaque field).
  blendMode?: string;
  opacity?: number;
}

export function ShaderBackdrop({ colors, blendMode, opacity = 1 }: Props) {
  const containerRef = useRef<HTMLDivElement>(null);
  // Target colors the per-frame lerp chases. Updated by the colors effect.
  const targetRef = useRef<Palette>(DEFAULT);
  // Holds the running loop's resume fn so a color change can wake a loop that
  // stopped itself (reduced-motion path). Set inside the mount effect.
  const wake = useRef<(() => void) | null>(null);

  useEffect(() => {
    const container = containerRef.current;
    if (!container) return;

    let renderer: Renderer;
    try {
      renderer = new Renderer({
        dpr: Math.min(window.devicePixelRatio || 1, 1.5),
        alpha: false,
        antialias: false,
        depth: false,
        stencil: false,
        powerPreference: "low-power",
      });
    } catch {
      // No WebGL — leave the static photo/scrim fallback in place.
      return;
    }

    const gl = renderer.gl;
    const canvas = gl.canvas as HTMLCanvasElement;
    canvas.style.position = "absolute";
    canvas.style.inset = "0";
    canvas.style.width = "100%";
    canvas.style.height = "100%";
    canvas.style.display = "block";
    container.appendChild(canvas);

    const geometry = new Triangle(gl);
    const program = new Program(gl, {
      vertex,
      fragment,
      uniforms: {
        uTime: { value: 0 },
        uAudio: { value: 0 },
        uRes: { value: [1, 1] },
        uColorA: { value: [...DEFAULT.a] },
        uColorB: { value: [...DEFAULT.b] },
        uColorC: { value: [...DEFAULT.c] },
      },
    });
    const mesh = new Mesh(gl, { geometry, program });

    const resize = () => {
      const w = container.clientWidth || 1;
      const h = container.clientHeight || 1;
      // Re-read the ratio instead of keeping the one captured at
      // construction: display scale moves devicePixelRatio, and a stale dpr
      // leaves the field rendering at the old resolution — soft at 125%,
      // wastefully oversampled at 80% (aria.fm-js84).
      renderer.dpr = Math.min(window.devicePixelRatio || 1, 1.5);
      renderer.setSize(w, h);
      program.uniforms.uRes.value = [gl.drawingBufferWidth, gl.drawingBufferHeight];
      // Resizing reallocates the drawing buffer, and a fresh buffer is blank
      // — opaque black here, since the context is alpha:false. The compositor
      // can present that before the next rAF paints, which read as a dark
      // flash across the hero on every zoom step. Paint the new buffer in the
      // same frame so there is never an empty one to show (aria.fm-js84).
      renderer.render({ scene: mesh });
    };
    resize();
    const ro = new ResizeObserver(resize);
    ro.observe(container);

    const reduced = prefersReducedMotion();

    // Lerp each color channel toward target; return true once settled.
    const lerpStops = (k: number): boolean => {
      const tgt = targetRef.current;
      let settled = true;
      const pairs: [number[], RGB][] = [
        [program.uniforms.uColorA.value as number[], tgt.a],
        [program.uniforms.uColorB.value as number[], tgt.b],
        [program.uniforms.uColorC.value as number[], tgt.c],
      ];
      for (const [cur, to] of pairs) {
        for (let i = 0; i < 3; i++) {
          const d = to[i] - cur[i];
          if (Math.abs(d) > 0.0015) settled = false;
          cur[i] += d * k;
        }
      }
      return settled;
    };

    let raf = 0;
    let last = 0;
    let time = 0;
    let paused = false;

    const tick = (now: number) => {
      raf = 0;
      const dt = last ? Math.min((now - last) / 1000, 0.05) : 0.016;
      last = now;
      if (!reduced) {
        time += dt;
        program.uniforms.uTime.value = time;
      }
      // Snap when reduced (no continuous loop to smooth over), else ease.
      const settled = lerpStops(reduced ? 1 : Math.min(dt * 2.5, 1));
      renderer.render({ scene: mesh });

      // Reduced motion: stop once colors have settled — wakes again on change.
      if (reduced && settled) return;
      if (!paused) raf = requestAnimationFrame(tick);
    };

    const ensureRunning = () => {
      if (!raf && !paused) {
        last = 0;
        raf = requestAnimationFrame(tick);
      }
    };
    // Exposed so the colors effect can wake a stopped (reduced/settled) loop.
    wake.current = ensureRunning;

    const onVisibility = () => {
      paused = document.hidden;
      if (paused) {
        if (raf) cancelAnimationFrame(raf);
        raf = 0;
      } else {
        ensureRunning();
      }
    };
    const onBlur = () => {
      paused = true;
      if (raf) cancelAnimationFrame(raf);
      raf = 0;
    };
    const onFocus = () => {
      paused = false;
      ensureRunning();
    };
    document.addEventListener("visibilitychange", onVisibility);
    window.addEventListener("blur", onBlur);
    window.addEventListener("focus", onFocus);

    ensureRunning();

    return () => {
      wake.current = null;
      if (raf) cancelAnimationFrame(raf);
      document.removeEventListener("visibilitychange", onVisibility);
      window.removeEventListener("blur", onBlur);
      window.removeEventListener("focus", onFocus);
      ro.disconnect();
      // Release the GL context explicitly — Chromium hard-caps live contexts
      // and silently drops the oldest, so we don't leak across detail-route
      // enter/exit cycles.
      const lose = gl.getExtension("WEBGL_lose_context");
      lose?.loseContext();
      if (canvas.parentNode === container) container.removeChild(canvas);
    };
    // Mount once. Color changes are handled by the separate effect below.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (colors) {
      targetRef.current = colors;
      wake.current?.();
    }
  }, [colors]);

  return (
    <div
      ref={containerRef}
      className="absolute inset-0 pointer-events-none"
      style={{
        zIndex: 0,
        contain: "strict",
        mixBlendMode: blendMode as React.CSSProperties["mixBlendMode"],
        opacity,
      }}
      aria-hidden
    />
  );
}
