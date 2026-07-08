---
name: aria.fm — Related Artists
status: final
updated: 2026-07-07
design_ref: ./DESIGN.md
scope: Behavior, states, and flow for the "Fans also like" section on ArtistPage.
reference_impl: embeddable.music-ref/embeddable.music/src/components/artist/similar-artists-section.tsx
---

# Related Artists — Experience

## Foundation

- **Form-factor:** desktop app (Electron/Chromium on Wayland/Hyprland), resizable window,
  primarily mouse + keyboard. React 19 + Tailwind v4; no motion library.
- **UI system:** the aria design system (`frontend/src/globals.css` `@theme` tokens). Visual
  identity lives in `{design_ref}`; this file owns behavior only.
- **Host surface:** `frontend/src/pages/ArtistPage.tsx`. This feature is a **new section appended
  last** in the existing `px-6 space-y-10` column, after Albums / Singles & EPs / Compilations.
- **Data:** no related-artists backend exists yet. The UX assumes an async `Artist[]` arrives
  (id, name, image) and is written to survive its absence. Source is an engineering decision
  (Open Question OQ1) — likely pathfinder GraphQL `queryArtistOverview.relatedArtists`, same
  live-session dependency as monthly listeners; fail-soft when no session.

## Information Architecture

Artist page section order becomes:

1. Header (name · monthly listeners · genres)
2. Popular (top tracks)
3. Albums
4. Singles & EPs
5. Compilations
6. **Fans also like  ← new**

Rationale: discovery is the **exit ramp** — the "where next?" beat lands after the visitor has
been through the catalog, matching embeddable.music (similar artists after discography) and the
user's own confirmed instinct (2026-07-07). It is a peer section, not a sub-view of Albums; it is
never a tab, rail, or toggle over another section's content.

## Voice and Tone

- Section title: **"Fans also like"** (verbatim from the house pattern; warmer and more honest
  than "Related Artists" — it's a listening affinity, not a claim of similarity).
- Progressive-disclosure control: **"Show all"** ⇄ **"Show less"** (matches the Popular tracks
  control's wording exactly).
- No per-card subtitle. "Artist" was considered and cut as redundant beside a circular avatar.
- Errors are **silent** in-page (see State Patterns) — no apology copy; the section simply isn't there.

## Component Patterns (behavioral)

### RelatedArtistsSection
- Fetches its artist list independently, **in parallel** with the page's other surfaces (top
  tracks, albums). Its success or failure is isolated — it never blocks or delays the header,
  Popular, or Albums (mirror the existing `Promise.all` + per-surface `.catch` posture in
  ArtistPage.tsx).
- **Complete rows only — never a ragged final row, at any window width.** Default view = **exactly
  two full rows** = `2 × columns` (4 / 6 / 8 / 10 at the 2/3/4/5-col breakpoints, which match the
  album grid). Each card carries `min-width:0` so a long name truncates instead of widening its
  column — every avatar is identical in size.
- `Show all` reveals additional **complete** rows (cap ~4 rows); `Show less` returns to two. The
  control appears only when the returned pool exceeds the collapsed count (i.e. at least one more full
  row exists at the current width) — so at wide widths where 10 already fills two rows, it's absent.
- Wording matches the Popular tracks control ("Show all" / "Show less").

### RelatedArtistCard
- Whole card is one click target. Click → navigate to that artist's page via the existing router
  (`nav.navigate({ kind: "artist", id })`), stashing an artist hint first (mirror how AlbumCard
  calls `hintAlbum` before nav) so the destination paints instantly from cache.
- On mouse-enter, MAY warm the target artist (as AlbumCard calls `warmAlbum`) so navigation is cold-free.
- **No hover Play FAB.** An artist has no single unambiguous play-context; navigate-only keeps the
  affordance honest (embeddable.music is navigate-only too).
- Avatar image is `loading="lazy"`; missing image falls back to the `{colors.muted}` circle
  (optionally a small muted glyph), never a broken-image icon.

## State Patterns

| State | Behavior |
|---|---|
| **Loading** | **Render nothing** (revised at build, 2026-07-07): the page's sibling sections (Popular, Albums) also render nothing while loading, and this section is fail-soft — it may legitimately never appear. A skeleton that then vanishes on empty/error would be the *real* layout shift. The section simply appears when data lands, at the bottom, shifting nothing above it. (Supersedes the earlier two-rows-of-skeleton spec, which was inherited from embeddable.music where the section always renders.) |
| **Loaded (>0)** | The grid as specified — complete rows only; `Show all`/`Show less` when an extra row exists. |
| **Empty (0 returned)** | **Section renders nothing** (`return null`). No heading, no empty-state card — an artist with no known neighbors simply has no such section. |
| **Error / no session** | Same as Empty — **fail-soft to `null`.** Unlike top-tracks/albums (which toast on error), a missing discovery section is not worth interrupting the user; swallow it silently. |
| **Expanded** | 9th–10th cards appear in-place; control flips to `Show less`; collapsing returns focus to the control. |

## Interaction Primitives

- **Hover:** card wash (`hover:bg-secondary/40`) + avatar shadow deepen + name underline. No
  transform (decided 2026-07-07). See `{design_ref}` Elevation & Depth.
- **Click / Enter:** navigate to the artist.
- **Keyboard:** each card is focusable and reachable in DOM order after the last Compilation;
  a visible focus ring (`{colors.ring}` = the rose) on the focused card; `Enter`/`Space` activates.
  `Show all`/`Show less` is a real `<button>` in the tab order.
- **Right-click (deferred, non-blocking):** may open the existing artist context menu
  (`buildArtistMenu`) for consistency with the artist header. Not required for v1.

## Accessibility Floor

- Cards are semantic links/buttons (not click-only `div`s) — focusable, `Enter`/`Space`-activatable,
  in reading order.
- Each avatar `img` has a meaningful `alt` = the artist name (not empty), so the name isn't the only
  cue for screen-reader users; the visible name may then be `aria-hidden` to avoid double-reading, or
  the img `alt=""` with the name as the accessible label — implementer's choice, but the card must
  announce the artist name exactly once.
- Focus ring must meet contrast against pure black — the rose `{colors.ring}` does.
- No motion depends on meaning; nothing to gate for `prefers-reduced-motion` (no transform remains).
- Text contrast: name at `{colors.foreground}` on black passes AA comfortably.

## Key Flows

### Flow — "One more before bed" (Kaylin, winding down)

Kaylin has been half-listening to The World Is a Beautiful Place for an hour, the room dark, the app
the only light. She's played the popular tracks, thumbed through the records, opened *Illusory Walls*
and come back. She's not done — she's in that specific late-night mood and wants *more of this exact
feeling*, but she doesn't have another band's name in her head.

1. She scrolls past Compilations, the end of the catalog.
2. **Climax:** the page doesn't just stop — a row of circular faces resolves under "Fans also like."
   Round, not square: instantly *people*, a little neighborhood of bands. Foxing. Tigers Jaw. Pianos
   Become the Teeth. The app read the room.
3. Her eye catches one she half-recognizes; the name underlines as she hovers, the avatar settling a
   touch deeper. She wants to see the rest — **Show all** — two more faces fill in.
4. She clicks Foxing. The page is already warm; the artist resolves without a flash, and she's off
   into the next hour without ever having typed a search.

The section did its one job: it turned the *end* of a visit into the *start* of the next one.

> Both spines win over any mock on conflict. Visual spec: `{design_ref}`.
> Open engineering question OQ1 (data source) is tracked in `.decision-log.md`.
