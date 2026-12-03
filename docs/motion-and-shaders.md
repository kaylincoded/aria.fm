# aria.fm — Motion & Shader Design Proposal

> *"The head engineers and designers from Apple and Duolingo walk into aria.fm."*
> A proposal for making a desktop music collector's app feel **alive** — the
> little things, the motion language, and a tasteful shader layer — without
> sacrificing the 60fps floor or the calm of an app you stare at for hours.

**Status:** the proposal as written (aria.fm-46x), kept as the design record.
It was written for the web frontend, and what was built from it (the motion
tokens, the page stack's slide, the hero's cross-fade, the shader backdrop
behind detail pages, the theme cross-fade) has since been ported to the native
app with the rest of the interface (aria.fm-i24e). In `internal/window/` that is
`motion.go`, `nav.go`, `herofade.go`, `hero.go`, `shader.go`, `backdropblur.go`
and `themefade.go`, drawn with MyGo's `ui` package: there is no React, no
Tailwind, no Electron and no WebGL context in the app. Library choices and
Chromium guardrails below (`motion`, `ogl`, the 16-context limit) are about the
stack the proposal was written for; the timings, curves and restraint are what
carried over.
**Stack at the time of writing:** React 18.3, Tailwind v4, Electron/Chromium on
Wayland/Hyprland, react-virtuoso, cmdk. No `motion`/three/shader libs
installed. Page transitions hand-rolled (`PageStack.tsx`: translate3d +
opacity, double-rAF, `onTransitionEnd`).
**Hard constraints:** 60fps; honor `prefers-reduced-motion`; prior WebGL/blur
perf scars (see `docs/research/webkit-hyprland-performance.md`); battery-aware.

---

## 0. The thesis

Two design cultures inform this:

- **Apple / Linear / Raycast** — *speed as a feeling.* Motion below the
  100ms cause-and-effect threshold; on the hot path, the most premium signal is
  **no animation at all.** Composited properties only. Asymmetric timing
  (appear instant, dismiss gently).
- **Duolingo / The Browser Company (Arc/Dia)** — *optimize for feelings.*
  Spring physics, purposeful delight, sound + haptics as state signals, a couple
  of signature motions designed for an *emotion*, not a function.

aria.fm is a **daily-use collector's app**, not a landing page. The governing
rule everywhere below: **restraint on the hot path, craft in the ambient layer,
delight reserved for moments that earn it.** A churning full-screen shader hero
is portfolio flash; an album-art-derived gradient that breathes slowly behind
the now-playing view is alive.

---

## 1. The "little things" — field notes from world-class UIs

Concrete, sourced microinteraction parameters. (Linear's `--speed-*` tokens,
Sonner's CSS, Emil Kowalski's curves, Vercel's Web Interface Guidelines, and
Stripe's actual deminified shader are all verbatim from source; see §8.)

### 1.1 Raycast — the discipline of *not* animating
- **Window/palette open: 0ms.** Invoked hundreds of times/day; any enter
  animation reads as latency. *This is the single most important lesson.*
- **List selection highlight: instant**, sub-frame. Keyboard nav must feel 1:1.
- **Loading lives in a thin bar below the search field**, never a blocking spinner.
- **AI shimmer** — gradient sweeps across the *glyphs* to mean "still streaming."
  The text is the loader.
- **Confetti cannon** — one genuinely high-craft delight moment, reserved for
  success/celebration, never the hot path.

### 1.2 Linear — speed tokens & asymmetric timing
```
--speed-highlightFadeIn:   0s     /* appears INSTANTLY */
--speed-highlightFadeOut:  .15s   /* dismisses gently */
--speed-quickTransition:   .1s
--speed-regularTransition: .25s
--speed-slowTransition:    .35s   /* their "slow" */
```
- **Asymmetry is the trick:** action-feedback at 0s, dismissal over 150ms.
- **Never animate layout props** (`width/height/top/left/margin/padding`) — "never."
  Recomputes every row beneath each frame. `transform`/`opacity` only.
- **Optimistic writes** — mutate the local store immediately, queue to server
  async. The perceived speed is the sync engine as much as the curves.

### 1.3 Vercel (Geist) — honest system feedback
- **Status dot pulses while live, goes static when done.** Motion = "still
  happening"; stillness = "done."
- **Skeletons mirror final layout exactly** → zero layout shift; content fades in.
- **Spinner show-delay ~150–300ms + min-visible ~300–500ms** → fast responses
  never flash a spinner; slow ones never blink it away.
- **Never `transition: all`.** Name the properties. Coordinated elements
  (modal + overlay) share one duration + easing so they move as a unit.
- **Ellipsis labels** ("Saving…", "Generating…") signal in-flight state in copy.

### 1.4 The Browser Company (Arc/Dia) — feelings & springs
- **Spring physics, not durations** — velocity-aware, interruptible, redirectable
  mid-flight. Apple's fluid-interface guidance: springs "start incredibly
  quickly, then gently approach the target."
- **"Peek"** — a temporary overlay designed to make you feel "light, airy,
  effortless." A motion designed for an *emotion*.
- **Sound + trackpad haptics as state signals** (tab sleep pulse, color-drag
  haptic), never decoration.

### 1.5 Signature timing & easing cheat-sheet (the defaults to adopt)
| Interaction | Duration | Notes |
|---|---|---|
| Hot path (palette, nav, track select, play/pause) | **0ms** | Don't animate. |
| Hover highlight appear / fade-out | **0ms / 120–150ms** | Asymmetric. |
| Button press (`:active`, `scale .96`) | **100–160ms** | |
| Dropdown / popover | **~180ms** | "180ms beats 400ms." |
| Modal / peek enter | **200–300ms** | Under 300ms. |
| Any exit | **~200ms** | Exit faster than enter. |
| Spinner show-delay / min-visible | **150–300ms / 300–500ms** | Anti-flicker. |
| List stagger | **30–80ms** | |
| Ambient gradient loop | **8s+ / "infinite"** | Background only. |
| **Hard ceiling** | **< 300ms** for functional UI | |

| Purpose | Curve |
|---|---|
| UI enter/exit (the default) | `cubic-bezier(0.23, 1, 0.32, 1)` (strong ease-out) |
| On-screen element moving | `cubic-bezier(0.77, 0, 0.175, 1)` (ease-in-out) |
| iOS-like sheet/drawer | `cubic-bezier(0.32, 0.72, 0, 1)` |
| Playful overshoot (rare) | `cubic-bezier(0.34, 1.56, 0.64, 1)` |
| Shimmer / noise time | `linear` |
| **Never** | `ease-in` for UI; CSS built-in `ease-out` (too weak) |

**Ten hard rules (shared across all of them):**
1. Animate only `transform` + `opacity` (paint-only `background/border/fill` ok for hover tints).
2. Never `transition: all` — name properties.
3. Decision tree: entering/exiting → ease-out; moving on-screen → ease-in-out; seen 100×/day → don't animate.
4. Start scale from `0.95–0.96`, never `scale(0)`.
5. Origin-aware: popovers scale from their trigger; modals from center.
6. Coordinated elements share duration + easing.
7. `filter: blur(2px)` to mask imperfect crossfades; keep blur < 20px.
8. Optimistic-first; never spin on save.
9. Asymmetric timing: appear instant, dismiss ~150ms.
10. Interruptible + cancelable by input; honor `prefers-reduced-motion`.

---

## 2. Proposal — UX/UI touches for aria.fm

Organized by surface. Each is tagged with priority: **P0** (foundational),
**P1** (high-value), **P2** (delight/optional).

### 2.1 Foundations (P0)
- **Adopt `motion`** (the renamed framer-motion, `import from "motion/react"`).
  Replace `PageStack`'s hand-rolled machinery with `AnimatePresence` + springs.
  Deletes the double-rAF, the `onTransitionEnd` cleanup, the reduced-motion
  safety timer, and the manual `will-change` toggling. See §4.
- **One `<MotionConfig reducedMotion="user" transition={pageSpring}>`** at root.
- **A three-state `effects` setting: `full | reduced | off`.** `prefers-reduced-motion`
  and an in-app "reduce effects" toggle are *two* switches (motion vs GPU). Branch once.
- **Keep `scrollbar-gutter: stable`** on scroll containers (already load-bearing —
  it's what stops the durations/art reflow during transitions).

### 2.2 Navigation & page transitions (P0/P1)
- **Detail push/pop**: spring, `visualDuration: 0.22, bounce: 0.12`, x:24→0 + fade.
  Matches current `SHIFT` of 24px but interruptible.
- **Shared-element album-art morph (P1, phase 2):** grid thumbnail → detail hero
  via `layoutId`. The genuinely premium spatial-continuity moment. Fiddly with
  virtualization (see §4.3) — ship behind the effects flag, with graceful
  fade-fallback when the source thumb is recycled.
- **Hot-path stays instant:** command palette (cmdk), sidebar nav, tab switches —
  0ms. Do not animate.

### 2.3 Lists & rows (P0)
- **Row hover:** background tint, appear 0ms / fade-out 150ms (Linear asymmetry).
  Paint-only.
- **Like / queue / remove:** optimistic + instant; 150ms fade on removal.
- **Track-row select / play:** hot path, 0ms.
- **Stagger** only on first paint of a section (30–80ms), never on every scroll.

### 2.4 Loading & system feedback (P0/P1)
- **Skeletons mirror the real row layout** (already partially done) → fade to content.
- **Spinner discipline:** 150–300ms show-delay, 300–500ms min-visible. No flash
  on warm-cache loads.
- **Connection/sync state** → a Vercel-style status dot: pulses while
  connecting/reconnecting, static when ready. (Pairs with existing ConnectionBanner.)
- **"…" ellipsis labels** for in-flight actions.

### 2.5 Now-playing & transport (P0/P1)
- **Transport buttons:** `whileTap` scale 0.96, crisp spring (`visualDuration 0.14`).
- **Play/pause:** hot path, instant icon swap; reserve a *subtle* bloom pulse for
  track change only (P2).
- **Seek/scrub:** 1:1, no animation lag.
- **Ambient album-art gradient backdrop** behind the now-playing / detail views
  (see §3) — the headline "alive" feature.

### 2.6 Delight moments (P2 — reserved, high-craft)
- **Album finished / listening streak** → a restrained confetti/particle burst,
  Raycast-style. Never on the hot path.
- **"Peek" track preview** — Arc-style light overlay to preview a track/album
  without committing navigation. A signature motion designed for *lightness*.
- **AI/recommendation "thinking"** → text shimmer sweep, not a spinner.
- **Sound cues (opt-in)** for state changes — a soft tick on queue-add, off by default.

### 2.7 Texture & color craft (P1) — borrowed from the shader research
- **Tint the darks.** Never pure `#000`. aria's tokens are already `hsl(0 0% 0%)`;
  shift to a faint blue/purple undertone in the ambient layer. *The single best
  craft takeaway from stfnco's presets — tinted darks look expensive.*
- **Grain/dither everywhere there's a gradient.** Chromium dark UIs band badly;
  one line of interleaved-gradient-noise dither fixes it for free (§3.2).
- **Frosted panels** (`backdrop-filter`) for queue/now-playing — but **never over
  the animated shader** (continuous reblur = jank; §5). Bake the soft look into
  the shader instead.

---

## 3. Shader implementation guidelines

The ambient visual layer. **One fullscreen 2D layer, derived from album art.**
No scene graph needed.

### 3.1 The ambient album-art gradient (headline effect)
- **Effect:** a slow, organic, drifting color field sampled from the now-playing
  cover — the room "breathes" the album's palette.
- **Technique (the Stripe recipe, verified from their deminified shader):**
  subdivided plane; **3D simplex noise** at very low spatial frequency (~1e-4)
  and very low time speed (~5e-6); 3–4 color "wave layers," each gated by
  `smoothstep(floor, ceil, noise)` and blended with `pow(noise, 4.0)` so colors
  appear in *sparse soft pools*, not an even wash. Most work is per-vertex →
  near-free on GPU. Clamp the time delta so tab-backgrounding can't make it jump.
- **Craft rules (from stfnco's 10 presets + Stripe):**
  - Speed `≤ 0.3` — slow reads as premium; fast reads as screensaver.
  - Grain noise `0.03–0.05` over the gradient — texture + anti-banding.
  - Tint the darks; none of the "blacks" should be pure black.
  - Mask/bleed it behind content; don't fill a hard rectangle.
  - 3–4 colors max.
- **Color source:** `node-vibrant` v4 (`node-vibrant/browser` or `/worker`).
  Pull `DarkVibrant`/`Vibrant`/`Muted` for guaranteed-contrast stops. Extract
  **once per album**, cached by album ID, pre-warmed on grid-cell hover (also
  warms the hero image for the `layoutId` morph). Downscale art to ~64–128px
  before extraction.

### 3.2 Grain / dither (mandatory on every gradient)
Two distinct uses, both cheap:
1. **Anti-banding dither** (always on) — interleaved-gradient-noise, ±½ of one
   8-bit step. One line, no texture, free:
   ```glsl
   float ign(vec2 p){ return fract(52.9829189*fract(dot(p,vec2(0.06711056,0.00583715)))); }
   color += (1.0/255.0)*ign(gl_FragCoord.xy) - (0.5/255.0);
   ```
2. **Film grain** (aesthetic, low intensity ~0.05) — soft-light blend, attenuated
   by luminance, animated slowly. Pairs with album-art surfaces.

### 3.3 Audio reactivity (P2, opt-in)
- **Effect:** the ambient gradient subtly swells with the music.
- **Technique:** Web Audio `AnalyserNode` → `getByteFrequencyData` → reduce to
  2–3 bands (bass/mid/treble) → **smooth heavily** (`smoothingTimeConstant ≈ 0.8`,
  or lerp ~0.1/frame) → feed as a `uAudio` uniform into displacement/noise-time.
  Smoothing is what makes it *breathe* instead of *jitter* — the taste line.
- **Keep amplitude low** in the always-on backdrop. Spiky full-screen orbs go in
  an explicit opt-in "visualizer" mode only.
- **Two-layer motion model:** per-frame audio-driven shader for ambience +
  spring/`motion` tweens for discrete user actions. Audio never drives UI controls.

### 3.4 Album art that breathes (P2)
- Tiny vertex displacement + RGB-split + Fresnel rim on hover; bloom only on beats.
- Keep displacement near-zero at rest; let it bloom only on transients.

### 3.5 Reserved / avoid (portfolio flash, wrong for a daily app)
- Constantly-churning full-screen shader hero.
- Cursor distortion / magnetic custom cursors (fight a precise app cursor).
- Glitch / CRT / heavy-noise shaders (wrong mood for a calm player).
- Big inertial draggable panels (demo theater, not ergonomic transport).
- Heavy chromatic aberration / always-on bloom (the expensive, gaudy end).

---

## 4. Technical implementation notes

### 4.1 Motion library
- `bun add motion`; import from **`motion/react`** (v12.x). Use **`m` + `LazyMotion`**
  with `domMax` (needed for `layout`) and `strict` (throws if a full `motion.*`
  regresses the bundle). Base ~4.6kb + `domMax` ~25kb, async-loadable.
- Replace `usePrefersReducedMotion` with `useReducedMotion()` (equivalent) or keep
  the existing hook — both fine.

### 4.2 Replacing `PageStack`
```tsx
<AnimatePresence mode="popLayout" initial={false}>
  <m.div
    key={routeKey(frontRoute)}
    initial={{ opacity: 0, x: 24 }}
    animate={{ opacity: 1, x: 0 }}
    exit={{ opacity: 0, x: 24 }}
    transition={pageSpring}
    className="absolute inset-0"
  >
    {renderRoute(frontRoute)}
  </m.div>
</AnimatePresence>
```
- **Keep `HeroBackdropLayer` *outside* `AnimatePresence`** so it doesn't remount
  per route (preserves the "backdrop dead-still across detail↔detail" property).
- Parent container must be `position: relative` (popLayout sets exiting children
  absolute). Toggle `overflowY` via `onAnimationStart/Complete`, keep
  `scrollbar-gutter: stable`.
- Motion auto-manages `will-change` — drop the manual toggling.

### 4.3 Shared-element morph gotchas (virtualization)
- **Virtuoso recycles offscreen rows** → if the source thumb is gone, no "First"
  box → morph degrades to fade. Mitigate: generous `overscan`, mandatory
  `computeItemKey`, accept fallback.
- Put **`layoutScroll`** on scroll containers; don't put `layout` on virtualized
  cells (fights Virtuoso's absolute positioning — items "jump wildly"). Only the
  cross-page `layoutId` on the art.
- One owner of `transform` per element; don't mix manual `translate3d` with `layout`.

### 4.4 Spring configs (iOS feel — time-based form)
```ts
const pageSpring  = { type: "spring", visualDuration: 0.22, bounce: 0.12 };
const hoverSpring = { type: "spring", visualDuration: 0.18, bounce: 0.18 };
const pressSpring = { type: "spring", visualDuration: 0.14, bounce: 0.25 };
const modalSpring = { type: "spring", visualDuration: 0.30, bounce: 0.15 };
const morphSpring = { type: "spring", visualDuration: 0.35, bounce: 0.10 };
```
Low bounce (0.1–0.2) for nav/morphs; higher (0.25) for tactile button presses.

### 4.5 Shader library choice
- **Primary: OGL** (~8–10kb, no three.js) — single fullscreen *triangle* (not quad),
  one program, mutate uniforms via refs, mount **once**. Pattern in §4.6.
- **Fast path: `@paper-design/shaders-react` `<MeshGradient>`** (zero-dep WebGL,
  built-in grain) if its props suffice and you don't need custom audio reactivity.
  Pre-1.0 — **pin the version.**
- **Reject `@shadergradient/react` and react-three-fiber** for this 2D use —
  they drag full three.js (~150kb+) and a scene graph you don't need.
- **One WebGL context app-wide.** Chromium hard-limits ~16 live contexts and
  silently drops the oldest. Never mount/unmount a canvas per route.

### 4.6 Minimal OGL backdrop (reference)
```tsx
import { Renderer, Triangle, Program, Mesh } from "ogl";
// mount once; fullscreen triangle; uniforms = {uTime, uRes, uColorA/B/C, uAudio}
// dpr = Math.min(devicePixelRatio, 1.5); alpha:false; antialias:false
// loop: uTime = (now - t0)/1000; renderer.render({ scene: mesh })
// mutate uColor*/uAudio via refs on prop change — never recreate the renderer
// cleanup: cancelAnimationFrame + WEBGL_lose_context.loseContext()
```
(Full implementation in the research appendix / agent output for aria.fm-46x.)

---

## 5. Performance guardrails (Chromium / Electron / Wayland)

- **Animate only `transform` + `opacity`.** Motion's layout animations already do.
- **`backdrop-filter: blur()` is THE perf scar.** GPU-heavy, re-blurs every frame
  the backdrop changes. Keep radius < 20px, few/small elements, **never over the
  animated shader.** A WebGL gradient is often *cheaper* than animated CSS
  gradients + blur — bake the soft look into the shader.
- **Pause the shader rAF** on `document.hidden`, window blur/occlusion (Wayland can
  fully occlude), and on battery (Electron `powerMonitor` `on-battery`). Throttle
  to ~30fps when unfocused.
- **Cap DPR** to `Math.min(devicePixelRatio, 1.5)` — fractional Wayland scaling
  reports 2x+; invisible for a soft gradient, quarters the fragment work.
- **One rAF, one context.** Drive audio uniforms on the same loop.
- **`content-visibility: auto`** on non-virtualized heavy regions (Virtuoso handles
  the lists).
- **`effects: full | reduced | off`** branches everything: `off` idles the GPU
  (static CSS gradient), `reduced` snaps motion but may keep the static gradient.

---

## 6. Phased adoption (lowest risk → highest)

1. **P0 — Motion foundation.** `bun add motion`; `MotionConfig` at root; replace
   `PageStack` internals with `AnimatePresence` + springs; keep `HeroBackdropLayer`
   outside; wire the `effects` setting. *Net: deletes complexity, no new visuals.*
2. **P0 — Microinteraction pass.** Linear asymmetric hover, optimistic like/queue,
   spinner discipline, status dot, `whileTap` on transport. Adopt the timing/easing
   cheat-sheet as Tailwind/CSS tokens.
3. **P1 — Ambient shader backdrop.** `bun add ogl node-vibrant`; single-quad
   `ShaderBackdrop` fed by cached vibrant palette; visibility/blur/battery pausing;
   DPR cap; drop any `backdrop-filter` overlapping it; tint the darks; add dither.
4. **P1 — Shared-element album-art morph.** `layoutId` grid→hero with `layoutScroll`,
   generous overscan, fade-fallback. Behind the effects flag.
5. **P2 — Delight + audio.** Confetti on milestones, "Peek" preview, AI shimmer,
   audio-reactive `uAudio` uniform, opt-in sound cues.

---

## 7. Open questions for the team
- Do we want the ambient shader **always on behind the app**, or scoped to
  now-playing / detail views only? (Recommendation: detail + now-playing; library
  list stays flat black for scannability.)
- Is the album-art **morph** worth the virtualization complexity, or is a clean
  cross-fade enough? (Recommendation: ship cross-fade first, morph as opt-in.)
- Sound design — in scope for v1, or post-v0?
- Default `effects` value on first run (recommend `full`, with easy toggle).

---

## 8. Sources (high-confidence, verbatim where noted)
- **Linear timing tokens / sync engine:** performance.dev breakdown; "Scaling the
  Linear Sync Engine."
- **Emil Kowalski** (Linear web / ex-Vercel): Good vs Great Animations; 7 Practical
  Tips; Building a Toast (Sonner). Cubic-beziers + durations are verbatim.
- **Vercel Web Interface Guidelines** (github vercel-labs); Geist Status Dot /
  Spinner / Skeleton / Modal.
- **Stripe gradient:** Kevin Hufnagl writeup + deminified `gradient.js` (`minigl`)
  — actual shader source, default uniforms (amp 320, freqX 14e-5, `pow(noise,4)`,
  shadow_power 6, skewY -12°).
- **The Browser Company:** Lenny's Podcast "optimizing for feelings / Peek"; Apple
  fluid-interfaces spring guidance.
- **stfnco (Nick Stepuk)** X post "10 shader presets" — Framer shader params + craft
  rules (tint darks, mask, grain 0.02–0.2, slow speeds, seed).
- **Audio-reactive:** Codrops 3D Audio Visualizer (Jun 2025); Audio-based Image
  Distortion (2020); MDN AnalyserNode; Matt DesLauriers Audiograph.
- **Motion / shaders technical:** motion.dev docs (upgrade guide, LazyMotion, layout
  animations, transitions/visualDuration+bounce); ogl; @paper-design/shaders-react;
  node-vibrant v4. Versions: motion 12.40, ogl 1.0.11, node-vibrant 4.x.

*Two reference corrections from research:* midu.design and xtract are **Framer
no-code sites** (their "shaders" are Framer's built-in shader components — same
effects, reimplemented in GLSL/OGL here); **@stfnco is Nick Stepuk, a Framer
designer** (not a GLSL creative dev), but his preset params transfer directly.
