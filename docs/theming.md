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

## Design principle: re-derive, do not substitute

The naive mapping — `--color-primary: {{ accent }}` — is how this gets ugly.
Kanso's accent is `#8ba4b0`, a desaturated blue-grey. As the brand pill, the
seek fill and the focus ring, that reads as dead.

aria.fm's palette is not a set of colours. It is a **structure**: a flat OKLCH
lightness ramp plus one high-chroma accent. Take hue and chroma from the
source; keep the structure.

Measured from the current design, which *is* the spec:

| token | OKLCH L | C | contrast vs background |
|---|---|---|---|
| `background` | 0.000 | 0.00 | — |
| `card` | 0.170 | 0.00 | 1.10 |
| `muted` / `secondary` | 0.204 | 0.00 | 1.17 |
| `secondary-press` | 0.221 | 0.00 | 1.22 |
| `accent` | 0.238 | 0.00 | 1.27 |
| `border` | 0.259 | 0.00 | 1.35 |
| `muted-foreground` | 0.683 | 0.00 | 7.37 |
| `foreground` | 0.985 | 0.00 | 20.10 |
| `primary` | 0.638 | 0.199 | 5.61 |

Pair floors: `foreground` on `card` 18.31, `muted-foreground` on `card` 6.71,
`primary-foreground` on `primary` 3.74.

Three guardrails:

1. **Contrast floors are the measured values, not WCAG.** Note
   `primary-foreground on primary` is 3.74 — below AA. aria.fm's own design
   is below AA there, so AA is the wrong bar; the design is the bar.
   `primary-foreground` is therefore *chosen*, not given: near-white or
   near-black, whichever beats 3.74 against the resolved primary.
2. **Accent chroma is clamped** to roughly `[0.10, 0.22]`. A grey accent gets
   pushed up so the brand element still reads; a neon one gets pulled down.
3. **The surface ramp is relative, with headroom compression.** Source
   backgrounds are not black (Kanso is `#090E13`). Deltas apply from the
   source background, clamped so the top surface never collides with
   foreground.

### Polarity

Contrast ratios are polarity-free — a ratio does not care which side is
lighter — so every floor above carries into light mode unchanged. Only the
ramp direction flips:

```
dark:   L_i = L_bg + Δ_i · k
light:  L_i = L_bg − Δ_i · k
```

There is no light-rejection branch in the validator.

## Three fidelity tiers

Base16-shaped input is lossy. Catppuccin Mocha has `base`/`mantle`/`crust`/
`surface0..2` — a real surface ramp. Flatten that to background/foreground/
accent and synthesize the rest and you get "aria.fm tinted mauve", not
Catppuccin. So the schema takes whatever a source can give:

- **A — authored token set.** All 23 tokens by hand. **Every built-in ships
  this way.** Highest fidelity, and it is the default path, which is how the
  app stays beautiful.
- **B — anchors plus derived ramp.** Background, foreground, accent, optional
  surfaces. The custom editor's default.
- **C — imported palette, fully derived.** Omarchy; a pasted base16 or
  terminal palette.

The validator runs over the **output** of all three, so a shipped built-in is
held to the same bar as something a user pasted in. A built-in that fails does
not ship — that is a CI gate over the catalog, not just over user input.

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

- **`#1db954`** (×3: Toast, PreferencesModal, ContextMenu). Spotify brand
  green. Survives every theme unchanged.
- **The album-art palette** (node-vibrant) and **ShaderBackdrop**. Album colour
  is *content*, not chrome. Only the base it blends into and the scrim over it
  are themed.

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

Ten themes, every licence verified against upstream.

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
