# Theming

**Epics:** `aria.fm-8tg5` (theme engine) · `aria.fm-4vgw` (light mode)

aria.fm's own palette is hand-tuned. This describes the engine around it: a
catalog of themes, user-authored themes, and — on Linux, opt-in — following
the desktop's Omarchy theme.

The governing constraint is that none of it is allowed to make the app ugly.
Everything below follows from that.

## Where it lives

The engine was designed and first built for the 0.8.x app's React frontend,
and came across with the native port (`aria.fm-i24e`). The design below is
unchanged; the code is Go. The engine is its own package, `internal/theme`,
which draws nothing; the window picks a theme and fades to it in
`cmd/aria.fm/` (aria.fm-supe.8.1):

| Piece | File |
|---|---|
| The tokens and the native palette | `internal/theme/theme.go` |
| Color math: OKLCH, WCAG contrast | `internal/theme/themecolor.go` |
| `derive()` | `internal/theme/themederive.go` |
| The theme document and its parser | `internal/theme/themedoc.go` |
| The validator | `internal/theme/themevalidate.go` |
| The catalog | `internal/theme/themecatalog.go` |
| The stored `ui.theme` reference and the picker's rows | `internal/window/themepref.go` |
| The cross-fade on a switch | `internal/window/themefade.go` |
| Omarchy | `internal/window/omarchy.go` |

Token names are written here as the design named them (`--color-primary`,
`card`); in Go they are fields of `theme.Tokens` (`Primary`, `Card`).
Where a section describes CSS, it says so: that part is the record of how the
design got here, not a description of the build.

## The pipeline

```
Provider ──► Palette ──► derive() ──► 23 tokens ──► the tokens struct (shell.k)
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

**aria.fm in light**, stored as `aria-light` and shown in the picker as "aria.fm"
with the LIGHT badge, is its counterpart in daylight
(`aria.fm-kw5t.7`): `theme.AriaLightTokens`. That one is derived, from a neutral
page a shade under white, because the light rules (cards over the page, the
frame under it) live in the engine. Its rose is the brand's hue one notch
deeper, the dark palette's own hover, since `#eb4763` is under 3:1 on a tinted
light surface.

### Color from the cover

Only those two wear it. A cover replaces the ground's hue, so over anyone
else's palette it erased the thing they had picked: Nord under a red cover was
a dark red window with Nord's text. Every other theme, the desktop's and custom
ones included, keeps all of its colors, and the switch in Preferences ▸
Appearance is disabled and says why. The stored choice is kept.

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

## The blocker (history: the 0.8.x app's CSS)

This was the obstacle in the CSS build, and why `aria.fm-m80n` existed. The
native app has no stylesheet: every surface reads the `tokens` struct, so
applying a theme is one assignment (`applyTheme`, `themepref.go`) and nothing
like it can recur.

`@theme inline` baked literals into every utility and emitted no `--color-*`
custom property at all. From a production build of the frontend at the time:

```css
:root{--lightningcss-light: ;--lightningcss-dark:initial;color-scheme:dark}
.bg-card{background-color:#0f0f0f}
.bg-primary{background-color:#eb4763}
```

No runtime theming of any kind was possible until `inline` came off. The
replacement was `@theme static`, not plain `@theme`: plain `@theme` indirects
through `var()` but tree-shakes, emitting only the tokens something already
references — 9 of 22 there — so a theme could not override the rest. `static`
emits them all. Landed in `aria.fm-m80n`, and everything depended on it.

## What is not themed

- **`#eb4763`** — the brand rose, and with it `primary-hover`, `ring` and
  `primary-foreground`. See "The brand is not themeable" above.
- **`#1db954`** (`tokens.success` in `theme.go`: toasts, Preferences, the
  context menu's checks). Spotify brand green. Survives every theme unchanged.
- **The album-art palette** (`vibrant.go`, the node-vibrant port) and the
  shader backdrop (`shader.go`). Album color is *content*, not chrome. Only
  the base it blends into and the scrim over it are themed.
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
mode wants tighter blur and roughly 0.15 alpha. The CSS build carried elevation
as `--shadow-*` tokens holding whole box-shadow values per mode
(`aria.fm-3qjt`). The native app has no such tokens: each surface writes its
shadow at the call, `Shadow(x, y, blur, spread, ui.RGBA(0, 0, 0, a))`, as the
TSX's Tailwind `shadow-*` class gave it, which is right for the one mode it
has. Light mode (`aria.fm-4vgw`) needs them gathered into per-mode values
first.

Scrims are the same shape of problem, one degree milder: they keep black in
dark mode but need lower alpha in light, not a lighter colour. They are
tokens already (`scrim`, `scrimArtwork` in `theme.go`).

## The catalog

Ten themes, every licence verified against upstream, and every anchor read
from a named upstream file rather than recalled — `themecatalog.go` records
which one for each, and `docs/THEME-CREDITS.md` is generated from it.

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
plus attribution in `docs/THEME-CREDITS.md` is the clean posture, and it is
seventeen short entries. The credits are part of the third-party notices the app
carries, which Preferences ▸ About opens.

Seven have official light siblings under the same licence, and they are the
light catalog (aria.fm-4nmh): Catppuccin Latte, Solarized Light, Rosé Pine
Dawn, Everforest Light, One Light, Tokyo Night Light (upstream's name; the
folke port's "Day" is Apache-2.0), Gruvbox Light. Each is read from its
upstream's own file, recorded in `docs/THEME-CREDITS.md`, and held to the same
validator. Nord, Dracula and Kanagawa have no official light variant — do not
invent one. The seven are held out of the picker (`Held`) until the built-ins
have been gone through (aria.fm-8tg5.3).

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

The editor is designed, not built: the document format, its parser and the
validator exist (`themedoc.go`, `themevalidate.go`) and nothing reads the
themes directory yet. The design: the editor never starts from a blank canvas
— every new theme is a duplicate of an existing one, including a snapshot of
the live Omarchy palette. Anchor mode (tier B) is the default; advanced mode
exposes all 23. Preview is the real app, applied on change and reverted on
cancel, not a swatch grid. Validator failures render inline next to the
control that caused them ("white on this accent is 2.1, needs 3.74") with the
one-click fix.

## Switching

A theme picked in Preferences cross-fades: `themefade.go` takes every color
token from the old theme's value to the new one's over 250ms on CSS's `ease`,
which for flat colors is the picture v0.8.2's
`document.startViewTransition()` gave (one composited crossfade of the old
page over the new). The apply at startup and reduced motion are instant.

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

The window is created with `BackgroundColor: windowGround(s)` (`window.go`):
the pre-paint color is the saved theme's ground, applied before the window
exists, so a light theme does not flash black before its first paint
(`aria.fm-4vgw.1`).

## Proof

Per the standing constraints, each gate is demonstrated failing before it is
allowed to pass.

All of these run in `go test ./cmd/aria.fm`:

| Gate | Refuses |
|---|---|
| `themederive_parity_test.go`, `themevalidate_parity_test.go` | a contrast pair below its measured floor, a non-monotonic ramp, a rule that no longer reproduces the native palette |
| `themecatalog_parity_test.go`, `TestCatalogValidates` | any shipped built-in failing the validator — invisible otherwise until someone selects it; a built-in without attribution |
| `themetokens_parity_test.go`, `themeapply_parity_test.go` | a brand token becoming themeable; a token of the vocabulary that no field receives; anything of the old theme left behind after a switch |
| `TestThemeCreditsAreCurrent` | `docs/THEME-CREDITS.md` differing from what the catalog generates |
| `TestOmarchyIsOfferedOnlyWhenDetected`, `TestParseOmarchyColors` | Omarchy offered where it was not found; a `colors.toml` read wrong |

Two gates of the 0.8.x app's CSS went with it: `scripts/check-theme-tokens.sh`
(a color utility compiled to a literal, a color literal outside the
allowlist; neither can happen without a stylesheet) and
`scripts/theme-contact-sheet.sh`, which drove the Electron app across every
theme × the key screens into one sheet. Its native counterpart is
`ARIA_SHOTS=<dir> go test ./cmd/aria.fm -run TestPreferencesScreenshots`,
which writes the Appearance tab with a theme applied; a sheet of every theme
× every screen has not been rebuilt.

A contact sheet is the only gate that answers "does it still look
beautiful", which is the whole point, and no unit test can.
