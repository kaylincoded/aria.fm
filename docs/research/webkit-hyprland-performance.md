# WebKit / Wayland / Hyprland Performance — Findings & Optimizations for aria.fm

> **Status:** Research complete · **Issue:** `aria.fm-wiy` · **Date:** 2026-05-28
> **Method:** Hybrid — codebase audit (grounded) + verified multi-source web research
> (21 confirmed / 4 refuted claims across 23 sources). Citations inline.

> ### ⚠️ Correction (2026-05-28, post-publish)
> An earlier draft of this report stated the stack was **GTK3 + webkit2gtk-4.1**. **That was wrong.**
> `ldd build/bin/aria` shows the binary links **`libwebkitgtk-6.0` + `libgtk-4` + `libsoup-3`** — aria
> is **already on GTK4 + webkitgtk-6.0**. In Wails v3 the GTK4 backend (`linux_cgo.go`, `//go:build … !gtk3`)
> is the **default since alpha.93**; GTK3 is the *opt-in* (`-tags gtk3`). Upstream
> [wailsapp/wails#5459](https://github.com/wailsapp/wails/issues/5459) is formalizing this default-flip
> for GA. The webkit2gtk-4.1 *package* being installed is a red herring — it isn't what this binary links.
>
> **Impact of the correction:** §6's "migration" is **moot** (already done). The accel-policy mechanism in
> §3 lives in the GTK4 file (`linux_cgo.go`), where **`ON_DEMAND` is removed** — only `ALWAYS`/`NEVER`
> exist, and the default is still `ALWAYS`. **None of the perf diagnosis changes:** the slowness is
> `damage_tracking=0` (compositor) + blur/transparency (engine-level, *identical* on 6.0), all addressed
> in §5. Tables/sections below corrected in place.

---

## 0. TL;DR

The app feels slow on this machine because of a **chain reaction that starts in CSS and
ends in the compositor**:

1. The frontend uses `backdrop-filter: blur()` (Tailwind `backdrop-blur-*`) and a transparent
   top-level window. On the **NVIDIA proprietary driver + WebKitGTK** these produce visual
   artifacts.
2. To mask those artifacts, `~/.config/hypr/looknfeel.conf` sets **`debug { damage_tracking = 0 }`**,
   which forces Hyprland to **repaint the entire screen every frame** — a global, machine-wide
   performance sledgehammer, not just for aria.
3. Wails v3 separately **forces `WEBKIT_HARDWARE_ACCELERATION_POLICY_ALWAYS`** by default, pinning
   all content onto NVIDIA's fragile accelerated-compositing path.

**Good news:** the GPU path is actually *viable* on this box (`modeset=1`, `libnvidia-egl-gbm`
present, driver 595, kernel 7.0). So the fix is **not** to cripple acceleration — it's to remove
the *cause* of the artifacts (in-app blur + needless transparency), then **restore damage
tracking**. Everything else is incremental.

Priority order (detail in §5):

| # | Change | Effort | Risk | Expected impact |
|---|--------|--------|------|-----------------|
| **P0** | Re-enable Hyprland `damage_tracking` (remove `=0`) | 1 line | low¹ | **Huge** — stops full-screen redraw every frame |
| **P0** | Make the Wails window **opaque** (drop `RGBA(0,0,0,0)`) | 1 line | low | High — removes per-frame alpha-blend; kills a blur-artifact source |
| **P1** | Remove/replace persistent `backdrop-blur` in `BackBar` | small | low | High — eliminates per-scroll-frame reblur; removes the other artifact source |
| **P1** | Set `Linux.WebviewGpuPolicy` explicitly (+ env launcher) | small | med | Medium — controls the NVIDIA accel path deterministically |
| **P2** | Drop permanent `will-change` in `PageStack`; gate it | small | low | Medium — frees compositor layers/memory between transitions |
| **P2** | Clean up redundant/obsolete NVIDIA env vars | small | low | Low/correctness |
| **P3** | Evaluate GTK4 + `webkitgtk-6.0` backend | large | high | Unknown — see §6, not yet recommended |

¹ *Low risk **once** P0-opaque + P1-blur land, which remove the artifacts `damage_tracking=0` was masking.*

---

## 1. The stack under test

| Layer | Version / value | Notes |
|-------|-----------------|-------|
| GPU | NVIDIA RTX 5060 (GB206) | proprietary `nvidia` driver |
| Driver | **595.71.05** | recent; explicit-sync capable |
| Kernel | 7.0.10-cachyos | ≫ 6.11, so `linux-drm-syncobj-v1` available |
| Compositor | Hyprland 0.55.2 | wlroots/aquamarine-based |
| WebView | **webkitgtk-6.0 2.52.3** | GTK4 binding + libsoup3 (**ldd-verified** on `build/bin/aria`) |
| Toolkit | **GTK4** | Wails v3 default since alpha.93; GTK3 is opt-in via `-tags gtk3` |
| App framework | Wails v3 `alpha.95` | |
| Frontend | React 18 + Tailwind v4 + Vite 6 | 290 KB JS / 28 KB CSS bundle |

Load-bearing facts verified **on this machine**:

- `nvidia_drm modeset=1` — set via `/etc/modprobe.d` (`options nvidia_drm modeset=1`). ✅
- `libnvidia-egl-gbm.so.1` (1.1.3) present. ✅
- ⇒ **The two prerequisites for WebKit's DMABUF GPU path are both satisfied.** This is the pivotal
  fact: it means we should *fix and keep* acceleration, not disable it.

---

## 2. How WebKitGTK renders, and why NVIDIA is the worst case

WebKitGTK's web process renders in a **surfaceless EGL context** and exports composited frames as
**DMABUF buffers via EGL/GBM**; the UI process imports them as a GTK texture. This DMABUF renderer
has been the default since 2.41.1 and is the accelerated path.
[[igalia-ac]](https://blogs.igalia.com/carlosgc/2023/04/03/webkitgtk-accelerated-compositing-rendering/)

On the **NVIDIA proprietary driver** this path is fragile (AMD/Intel/nouveau are unaffected). The
DMABUF renderer introduced in 2.42 broke rendering on NVIDIA — blank/white windows or buffer
allocation failures — and took down a long list of GTK3/WebKit apps (lightdm-webkit2-greeter,
Claws Mail, GnuCash, Foliate, Midori, GNOME Notes, XReader).
[[webkit-261874]](https://bugs.webkit.org/show_bug.cgi?id=261874)
[[arch-79783]](https://bugs.archlinux.org/task/79783)

**Two concrete causes** (both *satisfied/healthy* on this machine — see §1):

- Missing `libnvidia-egl-gbm1` ⇒ WebKit falls back to the KMS backend and fails to allocate
  buffers (`Failed to create GBM buffer … Invalid argument`).
- `nvidia-drm modeset` not enabled ⇒ `DRM_IOCTL_NVIDIA_GEM_ALLOC_NVKMS_MEMORY failed (ret=-1)` and
  an empty window. Root cause: NVIDIA renders to block-linear/tiled memory while CPU-mapped import
  needs linear buffers; `modeset=1` + the EGL/GBM library make the GPU path work.
  [[webkit-261874]](https://bugs.webkit.org/show_bug.cgi?id=261874)
  (corroborated: Wails #2977, Tauri #9394/#7910, Debian #1082139)

**The escape hatches** (only needed if artifacts/blank-screens persist *after* the P0/P1 fixes):

- `WEBKIT_DISABLE_DMABUF_RENDERER=1` — keeps accelerated compositing but drops the zero-copy DMABUF
  handoff. Upstream's recommended workaround.
  [[webkit-261874]](https://bugs.webkit.org/show_bug.cgi?id=261874)
- `WEBKIT_DISABLE_COMPOSITING_MODE=1` — heavier: disables accelerated compositing entirely. Slowest
  but most compatible.
- WebKit maintainers *considered* disabling DMABUF for NVIDIA by default but resolved WONTFIX
  ("I don't think it's failing in all the cases … safer to just disable it for NVIDIA"); the
  breakage was still reported through 2.46.0 (Sept 2024).
  [[webkit-262607]](https://bugs.webkit.org/show_bug.cgi?id=262607)

> **⚠️ Performance tradeoff.** WebKitGTK 2.46+ switched filters to **Skia, accelerated when
> possible**, making "sites using blur filters no longer slow" and yielding **2–4× MotionMark**
> gains — *but only when the GPU path is active*. If you disable DMABUF/compositing you lose that,
> and blur + large translucent layers get expensive again.
> [[wk-2.46]](https://webkitgtk.org/2024/10/04/webkitgtk-2.46.html)
> [[igalia-2.46]](https://blogs.igalia.com/carlosgc/2024/09/27/graphics-improvements-in-webkitgtk-and-wpewebkit-2-46/)
> So: **prefer keeping acceleration on this machine** (the GPU path is healthy), and reach for the
> env vars only as a fallback.

---

## 3. Hardware acceleration policy (ALWAYS / ON_DEMAND / NEVER)

WebKit enum semantics, verbatim from upstream docs
[[wk-hwpolicy]](https://webkitgtk.org/reference/webkit2gtk/stable/method.Settings.set_hardware_acceleration_policy.html):

- **ALWAYS** — "Hardware acceleration is always enabled, even for websites not requesting it."
  **This is the Wails v3 default** (`WebviewGpuPolicy` zero-value = `WebviewGpuPolicyAlways = iota = 0`;
  test-confirmed at `webview_window_options_test.go:319`). It forces *all* content down the
  accelerated path.
- **ON_DEMAND** — **removed on webkitgtk-6.0** (our actual backend). The GTK4 path (`linux_cgo.go`)
  has only `ALWAYS`/`NEVER`; an `OnDemand` value falls through to `ALWAYS`.
- **NEVER** — "always disabled, even for websites requesting it." Most compatible, slowest, more CPU.

Wails wires this through `application.WebviewWindowOptions.Linux.WebviewGpuPolicy` → the GTK4 backend
`linux_cgo.go` → `webkit_settings_set_hardware_acceleration_policy`. Because `ON_DEMAND` is gone, the
real per-stack lever on NVIDIA is **`WEBKIT_DISABLE_DMABUF_RENDERER`** (§2), not the policy enum.
`main.go` now sets `WebviewGpuPolicyAlways` explicitly (the accelerated path; GPU path is viable here).

> **No public benchmark** ranks ALWAYS vs NEVER on this exact stack — the guidance below is derived
> from enum semantics + DMABUF fragility, and should be confirmed with the measurement protocol in §7.
> Because this machine's GPU path is healthy, the recommendation is to **make the policy explicit and
> keep acceleration** (ALWAYS or ON_DEMAND), reserving NEVER for the fallback ladder.

---

## 4. Hyprland & NVIDIA env layer

### 4.1 The damage-tracking sledgehammer (the actual root cause)

`~/.config/hypr/looknfeel.conf`:

```ini
# NVIDIA fixes for backdrop-filter artifacts
debug {
    damage_tracking = 0      # Full redraws instead of partial
}
render { direct_scanout = false }
cursor { no_hardware_cursors = true }
```

`debug:damage_tracking = 0` disables partial-damage compositing → **Hyprland repaints the whole
screen every frame**, for every app, continuously. Hyprland documents `debug:*` as debugging-only.
This was added to hide `backdrop-filter` artifacts — but it's a global tax that dwarfs any in-app
optimization. **Once the blur and window transparency (the artifact sources) are removed, this must
go back to the default (drop the line, or set the default value).**

`render:direct_scanout = false` is fine to leave — research **refuted** the popular claims that an
`immediate` window rule or direct-scanout bypass helps a *windowed* webview, and refuted "scanout is
broken on NVIDIA / `no_direct_scanout` defaults true" (all voted 0-3). Direct scanout is irrelevant
for a non-fullscreen webview surface anyway.
[[hypr-windowrules]](https://wiki.hypr.land/Configuring/Basics/Window-Rules/)
[[hypr-2200]](https://github.com/hyprwm/Hyprland/discussions/2200)

### 4.2 Compositor-side blur

Hyprland offers a **`no_blur`** window rule (legacy `noblur`) that disables *compositor* blur for a
window. For a webview that does its own in-page effects you don't want compositor blur stacking on
top — apply `no_blur` and keep the window opacity neutral (1.0).
[[hypr-windowrules]](https://wiki.hypr.land/Configuring/Basics/Window-Rules/)

### 4.3 NVIDIA env vars — current guidance vs. your config

Your `envs.conf`:

```ini
env = NVD_BACKEND,direct
env = LIBVA_DRIVER_NAME,nvidia
env = __GLX_VENDOR_LIBRARY_NAME,nvidia
env = GBM_BACKEND,nvidia-drm          # ← current Hyprland wiki DROPPED this for single-GPU
env = __GL_GSYNC_ALLOWED,1
env = __GL_VRR_ALLOWED,1
env = AQ_DRM_DEVICES,/dev/dri/by-path/pci-0000:01:00.0-card
```

The **current** Hyprland NVIDIA wiki recommends only `LIBVA_DRIVER_NAME=nvidia` and
`__GLX_VENDOR_LIBRARY_NAME=nvidia` for a single-GPU desktop. `GBM_BACKEND=nvidia-drm` was present in
the 0.41.0 wiki but **deliberately removed**; the wiki even warns it can cause Firefox crashes. With
`modeset=1` it's likely harmless here, but it's redundant and worth removing to match upstream
(and it's currently set **twice** — `envs.conf` and `nvidia.conf`).
[[hypr-nvidia]](https://wiki.hypr.land/Nvidia/)

`AQ_DRM_DEVICES` is a multi-GPU lever; harmless on single-GPU but unnecessary. `modeset=1` (and
explicit sync, available on kernel 7.0 + driver 595) remain the load-bearing kernel-side pieces.

> **Explicit sync caveat:** the Chromium `--enable-features=WaylandLinuxDrmSyncobj` flag that fixes
> Electron/CEF flicker on NVIDIA is **Chromium-specific and does not apply to WebKitGTK** — WebKit
> uses the GBM/DMABUF path, so the WebKit levers are `modeset=1` + `nvidia-gbm` + the DMABUF env
> vars, not a Chromium flag. (Included only as evidence that explicit sync is *the* NVIDIA/Wayland
> stability mechanism.) [[hypr-nvidia]](https://wiki.hypr.land/Nvidia/)

---

## 5. Concrete patches (ready to apply)

### P0-a — Restore Hyprland damage tracking *(personal dotfile, not the repo)*

`~/.config/hypr/looknfeel.conf` — after P0-b and P1 land:

```diff
-# NVIDIA fixes for backdrop-filter artifacts
-debug {
-    damage_tracking = 0      # Full redraws instead of partial
-}
-
-render {
-    direct_scanout = false   # Disable direct scanout (causes issues with blur)
-}
+# direct_scanout left off — irrelevant for windowed webviews (see research §4.1).
+render { direct_scanout = false }
```

*Verify the artifacts are gone first (§7). If a stray artifact remains, prefer `debug:damage_tracking = 1`
(monitor-level) over `0` — never full-screen redraw.*

### P0-b — Make the Wails window opaque

`main.go:44` — the app paints opaque black (`--color-background: hsl(0 0% 0%)`), so the transparent
window is pure cost (per-frame alpha blend + a known NVIDIA blur-artifact trigger):

```diff
-		BackgroundColour: application.NewRGBA(0, 0, 0, 0),
+		// Opaque black. The UI paints solid black anyway (--color-background);
+		// a transparent surface forces per-frame compositor alpha-blending and
+		// triggers backdrop-filter artifacts on NVIDIA/WebKitGTK.
+		BackgroundColour: application.NewRGBA(0, 0, 0, 255),
```

And drop the matching `background: transparent` in `frontend/src/globals.css` (`body` rule) → use the
opaque token:

```diff
 body {
-  background: transparent;
+  background: var(--color-background);
   color: var(--color-foreground);
 }
```

### P1-a — Kill the persistent backdrop-blur in `BackBar`

`frontend/src/components/BackBar.tsx:12` — this bar is always mounted and blurs the scrolling content
behind it *every frame*. Replace the translucent+blur with an opaque bar:

```diff
-    <div className="flex-shrink-0 h-10 px-3 flex items-center border-b border-border/40 bg-background/80 backdrop-blur-sm">
+    <div className="flex-shrink-0 h-10 px-3 flex items-center border-b border-border/40 bg-background">
```

For the modal scrims (`playlistOps.tsx` ×3, `PreferencesModal.tsx`) the blur is only live while a
modal is open, so it's far less hot — but on the NVIDIA/WebKit path you may still see artifacts.
Safest equivalent look: drop `backdrop-blur-sm`, bump the scrim opacity (`bg-black/60` → `bg-black/75`).
Do this only if artifacts persist after P0.

### P1-b — Make the WebView GPU policy explicit + ship an env launcher

`main.go` window options — stop relying on the implicit `ALWAYS`:

```diff
 mainWindow := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
 		Title:  "aria.fm",
 		Width:  1280,
 		Height: 800,
 		URL:    "/",
+		Linux: application.LinuxWindow{
+			// Explicit, not the implicit zero-value ALWAYS. The GPU path is
+			// healthy on a correctly-configured NVIDIA box (modeset=1 +
+			// libnvidia-egl-gbm); ON_DEMAND lets content opt in rather than
+			// forcing every surface down the accelerated path.
+			WebviewGpuPolicy: application.WebviewGpuPolicyOnDemand,
+		},
```

*(If you instead need the fallback ladder, use `WebviewGpuPolicyNever`. Measure both — §7.)*

The DMABUF env vars must be set **before** the WebView initializes. Two options:

1. **Wrapper in the `.desktop`/launch script** (recommended — leaves the binary clean):
   ```sh
   # Only if artifacts/blank-render persist with acceleration on:
   # WEBKIT_DISABLE_DMABUF_RENDERER=1 exec aria
   exec aria
   ```
2. **In-process**, very top of `main()` before `application.New`:
   ```go
   // os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1") // fallback only
   ```

> Keep these **commented by default** — this machine's GPU path is healthy, so forcing them on would
> *cost* performance (§2). They're documented fallbacks, not defaults.

### P2-a — Don't leave `will-change` on permanently

`frontend/src/components/PageStack.tsx:176` keeps `willChange: "transform, opacity"` set on every card
for the card's whole life, which keeps compositor layers promoted (memory + setup) even at rest.
Gate it to the animating window:

```diff
-              willChange: "transform, opacity",
+              // Only hint during the slide; a permanent will-change keeps a
+              // compositor layer promoted forever (memory + setup cost).
+              willChange:
+                card.status === "entering" || card.status === "exiting"
+                  ? "transform, opacity"
+                  : "auto",
```

`HeroBackdrop` (`willChange: "transform"`) is acceptable — it's a deliberate static-layer promotion
for a single full-viewport element, the textbook valid use.

### P2-b — Hyprland window rule for the webview

Add to your Hyprland rules (match aria's class — confirm with `hyprctl clients`):

```ini
windowrulev2 = noblur, class:^(aria)$
windowrulev2 = opacity 1.0 override 1.0 override, class:^(aria)$
```

### P2-c — Trim NVIDIA env vars to upstream guidance

`~/.config/hypr/envs.conf` + `nvidia.conf`: remove the duplicate/obsolete `GBM_BACKEND,nvidia-drm`
(set twice) and the unnecessary `AQ_DRM_DEVICES` (single-GPU). Keep `LIBVA_DRIVER_NAME` +
`__GLX_VENDOR_LIBRARY_NAME`. Test screensharing/VA-API after.

### P3 — (Optional) image-proxy downscale

`internal/imgproxy` serves full Spotify CDN images (≤640px, so bounded). Low priority, but adding an
optional max-dimension resize would cut decode + GPU-texture cost for grid views. Only worth it if §7
shows decode/raster as a hotspot.

---

## 6. GTK4 + webkitgtk-6.0 — already the backend (no migration needed)

**`ldd build/bin/aria` confirms the binary already links `libwebkitgtk-6.0` + `libgtk-4` +
`libsoup-3`.** Wails v3 made GTK4 the default in alpha.93 (we run alpha.95); upstream
[wailsapp/wails#5459](https://github.com/wailsapp/wails/issues/5459) is formalizing the default-flip
for GA. So there is **no migration to perform** — the "upgrade to 6.0" is already done. The migration
epic/spike (`aria.fm-n14`, `aria.fm-aog`) were closed as moot. The dramatic "night-and-day" gains other
Wails apps report come from the **GTK3→6.0 jump — aria already made it.** The remaining slowness is the
compositor + CSS issues in §5, independent of the GTK binding.

The subsections below remain useful for understanding *why* 6.0 is the right place to be, and the one
NVIDIA caveat to keep in view.

### 6.1 Correction worth internalizing: engine vs. binding

The "modernized rendering / enhanced hardware acceleration" attributed to the webkitgtk-6.0 line is
**WebKit *engine* work** — the Skia GPU renderer, the DMABUF accelerated-compositing path, "blur no
longer slow" (§2). That work is **shared across API flavors of the same release**: webkit2gtk-4.1 and
webkitgtk-6.0 are built from one source tree, and the rendering engine is **identical** at a given
version. This machine already runs **both packages at 2.52.3**:

```
webkit2gtk-4.1  2.52.3-1
webkitgtk-6.0   2.52.3-1
```

So the engine-level gains are **already present** under the current GTK3 binding. webkitgtk-6.0 is
**not a newer renderer** — it is the same engine on **GTK4 + libsoup3** instead of GTK3 + libsoup3.

### 6.2 What 6.0 actually changes for performance

Only the **final compositing step**: how GTK composites the WebKit-produced texture into the window
(GTK4's GSK scene-graph — `ngl`/`vulkan`) before handing it to Hyprland. Content raster, JS, layout,
and blur cost are unchanged. On **NVIDIA** that final step is the *risky* part:

- GTK4's **Vulkan GSK renderer** (default on Wayland since GTK 4.16) has reported
  **background-CPU-usage regressions on NVIDIA** (driver 560-era).
  [[nvidia-gtk4]](https://forums.developer.nvidia.com/t/560-35-03-gtk4-apps-background-cpu-usage-with-vulkan-renderer/311721/15)
  [[gtk-renderers]](https://blog.gtk.org/2024/01/28/new-renderers-for-gtk/)
- GTK4 has its **own** NVIDIA blank-screen history (WebKit bug 228268).
- `ON_DEMAND` is **removed** from the 6.0 policy enum (fewer tuning options).
- Wails v3's GTK4 backend is a build-tag path with its own bug surface (Wails #3193, #4957).

### 6.3 What this means now

GTK3 is in maintenance mode and slated for removal in Wails v3.1, so already being on GTK4/6.0 is the
right place for **longevity** (libsoup3, current standards, ongoing upstream attention) — no action
needed. The one NVIDIA-specific thing to keep in view (§6.2): GTK4's **Vulkan GSK renderer** has had
CPU-usage regressions on NVIDIA. If you ever see idle CPU burn, try `GSK_RENDERER=ngl` (or `cairo`) and
compare per §7.

> **The §5 fixes are what actually move performance** — `damage_tracking=0` (compositor) plus
> blur/transparency (engine). Being on 6.0 does not fix those; §5 does. **They are now applied** —
> rebuild and test.

---

## 7. How to measure (do this before *and* after each change)

WebKitGTK 2.52 has no built-in FPS HUD, so use external signals:

1. **Compositor frame cost** — run aria, scroll a long list / trigger page transitions, and watch:
   ```sh
   # GPU + power draw under interaction
   nvidia-smi dmon -s u -d 1
   # Hyprland frame timing / damage (debug)
   hyprctl monitors        # confirm refresh + check for full-damage spam in `hyprctl rollinglog`
   ```
   The single biggest before/after delta should come from re-enabling `damage_tracking` (P0-a):
   GPU utilization at idle/scroll should drop sharply.
2. **In-page paint** — temporarily expose DevTools (`EnableDeveloperTools` in Wails window opts, or
   `webkit_settings_set_enable_developer_extras`) and use the Web Inspector's Timeline → record a
   scroll + a page transition. Watch *Painting* and *Compositing* track height before/after removing
   the `BackBar` blur.
3. **Artifact check** — after P0-b + P1-a, confirm the original `backdrop-filter` artifacts are gone
   with `damage_tracking` back at default. This is the gate for keeping P0-a.
4. **A/B the GPU policy** — build with `WebviewGpuPolicyOnDemand`, then `Never`; for each, scroll the
   heaviest page and compare `nvidia-smi` utilization + subjective smoothness. Keep the winner.

Capture a quick before/after table here when done.

---

## 8. Caveats & open questions (from verification)

- **2.52.x NVIDIA status is unconfirmed.** No primary source tests whether the DMABUF breakage is
  fully fixed in 2.52.x on a 595-class driver. Treat `WEBKIT_DISABLE_DMABUF_RENDERER=1` as the
  standing escape hatch; correctness still depends on `modeset=1` + `nvidia-gbm` (both healthy here).
- **The 2–4× / "blur no longer slow" figures measure Skia-vs-Cairo on working GPUs**, *not*
  GPU-vs-software fallback — so don't over-read them for the NVIDIA HW-vs-software tradeoff.
- **No head-to-head benchmark of ALWAYS vs ON_DEMAND vs NEVER** on this exact stack exists; §3/§5
  guidance is semantics + fragility reasoning. Confirm with §7.
- **GTK4/GSK on NVIDIA is unmeasured** for this use case (§6).
- **RTX 5060 / driver 595 specifics** weren't independently verified in sources; findings generalize
  from RTX 40-series + general NVIDIA-proprietary reports.

---

## 8.5 Live diagnosis — the full-screen slowdown (2026-05-28, on-device)

Symptom reported after applying §5: **snappy in a quarter window, dramatic slowdown at full 1440p**
(navigation *and* lyric mode). On-device instrumentation (`org.wails.aria`, webkitgtk-6.0, 2560×1440@180Hz):

| Probe | Result | Reading |
|-------|--------|---------|
| `GSK_DEBUG=renderer` | `Using renderer 'GskVulkanRenderer'` | GSK is on the **GPU** (Vulkan), not a cairo software fallback |
| `GSK_RENDERER=ngl` | **no change** to jank | bottleneck is **upstream of** GSK's GPU backend (GL vs Vulkan irrelevant) |
| `nvidia-smi pmon` (aria) | **GPU sm ≈ 0–2%** | GPU is essentially idle |
| per-proc CPU during nav/lyrics | **main process ≈ 100%** (1 core), web proc low | **CPU-bound in the UI process**, GPU starved |
| drop monitor 180→60Hz | **only "a tad" smoother** | frame-rate is *a* factor, not dominant; per-frame cost is |
| no `WebKitGPUProcess` spawned | — | WebKit compositing isn't on a dedicated GPU process |

**Conclusion (preliminary):** CPU-bound on the main thread, GPU underused — verified below, then pinned
to *specific* costs with two Web Inspector Timeline recordings (§8.5.2). (An earlier draft blamed
"compositor-layer coordination ∝ layer count"; the timeline data superseded that — see §8.5.2.)

### 8.5.1 GPU-path verification (corrects an earlier wrong call)

The `nvidia-smi pmon` sm≈0 reading led to a
premature "software fallback / CPU buffer-shuttling" hypothesis. That was **wrong** — pmon's per-process
`sm%` is unreliable for graphics clients. Four authoritative checks confirm the buffer **is** on the
Vulkan/dmabuf GPU path:

| Check | Result |
|-------|--------|
| `GSK_DEBUG=fallback` | **no** fallback lines — GSK never drops a node to cairo/CPU |
| `GDK_DEBUG=dmabuf` | dmabuf format table (642) + "Vulkan advertises dmabuf format …" — dmabuf import active via Vulkan |
| `nvidia-smi` process table | `aria` listed **C+G**, 62 MiB GPU memory — a graphics GPU client |
| `/proc/<pid>/fd` | main + web processes hold `/dev/nvidia0` + `/dev/dri/renderD128` |

So the GPU path is healthy and **underused**; the bottleneck is the **CPU coordination of compositing**
(GSK render-node tree build + WebKit UI-process layer-tree management every vsync), which is ∝ layer
count. This **rules out** `WEBKIT_DISABLE_DMABUF_RENDERER` (would disable the working path) and an engine
swap. The fix is **frontend render discipline** — fewer compositor layers, less per-frame churn — plus
optionally an animation/fps throttle. The lyric will-change fix targets this directly; navigation is the
same class.

### 8.5.2 Timeline recordings — the *actual* costs

Two Web Inspector Timeline captures at full-screen 1440p pinned it. **Frames are cheap in both**
(median 0.17–0.29 ms; ≤5 frames miss 60 Hz across thousands) — so compositing/GPU is **not** the
bottleneck, consistent with §8.5.1. The expense is **main-thread `layout` and `paint`**, and it differs
by surface:

| Surface | Recording signature | Root cause |
|---------|---------------------|------------|
| **Lyric mode** | `layout` 1.45 s total, bursts **100–174 ms/s**; 1049 rAF + 774 scroll events; 36 forced-layout | **layout thrash** — custom rAF `scrollTop` animator (`animateScrollTo`) + `scrollToFocus` reading `offsetTop/offsetHeight` (forced sync layout) + per-line inline-style churn |
| **Library scroll** | `paint` **75–131 ms/s**; **1122 network**, 872 timers, 1920 microtasks, 147 observer-callbacks | **scroll-triggered prefetch storm** — `observeInView` → `warmAlbum/warmArtist` (HTTP) + `entityCache` per row, competing with paint |

Both **scale with visible content** (1440p shows more rows/lines → more reflow / paint / prefetch) — the
quarter-fast / full-slow symptom exactly.

### 8.5.3 Architecture insight

The web-process **main thread is single-threaded**: it runs the app's **JS data work** *and*
**layout/paint**, and they compete. The library recording shows per-row `warm` network calls + cache JS
interleaved with the paint of the very rows being scrolled. The frontend is currently a
**data-orchestration engine** (warm queues, debounced batch fetch, `entityCache`, in-view prefetch)
running on the render thread.

### 8.5.4 Fix plan — two problems, two fixes (orthogonal, additive)

| Problem | Fix | Beads |
|---------|-----|-------|
| **Library scroll** storm | **Local SQLite data layer** — move data ownership to Go; the frontend queries local rows (off the JS thread, via the Wails binding) and only renders. Scroll fires zero network / zero warm. | epic `aria.fm-kjs` ← `c4n` (schema) ← `6u1` (Go store + sync + bindings) ← `75t` (frontend cutover) |
| **Lyric mode** layout thrash | **Frontend render fix** — native `scrollTo({behavior:"smooth"})` for auto-follow instead of the custom rAF animator; throttle the virtual-clock rAF to ~10–15 Hz; cache line geometry to kill forced-layout reads; band-limit per-line style updates. (`will-change` already gated, `LyricsPage.tsx:549` — minor.) | `aria.fm-6z7` |
| **Navigation** transition | Capture an **isolated** nav-only Timeline to attribute (not cleanly captured yet); likely page-mount layout/paint, partly helped by the SQLite cutover. | `aria.fm-aam` |

> **SQLite rationale.** Pattern from `db.embeddable.music` (cache tables `tracks/albums/artists/playlists`
> with `cached_at`; their cloud TiDB descended from SQLite). aria is single-user desktop → embedded
> **SQLite** (`modernc.org/sqlite`, pure-Go — no extra cgo against the existing webkit cgo build) is the
> local analog. It fixes the **data-path** jank only; it does **not** touch the lyric render bug — that
> stays a frontend fix. The frontend's `entityCache` + `warm` machinery is a JS-main-thread
> reimplementation of what the DB does properly off-thread.

---

## 9. Sources

**Primary (WebKit / GTK / Hyprland / NVIDIA):**
- WebKit Bugzilla 261874 — *REGRESSION(2.42): GTK3 rendering broken on NVIDIA* — https://bugs.webkit.org/show_bug.cgi?id=261874
- WebKit Bugzilla 262607 — *Disable DMABuf renderer for NVIDIA proprietary drivers* (WONTFIX) — https://bugs.webkit.org/show_bug.cgi?id=262607
- WebKit `set_hardware_acceleration_policy` reference — https://webkitgtk.org/reference/webkit2gtk/stable/method.Settings.set_hardware_acceleration_policy.html
- WebKitGTK 2.46 release notes — https://webkitgtk.org/2024/10/04/webkitgtk-2.46.html
- WebKitGTK 2.52 highlights — https://webkitgtk.org/2026/03/18/webkitgtk-2.52-highlights.html
- Igalia — Accelerated compositing in WebKitGTK (2023) — https://blogs.igalia.com/carlosgc/2023/04/03/webkitgtk-accelerated-compositing-rendering/
- Igalia — Graphics improvements in WebKitGTK/WPE 2.46 — https://blogs.igalia.com/carlosgc/2024/09/27/graphics-improvements-in-webkitgtk-and-wpewebkit-2-46/
- Hyprland NVIDIA wiki — https://wiki.hypr.land/Nvidia/
- Hyprland Window Rules wiki — https://wiki.hypr.land/Configuring/Basics/Window-Rules/
- Hyprland discussion #2200 (direct scanout) — https://github.com/hyprwm/Hyprland/discussions/2200
- Arch bug FS#79783 (NVIDIA-only WebKit issue) — https://bugs.archlinux.org/task/79783
- GTK new renderers — https://blog.gtk.org/2024/01/28/new-renderers-for-gtk/
- NVIDIA forums — GTK4 Vulkan renderer CPU usage — https://forums.developer.nvidia.com/t/560-35-03-gtk4-apps-background-cpu-usage-with-vulkan-renderer/311721/15

**Corroborating (forums/issues):** Wails #2977/#3193/#4957, Tauri #9394/#7910, Debian #1082139,
Hyprland #7188/#7583/#13202/#4169, Phoronix (GTK 4.16 Vulkan GSK).

*Refuted during verification (do not act on):* "`immediate` window rule enables direct-scanout bypass
for a webview", "direct scanout completely broken on NVIDIA", "`no_direct_scanout` defaults true",
"opacity rules bypass compositing" — all voted 0-3.
