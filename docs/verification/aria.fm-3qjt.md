# aria.fm-3qjt — scrim, elevation and mark tokens

**Claim under test:** every scrim, shadow and mark colour reads a token, and the
app renders identically to `main`.

Verified in Chromium 153 via Playwright, against production builds of both
sides — a different process from the one that produced them.

## The finding that shaped it

The 15 `bg-black/N` overlays are **two families, not one**, and collapsing them
to a single `--color-scrim` would break light mode badly:

| | uses | in light mode |
|---|---|---|
| `--color-scrim` — dims the app behind a dialog, over *our* surfaces | 9 | follows the theme: less, lighter |
| `--color-scrim-artwork` — darkens *album art* so a glyph stays legible | 6 | **stays dark** |

The artwork scrim sits over content whose colours aria.fm never controls. Flip
its polarity with the theme and every glyph over a bright cover becomes
unreadable. `--color-on-artwork` (3 uses, the `text-white` paired with it)
follows the same rule for the same reason: what is behind it is the scrim, not
the page.

`TrackRow` already drew this distinction and it was nearly flattened — it uses
`text-foreground` when there is no artwork and the on-artwork colour when there
is, gated on `trackNumber !== undefined`.

`--text-shadow-hero` is in the artwork family too: it sits over hero
photography, so it stays dark.

## The behavioural change

`.signin-mark` shadowed `--color-primary` in its own scope, and `Monogram`
filled the dot with `var(--color-primary)`.

That had to go. `--color-primary` is a brand constant now (see
`docs/theming.md`), and shadowing it here would *also* have re-tinted any
Tailwind colour utility inside the mark from the moment `aria.fm-m80n` made
those utilities read the token — a latent bug that did not exist while the
utilities compiled to literals.

`Monogram` now reads `var(--mono-dot, var(--color-primary))`, and `.signin-mark`
sets `--mono-dot`. Everywhere else the mark is drawn — the sidebar rail glyph —
falls through to the brand value.

Both mechanisms measured, old stylesheet against new:

```
                      BEFORE (main)     AFTER (3qjt)
  mark colour         19,19,19,255      19,19,19,255      #131313
  dot inside mark     33,18,20,255      33,18,20,255      #211214
  dot elsewhere       235,71,99,255     235,71,99,255     #eb4763
  hero text-shadow    rgba(0,0,0,0.5) 0px 1px 12px, rgba(0,0,0,0.55) 0px 4px 48px
                      — identical string on both sides
```

## Equivalence

600 class selectors compared, every colour property normalised to device bytes
through a canvas. **11 differences, all of them one half of a rename**, each
pair carrying identical bytes:

```
  .bg-black/50   0,0,0,128  ->  .bg-scrim-artwork/50   0,0,0,128
  .bg-black/60   0,0,0,153  ->  .bg-scrim/60           0,0,0,153
                            ->  .bg-scrim-artwork/60   0,0,0,153
  .bg-black/70   0,0,0,179  ->  .bg-scrim/70           0,0,0,179
  .bg-black/75   0,0,0,191  ->  .bg-scrim/75           0,0,0,191
  .text-white    255,255,255,255 -> .text-on-artwork   255,255,255,255
```

The scrollbar thumb's hover step moved from a literal to
`--color-border-hover`, which resolves to `#474747` — `hsl(0 0% 28%)`, the value
it had.

## What was NOT added

`--color-hairline` was in this issue's scope and **does not exist**. All 19
`border-t` / `border-b` utilities in `src/` use `border-border`; the two
"hairline" hits in `globals.css` are prose describing the seek bar, not a
colour. A token with no call site is speculation, so there isn't one.

Tailwind's own `shadow-*` scale (50 uses: `shadow`, `shadow-lg`, `shadow-xl`,
`shadow-2xl`) was also left alone. Those compile to baked literals at 10–25%
alpha, which is already light-mode-appropriate; it is aria.fm's own 0.5-alpha
shadows that are dark-only. Revisit in `aria.fm-feha`.

## Gates

`tsc --noEmit` clean · 113 unit tests · `go test ./...` exit 0 ·
`scripts/check-frontend-contract.sh` ok.

Bundle 60.08 → 60.55 kB raw, 10.97 → 11.08 kB gzipped.

`Toggle.tsx` still reads `bg-white` on this branch: that line belongs to
`aria.fm-4rvg`, which was unmerged when this branched from `main`.
