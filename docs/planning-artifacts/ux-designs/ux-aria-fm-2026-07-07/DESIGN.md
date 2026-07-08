---
name: aria.fm — Related Artists
status: final
updated: 2026-07-07
scope: One feature section ("Fans also like") added to the existing ArtistPage.
inherits: frontend/src/globals.css @theme tokens (the aria design system)
colors:
  background: hsl(0 0% 0%)          # --color-background
  foreground: hsl(0 0% 98%)         # --color-foreground
  muted: hsl(0 0% 9%)               # --color-muted (avatar placeholder bg)
  muted-foreground: hsl(0 0% 60%)   # --color-muted-foreground (Show all/less, subtitle if used)
  secondary: hsl(0 0% 9%)           # --color-secondary (card hover wash @ 40%)
  primary: hsl(350 80% 60%)         # --color-primary (not used in this section; navigate-only)
typography:
  section-heading: { size: 1.125rem, weight: 300, class: "text-lg font-light" }   # matches Popular/Albums h2
  card-name: { size: 0.8125rem, weight: 600, class: "text-[13px] font-semibold" }
  control: { size: 0.75rem, weight: 400, class: "text-xs" }                        # Show all/less
rounded:
  avatar: 9999px          # rounded-full — the semantic signal: person, not release
  card: 0.75rem           # rounded-md-ish hover target padding halo
  cover-reference: 0.375rem  # (album covers, for contrast — NOT used here)
spacing:
  section-gap: 2.5rem     # space-y-10 — the column rhythm this section joins
  grid-gap: 1rem          # gap-4 — identical to AlbumSection
  head-mb: 1rem           # mb-4 heading-to-grid
  avatar-mb: 0.75rem      # avatar-to-name
components:
  RelatedArtistCard: circular avatar + centered name, whole card navigates
  RelatedArtistsSection: heading row (title + Show all/less) over a wrapping grid
---

# Related Artists — Visual Design

## Brand & Style

aria.fm is a **dark, minimal, collector's** music app — a single centered content column
floating over the current artist's own photo (the shared `HeroBackdrop`). The mood is calm,
typographic, restrained; craft lives in spacing and hierarchy, not chrome. This section is a
**discovery trailhead** at the foot of the artist page: quiet by default, legible, unmistakably
"other people you might like." It mirrors the shipping `similar-artists-section` in the sibling
project **embeddable.music** (aria's palette is derived from it) so the two read as one family.

The governing rule inherited from `docs/motion-and-shaders.md`: **restraint on the hot path.**
This section sits on that path — it reacts, it never performs.

## Colors

Inherits the aria `@theme` tokens verbatim (`frontend/src/globals.css`). This section introduces
no new colors. Notable uses:

- Surface: `{colors.background}` (pure black); section content is plain foreground text.
- Avatar placeholder (no image / while loading): `{colors.muted}`.
- Card hover wash: `{colors.secondary}` at 40% opacity (`hover:bg-secondary/40`), matching `AlbumCard`.
- `Show all` / `Show less` control: `{colors.muted-foreground}` → `{colors.foreground}` on hover.
- **Primary (`{colors.primary}`) is deliberately absent** — there is no Play affordance here
  (navigate-only, see EXPERIENCE.md D5). The rose is reserved for playback intent elsewhere.

## Typography

- Section heading "Fans also like": `{typography.section-heading}` — same `text-lg font-light`
  as **Popular**, **Albums**, **Singles & EPs**. This section is a peer, weighted identically.
- Card name: `{typography.card-name}`, single line, `truncate`, centered; underlines on hover.
- `Show all` / `Show less`: `{typography.control}`.

## Layout & Spacing

- Joins the artist page's `space-y-10` column as the **last** section, after Compilations.
  Full page width (the `px-6` column), no rail, no divider.
- Grid: `grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5`, `{spacing.grid-gap}` — **identical
  to aria's `AlbumSection`** so the two sections share one rhythm. (Earlier `xl:grid-cols-6` was
  **removed** — a 6-wide grid split a 10-item set into a lopsided 6+4; see the row rule below.)
- **Every card carries `min-width: 0`.** Grid items default to `min-width: auto`, so a long
  un-truncated name expands its own column and enlarges only that avatar (the "Pianos Become the
  Teeth" bug). `min-width: 0` keeps all columns equal and lets names truncate — so **every circle is
  exactly the same size at every width.**
- **Complete rows only.** The section renders whole rows and never a ragged final row: visible count =
  `2 × columns` by default (4 / 6 / 8 / 10 across the breakpoints). This is a hard visual rule —
  balance must hold at any resolution.
- Heading row: title left, `Show all`/`Show less` right, `{spacing.head-mb}` to the grid
  (`flex items-center justify-between`).
- Card internals: avatar, then `{spacing.avatar-mb}`, then the name.

## Shapes

- **Avatar: perfect circle** (`{rounded.avatar}`, `aspect-square` + `rounded-full`, `object-cover`).
  This is the load-bearing visual decision — round distinguishes a *person/band* from the square
  album covers (`{rounded.cover-reference}`) directly above it. Never square these.
- Card hover target: soft `{rounded.card}` halo padding so the wash has rounded corners.

## Elevation & Depth

- Avatar rests on a soft drop shadow (`shadow-md`, ≈ `0 10px 24px rgba(0,0,0,.5)`).
- **Hover (the only motion here):** avatar shadow deepens (`→ shadow-xl`) and the card gains the
  `hover:bg-secondary/40` wash; the name underlines. **No translate, no lift, no scale** — decided
  2026-07-07; the raise read as fidgety and fought the calm. Nothing to gate behind
  `prefers-reduced-motion` because no transform is used.

## Components

### RelatedArtistCard
Circular avatar (`{rounded.avatar}`, `{colors.muted}` fallback, `loading="lazy"`) above a centered,
truncated `{typography.card-name}`. The **whole card is the click target** → the artist's page.
Hover: wash + shadow bump + name underline (see Elevation). No subtitle — the round avatar already
says "artist," so "Artist" text was dropped as redundant (2026-07-07).

### RelatedArtistsSection
Heading row ("Fans also like" + optional `Show all`/`Show less`) over the responsive circular grid.
Renders **exactly two complete rows** by default (`2 × columns` = 4/6/8/10); `Show all` adds whole
rows, `Show less` collapses. Never a ragged final row at any width. Skeleton and empty behavior in
EXPERIENCE.md.

## Do's and Don'ts

- **Do** keep avatars perfectly circular *and identical in size* — set `min-width:0` so no name can
  stretch its column.
- **Do** render complete rows only (`2 × columns` by default); never leave a ragged, half-empty row.
- **Do** match the album grid's column breakpoints and `gap-4` so the page reads as one rhythm.
- **Do** weight the heading exactly like Popular/Albums — this is a peer section, not a footnote.
- **Don't** add a Play FAB or use `{colors.primary}` here — navigate-only.
- **Don't** reintroduce a hover lift/scale, or a per-card subtitle.
- **Don't** turn this into a horizontal scroller — the wrapping grid is the house pattern.

> Both spines win over any mock on conflict. Visual reference mock:
> `.working/related-artists-mock.html` (+ `mock-render.png`). Behavioral contract: `EXPERIENCE.md`.
