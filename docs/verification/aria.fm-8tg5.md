# aria.fm-8tg5 — the theme engine, driven in a running app

> **Note.** `scripts/verify-served-bundle.sh`, cited below, is retired with the web bundle it checked (aria.fm-i24e.4, aria.fm-i24e.12): the native UI is compiled into the binary.

The release proof for v0.8.0's theming work. It covers the children whose
claims are about *behaviour on screen* rather than about a pure function:
`aria.fm-dxxs` (preference + Appearance tab), `aria.fm-86ex` (runtime
switching), `aria.fm-gqjo` (the picker's tiles) and `aria.fm-homx` (the ten
built-ins, as the picker actually offers them).

`aria.fm-0lnu`, `aria.fm-l0cr` and `aria.fm-mr9y` are pure-function claims and
are proved by their unit tests; `aria.fm-3qjt` has its own record in
`docs/verification/aria.fm-3qjt.md`. They are not re-proved here.

## How it was checked

A production `aria-server` (frontend embedded, `-tags production`) driven from
Chromium via Playwright — a different process from the one that built it.

Settings were isolated so the run could not touch the real profile:

```
XDG_CONFIG_HOME=<scratch>/config XDG_CACHE_HOME=<scratch>/cache ./build/bin/aria-server
```

Preferences reported its own settings path as
`<scratch>/config/aria.fm/settings.json`, and `~/.config/aria.fm/settings.json`
was byte-identical before and after (`sha256 52c5a6a386d1f706…`, mtime
unchanged) — the control that says the isolation held.

### The served bundle, not the build log

The first run was against a **stale** bundle and said so:

```
FAIL  index-iVDRio07.js  served, but not in frontend/dist/assets
The running server is serving a bundle that is not the one on disk.
```

`bun run build` writes `frontend/dist`; the binary embeds `internal/webui/dist`.
Building the frontend and then the binary is *not* enough — the copy between
them is a third step, and skipping it served a pre-revert bundle that still
requested `/backdrop`. Every measurement below was taken after
`scripts/verify-served-bundle.sh` reported:

```
ok    index-BnBXdUSZ.js
ok    index-DMO3gqNJ.css
2 served asset(s) all present on disk — the served bundle is this build.
```

This is the repo's own warning arriving in practice: a build log is not
evidence the new bundle is being served.

## aria.fm-gqjo — the tiles are painted in their own colours

Eleven choices, eleven **distinct** rendered grounds, each matching its
catalog anchor. Measured as computed style on the rendered tile, not read back
out of the source:

| theme | tile ground | tile sidebar |
|---|---|---|
| aria.fm | `rgb(0, 0, 0)` | `rgb(15, 15, 15)` |
| Catppuccin Mocha | `rgb(30, 30, 46)` | `rgb(37, 38, 54)` |
| Tokyo Night | `rgb(26, 27, 38)` | `rgb(34, 35, 46)` |
| Nord | `rgb(46, 52, 64)` | `rgb(52, 58, 70)` |
| Dracula | `rgb(40, 42, 54)` | `rgb(47, 49, 61)` |
| Gruvbox Dark | `rgb(40, 40, 40)` | `rgb(47, 47, 47)` |
| Rosé Pine | `rgb(25, 23, 36)` | `rgb(34, 32, 45)` |
| Everforest | `rgb(45, 53, 59)` | `rgb(51, 59, 65)` |
| Kanagawa | `rgb(31, 31, 40)` | `rgb(38, 39, 48)` |
| Solarized Dark | `rgb(0, 43, 54)` | `rgb(7, 50, 61)` |
| One Dark | `rgb(40, 44, 52)` | `rgb(46, 51, 59)` |

`distinctGrounds: 11` of `11`. Nord's `rgb(46, 52, 64)` is `#2e3440`,
Solarized's `rgb(0, 43, 54)` is `#002b36` — each tile carries its own palette's
base, which is the whole claim.

## aria.fm-86ex — switching recolours the app, through a View Transition

`document.startViewTransition` was wrapped with a counter before the click, so
the transition is counted rather than assumed:

```
viewTransitionsStarted: 1
```

Tokens and paint, before and after clicking Nord:

```
                        before      after
  --color-background    #000        #2e3440
  --color-card          #0f0f0f     #343a46
  --color-border        #242424     #414754
  --color-muted-fg      #999        #bfc7d6
  --color-primary       #eb4763     #eb4763    ← held
  body (painted)        rgb(0,0,0)  rgb(46,52,64)
  sidebar (painted)     —           rgb(52,58,70)
```

`body` and the sidebar are **computed paint**, not custom-property values, so
this is the pixels changing rather than a variable being written somewhere no
rule reads. `--color-primary` staying `#eb4763` across the switch is the brand
constant holding, which is the behaviour `docs/theming.md` specifies.

## aria.fm-dxxs — the preference persists

After the switch, on disk:

```json
"ui": { "hotkey_hints": "hold", "theme": "builtin:nord" }
```

and after a full page reload, with no further interaction:

```
--color-background  #2e3440
--color-card        #343a46
body (painted)      rgb(46, 52, 64)
```

## aria.fm-homx — as the picker offers them

The Appearance tab lists all ten built-ins plus aria.fm's own, by name:
Catppuccin Mocha, Tokyo Night, Nord, Dracula, Gruvbox Dark, Rosé Pine,
Everforest, Kanagawa, Solarized Dark, One Dark.

`frontend/src/lib/theme/catalog.test.ts` is the durable half: it runs the
validator over every entry (`r.ok` true, no violations, no `derive()`
warnings), and asserts ten entries, unique slugs, dark-only, tier B, and
attribution on each.

## aria.fm-4rvg — the literal inventory is empty

The acceptance was "no colour literal in `src/` outside the allowlist":

```
bg-black/N, text-white, bg-white      0
hsl(...) outside globals.css tokens   0
#1db954 (allowlisted, Spotify green)  3
```

The four named items all read tokens now: the scrollbar thumb's hover step is
`--color-border-hover`, the focus ring is `--color-ring`, and the monogram is
`--color-mark` / `--color-mark-dot`, which `derive()` computes per theme.

The second half of that acceptance — "renders pixel-identical to main" — is
covered for the scrim/mark family by `docs/verification/aria.fm-3qjt.md`, which
compared 600 class selectors at device-byte precision. It was **not** re-run
for this release.

## Gates

`tsc --noEmit` clean · 229 unit tests in 18 files · `go test ./...` exit 0 ·
`scripts/check-frontend-contract.sh` ok · `scripts/check-theme-tokens.sh` ok
(28 tokens agree, credits fresh) · `scripts/check-coverage.sh` 17/17 at or
above floor.

## What this does not prove

- **Light mode.** Every built-in is dark; `aria.fm-4vgw` is untouched.
- **Electron.** The run was Chromium over HTTP. The shell is Chromium too, but
  that is an argument, not a measurement.
- **The crossfade's appearance.** That a View Transition *started* is counted
  here. Whether it looks right is a judgement nobody has recorded.
- **Real hardware other than this desktop.** Per the standing constraints,
  mobile rendering and macOS remain unproved by anything here.
