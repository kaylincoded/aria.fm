# Theming

**Epics:** `aria.fm-8tg5` (theme engine) · `aria.fm-4vgw` (light mode)

aria.fm ships one hand-tuned palette today, compiled into the CSS as literals.
This describes the engine that replaces it: a catalog of themes, user-authored
themes, and — on Linux, opt-in — following the desktop's Omarchy theme.

The governing constraint is that none of it is allowed to make the app ugly.
Everything below follows from that.

## The pipeline

```
Provider ──► Palette ──► derive() ──► 23 tokens ──► :root custom properties
```

| Provider | Availability | Selected by |
|---|---|---|
| `aria` | always, default | ships hand-tuned |
| `builtin:<slug>` | always, all platforms | shipped catalog |
| `custom:<slug>` | always | user files |
| `omarchy` | Linux ∧ `colors.toml` present | never automatically |

One persisted field, self-describing:

```
ui.theme = "aria" | "builtin:tokyo-night" | "custom:my-thing" | "omarchy"
```

Default is `aria` on every platform. Omarchy opt-out is free because it is
opt-**in**: one row in a list that only appears when detected.

**The native palette is deliberately not a `derive()` output.** It is the
hand-tuned reference the contrast floors below were measured from. Routing it
through the engine would let the app's own identity drift with the engine.

## The brand is not themeable

**`--color-primary`, `--color-primary-hover`, `--color-primary-foreground` and
`--color-ring` are constants.** The rose `#eb4763` is aria.fm's identity, in the
same category as the Spotify green already on the allowlist. A theme owns the
ground, the surface ramp, text and borders. It does not get the accent.

This was tested, not assumed. Held fixed, the rose clears the 3:1 floor for
graphical elements on all ten catalog palettes — 3.33 to 5.61 against the page
ground, 3.05 to 5.12 against `card`, where the wordmark's `.fm` actually sits.
And `primary-foreground on primary` stays at 3.74 everywhere, for free, because
the rose never moves.

The alternative — hold the rose's hue and chroma, lift its lightness until it
matched aria.fm's original on-background ratio — is worse. **Six of the ten run
out of sRGB gamut doing it, and the clipping is silent**: Nord and Everforest
come back at chroma 0.141 against the 0.199 asked for, a 29% loss. Chasing a
contrast number produces a washed-out pink, which is the opposite of the goal.

A theme accent is still worth reading from the source, for an opt-in
**"use the theme's accent"** switch (`aria.fm-8tg5.1`), off by default. It is an
escape hatch for people who want full immersion in their desktop palette, not
the mechanism.

## Design principle: re-derive, do not substitute

aria.fm's palette is not a set of colours. It is a **structure** — a set of
contrast relationships to the ground. Take hue and chroma from the source's
background; keep the relationships.

Measured from the current design, which *is* the spec:

| token | OKLCH L | contrast vs background |
|---|---|---|
| `card` | 0.170 | 1.0979 |
| `muted` / `secondary` | 0.204 | 1.1708 |
| `secondary-press` | 0.221 | 1.2163 |
| `accent` | 0.238 | 1.2682 |
| `border` | 0.259 | 1.3478 |
| `muted-foreground` | 0.683 | 7.3709 |
| `foreground` | 0.985 | 20.10 |

Pair floors: `foreground` on `card` 18.31, `muted-foreground` on `card` 6.71,
`primary-foreground` on `primary` 3.74.

### Fit the ramp by ratio, never by lightness delta

The obvious rule — preserve aria.fm's OKLCH lightness deltas — is wrong, and
wrong in a way that only shows up off pure black. **Contrast is a ratio; a
delta is not.** aria.fm's background is the extreme case, so the same `ΔL`
lands much further away in contrast terms on any real theme ground:

| ground | `card` by ΔL | contrast | aria.fm's |
|---|---|---|---|
| `#000000` | `#0f0f0f` | 1.10 | 1.10 |
| `#1e1e2e` | `#49495b` | **1.87** | 1.10 |
| `#2d353b` | `#5a6369` | **2.03** | 1.10 |

Cards would read as distinctly lighter panels instead of aria.fm's
barely-there separation.

So each surface is **solved for**: find the lightness, carrying the ground's
own hue and chroma, whose contrast against that ground matches the measured
reference. Fed aria.fm's own palette the solver returns `#0f0f0f`, `#171717`,
`#1b1b1b`, `#1f1f1f`, `#242424`, `#999999` — every one exact. That
self-reproduction is the acceptance test for the solver, and for any rule added
later: **a rule that cannot regenerate the value a human already chose is not a
candidate.**

### Two floors that are not floors

- **`primary on background` (5.61) is not a floor.** It is an artifact of
  aria.fm's ground being pure black. Every real theme background is lighter, so
  the same accent necessarily contrasts less against it; demanding 5.61
  everywhere demands something no themed palette can give. Graphical elements
  need 3:1, and the fixed rose clears it everywhere.
- **Accent chroma clamping is gone.** It existed to stop a grey theme accent
  reading as dead. With the accent fixed there is nothing to clamp.

`primary-foreground` is still *chosen* rather than given — near-white or
near-black, whichever beats 3.74 — so the rule survives if the opt-in accent
switch is ever used.

### Polarity

Contrast ratios are polarity-free — a ratio does not care which side is lighter
— so every floor carries into light mode unchanged, and there is no
light-rejection branch in the validator. Ratio-fitting handles polarity on its
own: the solver searches only on the far side of the ground from the viewer, so
a light theme walks its surfaces *down* without any sign flip in the caller.

## Three fidelity tiers

Base16-shaped input is lossy. Catppuccin Mocha has `base`/`mantle`/`crust`/
`surface0..2` — a real surface ramp. Flatten that to background/foreground/
accent and synthesize the rest and you get "aria.fm tinted mauve", not
Catppuccin. So the schema takes whatever a source can give:

- **A — authored token set.** All 24 tokens by hand. Total control, for a
  custom theme whose author wants it. **The built-ins do not use this** — see
  below.
- **B — anchors plus derived ramp.** Background, foreground, accent, optional
  surfaces. The custom editor's default.
- **C — imported palette, fully derived.** Omarchy; a pasted base16 or
  terminal palette.

The validator runs over the **output** of all three, so a shipped built-in is
held to the same bar as something a user pasted in. A built-in that fails does
not ship — that is a CI gate over the catalog, not just over user input.

### The built-ins ship tier B, not tier A

Reversed on measurement (`aria.fm-homx`). The argument for tier A was that
Catppuccin's own `surface0..2` are real design and should not be synthesised.
Measured against Catppuccin's own base, that ramp is:

| | Catppuccin's own | aria.fm's |
|---|---|---|
| `card` | 1.305 | **1.098** |
| `secondary` | 1.798 | **1.171** |
| `border` | 2.457 | **1.348** |
| `border-hover` | 3.358 | **2.274** |

Catppuccin's surfaces are built for an editor, where panels are meant to read
as separate objects. aria.fm's are built to almost disappear. Shipping that
ramp does not give you Catppuccin — it gives you a differently-proportioned
aria.fm, and the proportions are aria.fm's design rather than the palette's to
set.

So a built-in supplies what is genuinely the theme's — its ground, its text,
and its accent (kept inert for the opt-in switch) — and `derive()` supplies the
relationships, which are aria.fm's.

One thing the measurement endorsed: Catppuccin's `subtext0` sits 7.367 from its
base, and aria.fm's `muted-foreground` target is 7.370936. Two designers
arrived at the same place independently.

## The blocker

`@theme inline` bakes literals into every utility and emits no `--color-*`
custom property at all. From a production build of `main`
(`frontend/dist/` is gitignored; `bun run build` reproduces it byte for byte):

```css
:root{--lightningcss-light: ;--lightningcss-dark:initial;color-scheme:dark}
.bg-card{background-color:#0f0f0f}
.bg-primary{background-color:#eb4763}
```

No runtime theming of any kind is possible until `inline` comes off. The
replacement is `@theme static`, not plain `@theme`: plain `@theme` indirects
through `var()` but tree-shakes, emitting only the tokens something already
references — 9 of 22 here — so a theme could not override the rest. `static`
emits them all. Landed in `aria.fm-m80n`, and everything depended on it.

The rest of the frontend is in good shape: 23 tokens and only 19 colour
literals in all of `src/`.

## What is not themed

- **`#eb4763`** — the brand rose, and with it `primary-hover`, `ring` and
  `primary-foreground`. See "The brand is not themeable" above.
- **`#1db954`** (×3: Toast, PreferencesModal, ContextMenu). Spotify brand
  green. Survives every theme unchanged.
- **The album-art palette** (node-vibrant) and **ShaderBackdrop**. Album colour
  is *content*, not chrome. Only the base it blends into and the scrim over it
  are themed.
- **The sign-in monogram's dot**, indirectly. It is derived from `primary`, so
  with `primary` fixed its chroma is always 0.199 and the proportional rule
  (`C = 0.130 × primary`, `ΔL = 0.204` from the ground, hue from `primary`)
  works on every palette. The chroma floor that an adaptive accent would have
  required is unnecessary — see `docs/verification/` and the artifacts linked
  from `aria.fm-3qjt`.

## Elevation is not a colour

Every other dark assumption is a value swap. Shadows are not.

```css
0 1px 12px hsl(0 0% 0% / 0.5), 0 4px 48px hsl(0 0% 0% / 0.55)
```

On a light surface that is not wrong-*coloured*, it is wrong-*shaped*: light
mode wants tighter blur and roughly 0.15 alpha. So elevation ships as
`--shadow-*` tokens carrying whole box-shadow values per mode, not as a shadow
colour. Authored in `aria.fm-3qjt`, before light mode needs it, because
retrofitting it is the expensive path.

Scrims are the same shape of problem, one degree milder: the 15 `bg-black/N`
overlays keep black in dark mode but need lower alpha in light, not a lighter
colour.

## The catalog

Ten themes, every licence verified against upstream, and every anchor read
from a named upstream file rather than recalled — `catalog.ts` records which
one for each.

| Theme | Upstream | SPDX |
|---|---|---|
| Catppuccin Mocha | `catppuccin/catppuccin` | MIT |
| Tokyo Night | `tokyo-night/tokyo-night-vscode-theme` | MIT |
| Nord | `nordtheme/nord` | MIT |
| Dracula | `dracula/dracula-theme` | MIT |
| Gruvbox Dark | `morhetz/gruvbox` | MIT/X11 ¹ |
| Rosé Pine | `rose-pine/neovim` | MIT |
| Everforest | `sainnhe/everforest` | MIT |
| Kanagawa | `rebelot/kanagawa.nvim` | MIT |
| Solarized Dark | `altercation/solarized` | MIT |
| One Dark | `atom/one-dark-syntax` | MIT |

Four traps, all found the hard way:

- **Monokai is out.** The classic palette is unencumbered, but the name carries
  the Monokai Pro trademark.
- **Tokyo Night moved orgs**, and the popular nvim port
  `folke/tokyonight.nvim` is **Apache-2.0**, not MIT. Source the palette from
  the VS Code repo.
- ¹ **Gruvbox** declares MIT/X11 in its README and ships no `LICENSE` file.
  `ellisonleao/gruvbox.nvim` is the same palette with a real MIT file if the
  declaration is not good enough.
- **Dracula** has a real MIT `LICENSE` and asserts no trademark; its README
  merely upsells Dracula PRO. Ship the free palette only, never a PRO variant.

Colour values are not copyrightable — these licences cover the theme *files*
and the *names*. aria.fm hand-authors its token sets rather than vendoring
anyone's files, so what is actually taken is a palette and a name. MIT notice
plus attribution in `docs/THEME-CREDITS.md` and Preferences ▸ About is the
clean posture, and it is ten short entries.

Seven have official light siblings under the same licence, which is the light
catalog: Catppuccin Latte, Solarized Light, Rosé Pine Dawn, Everforest Light,
One Light, Tokyo Night Day, Gruvbox Light. Nord, Dracula and Kanagawa have no
official light variant — do not invent one.

## Custom themes

One file per theme, not a blob inside `settings.json`:

```
<config>/aria.fm/themes/<slug>.json
```

Linux `~/.config/aria.fm/`, macOS `~/Library/Application Support/aria.fm/`, per
the existing dir contract in `internal/settings`.

Why files: import/export is then just the file, shareable in a gist with no
separate serializer; delete is `rm`; and a corrupt theme is one skipped theme
with a visible reason, rather than a `settings.json` that will not parse.

The editor never starts from a blank canvas — every new theme is a duplicate of
an existing one, including a snapshot of the live Omarchy palette. Anchor mode
(tier B) is the default; advanced mode exposes all 23. Preview is the real app,
applied to `documentElement` on change and reverted on cancel, not a swatch
grid. Validator failures render inline next to the control that caused them
("white on this accent is 2.1, needs 3.74") with the one-click fix.

## Switching

Do not animate the custom properties. `@property`-registered colour vars do
interpolate, but that repaints every element for the duration.

Use `document.startViewTransition()`: one composited crossfade, swap the 23
vars inside the callback. Electron is Chromium so it is available;
feature-detect for the browser client and fall back to an instant swap.

## Omarchy

Mechanics that matter, from reading `~/.local/share/omarchy/bin`:

- Single source of colour per theme: `colors.toml`. The active one is at
  `~/.local/state/omarchy/current/theme/colors.toml`, with the display name in
  a sibling `theme.name`.
- Canonical resolver: `omarchy-theme-color --file <path> --all`, tab-separated.
  It handles alias resolution, derived shades (`dark_bg`, `lighter_bg`,
  `muted`, `selection`) and the `mode` / `theme_type` key. Use it as the
  fallback for legacy themes that predate `colors.toml`.
- **The swap trap.** `omarchy-theme-set` applies a theme by
  `rm -rf current/theme; mv next-theme current/theme`, then writes
  `theme.name`. An inotify watch on `current/theme` goes stale the first time
  the user switches. **Watch the parent**, `~/.local/state/omarchy/current/`,
  which survives the swap. Debounce, hash the palette, emit only on change.
- **Free per-theme override, no upstream PR needed.** `omarchy-theme-set`
  copies an installed theme's files except `.lua` and terminal configs, so an
  `aria-fm.toml` in a theme directory is staged like any other colour file and
  can win over the derived mapping. Lets a theme author tune aria.fm
  specifically.

Detection is file presence **and** `runtime.GOOS == "linux"`. Every other
platform is untouched, and the watcher runs only while `omarchy` is selected.

Electron hardcodes `backgroundColor: '#000000'` — the pre-paint flash colour —
so on a light theme the window flashes black before first paint. It reads the
resolved background at window create and follows on change.

Served over `internal/webui` to another machine, the client gets the **host's**
Omarchy theme. That is correct, not a bug.

## Proof

Per the standing constraints, each gate is demonstrated failing before it is
allowed to pass.

| Gate | Refuses |
|---|---|
| `scripts/check-theme-tokens.sh` | a colour utility compiled to a literal (this is what catches `inline` being reinstated, which breaks every theme while the default still looks fine); a colour literal in `src/` outside the allowlist |
| `derive` / validator unit tests | a contrast pair below its measured floor, a non-monotonic ramp, out-of-clamp chroma |
| catalog CI gate | any shipped built-in failing the validator — invisible otherwise until someone selects it |
| `scripts/theme-contact-sheet.sh` | nothing; it *produces*. Playwright drives the real Electron app across every theme × the key screens into one contact sheet. Human review once, then the visual-regression baseline |

`internal/omarchy` needs a floor line in `scripts/coverage-floors.txt`,
reseeded from the container rather than a desktop.

The contact sheet is the only gate that answers "does it still look
beautiful", which is the whole point, and no unit test can.
