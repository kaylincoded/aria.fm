# aria.fm-m80n — theme tokens as CSS custom properties

**Change:** one line in `frontend/src/globals.css`, `@theme inline` → `@theme static`.

**Claim under test:** all palette tokens reach `:root`, every colour utility
indirects through `var()`, and the app renders identically to `main`.

Verification ran in Chromium 153.0.8010.12 driven by Playwright — a different
process from the one that produced the bundles, per standing constraint 3.

## Why `static` and not plain `@theme`

Three options were measured, not assumed:

| directive | utilities | tokens on `:root` |
|---|---|---|
| `inline` (before) | `background-color:#0f0f0f` | 9 of 22 |
| `@theme` | indirect | only those already referenced |
| `static` (landed) | `background-color:var(--color-card)` | **22 of 22** |

`inline` emits the 9 tokens that hand-written rules in `globals.css` happen to
reference via `var()`; the utilities never see them. Plain `@theme` fixes the
indirection but tree-shakes, so the 13 tokens no rule currently names would
still be absent and unthemeable. Only `static` emits the complete set.

## Proof 1 — the acceptance assertion, red-proved

`assert.sh` checks 22 named tokens are declared and that `.bg-card` indirects.
Run against three builds in sequence:

```
=== GREEN: @theme static ===
  PASS: all 22 palette tokens declared
  PASS: .bg-card indirects through var(--color-card)
exit=0

=== RED: reverted to @theme inline, rebuilt ===
  missing token: --color-card ... (13 total)
  FAIL: 13 token(s) not emitted
  FAIL: .bg-card compiled to a literal -> .bg-card{background-color:#0f0f0f}
exit=1

=== restored @theme static ===
  PASS: all 22 palette tokens declared
  PASS: .bg-card indirects through var(--color-card)
exit=0
```

The check has been seen failing, so it is known not to be a check that cannot
fail. `scripts/check-theme-tokens.sh` (`aria.fm-pjhc`) formalises it for CI.

## Proof 2 — 8-bit colour equality across every utility

618 class selectors extracted from both bundles, one element each, every colour
property normalised to device bytes through a canvas so `oklab()`,
`color-mix()` and `var()` all collapse to what the compositor would use.

```
classes compared:          618
8-bit colour differences:  0
```

This matters because the representation *did* change: opacity modifiers were
pre-computed under `inline` (`oklab(26.0325% 2.98023e-8 1.49012e-8/.4)`) and are
now a hex fallback plus a `color-mix()` under `@supports`. Equivalent to the
byte, and now correctly tracking the runtime token instead of a frozen value.

## Proof 3 — byte-identical paint, with a control

Swatch grid over a mid-grey ground, full-page screenshot, SHA-256 compared.

First attempt reported 45 differing pixels out of 1,080,000, max delta 47 —
too large for rounding. It was **not** the stylesheet. Rendering `before.css`
twice in separate browser launches produced two different hashes, so the
comparison was confounded by launch state. Interleaving in a single launch
isolated it:

```
page0  before.css   264782a2      <- outlier
page1  after.css    9dd0b46d
page2  before.css   9dd0b46d      <- same as page1, different stylesheet
```

The outlier is positional, not content-keyed: the first page in a launch
rasterises glyphs differently (cold font cache). Removing the glyphs removes
the variable entirely:

```
page0  before.css   810482fdbb2e8d03
page1  after.css    810482fdbb2e8d03
page2  before.css   810482fdbb2e8d03
page3  after.css    810482fdbb2e8d03
page4  before.css   810482fdbb2e8d03
```

Five pages, both stylesheets, one launch, one hash. Paint is identical.

Recorded because the naive reading of the first run — "45 pixels changed, the
refactor moved something" — was wrong, and the control is what showed it.

## Proof 4 — the payoff, in the real built app

`dist/` served over HTTP, loaded in Chromium, no aria-server behind it:

```json
{
  "before":        { "bg": "#000", "primary": "#eb4763" },
  "atRest":        "rgb(235, 71, 99)",
  "afterOverride": "rgb(0, 128, 255)",
  "bodyBg":        "rgb(0, 0, 0)"
}
```

`--color-primary` is live on `:root`, `.bg-primary` paints from it, and a
runtime `setProperty` repaints the utility. That is the capability the rest of
`aria.fm-8tg5` is built on, and it did not exist before this change.

## Gates

| | |
|---|---|
| `tsc --noEmit` | clean |
| `bun run test:unit` | 113 passed, 11 files |
| `go test ./...` | exit 0 |
| `scripts/check-frontend-contract.sh` | all checks ok |
| `bun run lint` | **fails, pre-existing** — `eslint` is in the `lint` script but absent from `devDependencies`, identically on `main`. Filed separately. |

## Cost

CSS bundle 52.81 → 60.08 kB raw, 10.36 → 10.97 kB gzipped: +0.61 kB over the
wire, for the indirection plus the 13 tokens that previously did not ship.

## Reproducing

Scripts are session scratch, not committed — they are short and specified
above. `scripts/check-theme-tokens.sh` (`aria.fm-pjhc`) is the durable form of
Proof 1; Proofs 2 and 3 become `scripts/theme-contact-sheet.sh`
(`aria.fm-qg5k`).
