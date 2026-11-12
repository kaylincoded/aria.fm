---
name: aria.fm — External Live Queues
description: The voice-channel layer of the aria.fm Queue panel and now-playing bar. It is built from the existing aria.fm design system. The only branded surface is the provider card, and the provider's brand lives only inside its art and wordmark assets.
status: final
updated: 2026-10-10
scope: Voice channel tab in the Queue panel, the provider card (every non-connected state), Play in voice channel, row menus and reorder, track-list drag, Mirrored Playback + output switch, Match Candidates picker, toasts.
inherits: frontend/src/globals.css @theme tokens (the aria.fm design system)
sources:
  - ../../prds/prd-aria.fm-2026-10-09/prd.md
  - ../../prds/prd-aria.fm-2026-10-09/addendum.md
  - ../../prds/prd-aria.fm-2026-10-09/.decision-log.md
  - ./.decision-log.md
  - ./review-rubric.md
  - ./review-accessibility.md
  - ./mockups/live-queue-ux.html
  - ./imports/voice-channel-mockups-v20.html
colors:
  # Verbatim from globals.css @theme static (HSL source in comments), plus three feature tokens (marked NEW).
  # Alpha convention: "X @ n%" = color-mix(in srgb, X n%, transparent), composited over the element's own ground.
  # Contrast ratios are WCAG 2.x relative luminance, computed from these hex values.
  background: '#000000'          # hsl(0 0% 0%)
  foreground: '#FAFAFA'          # hsl(0 0% 98%); 18.4:1 on card
  card: '#0F0F0F'                # hsl(0 0% 6%): Queue panel, bar, toasts, dialog
  popover: '#0F0F0F'             # hsl(0 0% 6%): context menu
  muted: '#171717'               # hsl(0 0% 9%)
  muted-foreground: '#999999'    # hsl(0 0% 60%); 6.7:1 on card
  secondary: '#171717'           # hsl(0 0% 9%): count badge, row hover wash @40%
  accent: '#1F1F1F'              # hsl(0 0% 12%): selected switch segment, tooltips, × hover
  border: '#242424'              # hsl(0 0% 14%)
  primary: '#EB4763'             # hsl(350 80% 60%): the rose. Live and playback intent; 5.1:1 on card. Never under white text (3.7:1)
  primary-foreground: '#FFFFFF'
  primary-strong: '#CA213D'      # NEW (U41) hsl(350 72% 46%): rose fill under white text. #FFFFFF on it = 5.53:1 (AA, 4.5:1)
  primary-strong-hover: '#B81E38' # NEW hsl(350 72% 42%): hover of the above. #FFFFFF on it = 6.40:1
  primary-on-tint: '#F994A5'     # NEW hsl(350 90% 78%): rose text on a rose tint. On primary @15% over card = 7.7:1 (primary itself: 4.4:1, fails)
  ring: '#EB4763'                # focus ring. 5.1:1 on card, 4.4:1 on accent, 5.3:1 on the provider card body (non-text, needs 3:1)
  warning: '#F6A823'             # hsl(38 92% 55%): recoverable trouble; 9.6:1 on card
  destructive: '#D92626'         # hsl(0 70% 50%): glyphs and borders only. 3.9:1 on card, never text
  scrim: '#000000'               # dialog backdrop @75%
  # Provider data, NOT aria.fm tokens (PRD FR-20, addendum A6.2): identity mark (monochrome SVG in currentColor),
  # wordmark SVG, card art. No provider accent color exists anywhere in aria.fm (U38).
typography:
  # Creato Display app-wide (--font-sans). Mono = the house readout stack.
  tab-label: { fontSize: 0.75rem, fontWeight: 400, class: "text-xs" }
  section-label: { fontSize: 0.625rem, letterSpacing: 0.1em, class: "text-[10px] uppercase tracking-widest text-muted-foreground/80" }
  row-title: { fontSize: 0.875rem, class: "text-sm" }
  row-meta: { fontSize: 0.75rem, class: "text-xs text-muted-foreground" }
  chip: { fontSize: 0.625rem, class: "text-[10px]" }
  readout: { fontFamily: "font-mono", fontSize: 0.625rem, class: "font-mono text-[10px] tabular-nums" }
  menu-reason: { fontSize: 0.6875rem, lineHeight: 1.35, class: "text-[11px] leading-snug" }
  dialog-title: { fontSize: 0.875rem, fontWeight: 500, class: "text-sm font-medium" }
  empty-title: { fontSize: 0.875rem, class: "text-sm text-foreground/80" }
  empty-hint: { fontSize: 0.75rem, lineHeight: 1.6, class: "text-xs text-muted-foreground leading-relaxed" }
  toast: { fontSize: 0.75rem, class: "text-xs" }
  button: { fontSize: 0.75rem, fontWeight: 500 }
  card-eyebrow: { fontSize: 0.625rem, fontWeight: 600, letterSpacing: 0.16em, textTransform: uppercase }
  card-headline: { fontSize: 1.375rem, fontWeight: 300, letterSpacing: -0.02em, lineHeight: 1.1 }
  card-lede: { fontSize: 0.78125rem, lineHeight: 1.55 }
  card-body: { fontSize: 0.75rem, lineHeight: 1.5 }
  card-helper: { fontSize: 0.71875rem, lineHeight: 1.45 }
rounded:
  sm: 0.5rem        # --radius-sm: artwork, server icon tile
  md: 0.75rem       # --radius-md: context menu, toasts, candidate rows
  lg: 1rem          # --radius-lg: Match Candidates dialog, provider card
  item: 6px         # ContextMenu item literal; tab drop-target top corners
  row: 0.25rem      # TrackRow `rounded`
  server-row: 10px  # shared-server rows inside the card
  full: 9999px      # avatars, badge, chips, output switch, every button
spacing:
  panel-width: 20rem            # QueuePanel w-80
  grip-width: 0.875rem          # 14px column, reserved even when hidden
  avatar-row: 1.375rem          # 22px Requester avatar
  avatar-subline: 0.875rem      # 14px avatar in the bar's sub-line
  presence-avatar: 1.125rem     # 18px, -6px overlap
  hit-min: 1.5rem               # 24px minimum hit area for × , grip, toast dismiss (WCAG 2.5.8 without the spacing exception)
  output-clearance: 2.5rem      # ≥40px transport column → right cluster (D25)
  channel-segment-max: 6.5rem   # 104px before ellipsis
  button-height: 1.75rem        # 28px, every button
  button-pad-x: 0.6875rem       # 11px
  card-art-height: 8.25rem      # 132px
  card-pad: 1rem                # 16px body and footer inset
  drop-line: 2px
motion:
  ack-pulse: { duration: 1100ms, easing: ease-out, from: "{colors.primary} @ 28% bg" }
  arrive-wash: { duration: 1600ms, easing: ease-out, from: "{colors.primary} @ 14% bg" }
  sent-marker: { duration: 4000ms, easing: ease-in, hold: 75% }
  card-reveal: { duration: 180ms, easing: ease-out, from: "opacity 0, translateY(-3px)" }
  skeleton-shimmer: { duration: 1200ms, easing: linear, iteration: infinite }
  reduced: none     # prefers-reduced-motion: every entry above is static
components:
  focus-ring:
    outline: "2px solid {colors.ring}"
    offset: "2px outside on buttons, pills, avatars, switch segments, the grip and ×; 2px inset on rows, tabs, menu items, candidate and server rows"
    radius: "follows the focused shape"
    trigger: ":focus-visible only"
  queue-tab:
    text: "{colors.muted-foreground}"
    text-selected: "{colors.foreground}"
    indicator: "2px bottom border {colors.primary}"
    drop-target-bg: "{colors.primary} @ 14%"
    drop-target-radius: "{rounded.item} top corners"
    typography: "{typography.tab-label}"
  count-badge:
    background: "{colors.secondary}"
    text: "{colors.foreground} @ 80%"
    text-ack: "{colors.primary}"
    radius: "{rounded.full}"
    typography: "{typography.chip}"
  vc-row:
    hover-bg: "{colors.secondary} @ 40%"
    radius: "{rounded.row}"
    grip: "{colors.muted-foreground} → {colors.foreground}"
    remove-hover-bg: "{colors.accent}"
    duration: "{typography.readout} {colors.muted-foreground}"
    stale-artwork: "50% opacity; text keeps full contrast"
  track-list-grip:
    glyph: "6-dot, 13px, in the track-number cell"
    color: "{colors.muted-foreground} → {colors.foreground}"
  drop-indicator:
    line: "{spacing.drop-line} inset {colors.primary}"
    dragged-row: "35% opacity"
    refused-row: "40% opacity"
  picked-chip: { border: "1px {colors.border}", text: "{colors.muted-foreground}", radius: "{rounded.full}" }
  requester-tooltip: { background: "{colors.accent}", text: "{colors.foreground}", secondary: "{colors.muted-foreground}", radius: "{rounded.item}" }
  menu-item-reason: { label: "{colors.foreground} @ 40%", reason: "{colors.muted-foreground}", typography: "{typography.menu-reason}" }
  menu-item-focus: { background: "{colors.foreground} @ 10%", ring: "{components.focus-ring} inset, same on disabled items" }
  output-switch:
    border: "1px {colors.border}"
    radius: "{rounded.full}"
    segment-selected-bg: "{colors.accent}"
    segment-selected-border: "1px {colors.foreground} @ 40%"   # 3.7:1 against the near-black ground (1.4.11)
    segment-text: "{colors.muted-foreground}"
    segment-selected-text: "{colors.foreground}"
    speaker-mirroring: "{colors.primary}"
  kind-chip-album-audio: { background: "{colors.primary} @ 15%", text: "{colors.primary-on-tint}", radius: "{rounded.full}" }   # 7.7:1
  kind-chip-music-video: { background: "{colors.warning} @ 15%", text: "{colors.warning}", radius: "{rounded.full}" }        # 7.4:1
  kind-chip-live: { background: "{colors.foreground} @ 7%", text: "{colors.muted-foreground}", radius: "{rounded.full}" }    # 5.7:1
  candidate-row: { border: "1px {colors.border}", border-selected: "{colors.primary}", bg-selected: "{colors.primary} @ 14%", radius: "{rounded.md}" }
  delta-within: "{colors.foreground}"
  delta-outside: "{colors.warning}"
  play-failure-notice: { glyph: "12px warning triangle, {colors.warning}", text: "{colors.foreground}", typography: "{typography.row-meta}" }
  button-outline:
    height: "{spacing.button-height}"
    padding-x: "{spacing.button-pad-x}"
    radius: "{rounded.full}"
    border: "1px {colors.foreground} @ 14%"
    fill: "{colors.background} @ 35%"
    text: "{colors.foreground} @ 88%"
    hover: "border @ 28%, text {colors.foreground}"
    typography: "{typography.button}"
  button-outline-primary:
    border: "1px {colors.foreground} @ 32%"
    text: "{colors.foreground}"
    hover: "border @ 50%"
  button-playback:
    background: "{colors.primary-strong}"
    background-hover: "{colors.primary-strong-hover}"
    text: "{colors.primary-foreground}"   # 5.53:1 (hover 6.40:1)
    height: "{spacing.button-height}"
    radius: "{rounded.full}"
  provider-card:
    # Neutral chrome (U38): aria.fm tokens only. Brand color lives only inside the art and wordmark assets.
    radius: "{rounded.lg}"
    body-bg: '#0B0B0B'        # hsl(0 0% 4.5%): U24's lightness, zero saturation
    border: "1px {colors.border}"
    shadow: "0 24px 48px -28px {colors.background} @ 80%"
    eyebrow: "{colors.muted-foreground}"      # 6.9:1 on body
    eyebrow-problem: "{colors.warning}"       # 9.9:1 on body
    headline: "{colors.foreground}"           # 18.9:1
    lede: "{colors.foreground} @ 72%"         # 9.8:1
    perk-icon: "{colors.muted-foreground}"
    divider: "1px {colors.border}"
    helper: "{colors.muted-foreground}"
  account-line: { avatar: "16px {rounded.full}", text: "{colors.muted-foreground}", typography: "{typography.card-helper}" }
  shared-server-row:
    radius: "{rounded.server-row}"
    bg: "{colors.foreground} @ 2.5%"
    bg-hover: "{colors.foreground} @ 5%, border {colors.foreground} @ 8%"
    icon-tile: "26px, {rounded.sm}"
    open-glyph: "13px {colors.muted-foreground}, hover/focus only"
  skeleton: { block: "{colors.secondary}", shimmer: "{colors.secondary} → {colors.border} → {colors.secondary}", radius: "{rounded.row}" }
  toast-action: { text: "{colors.foreground}", decoration: "underline, offset 2px", icon: "13px leading" }
---

# External Live Queues — Visual Design

Visual reference: [`mockups/live-queue-ux.html`](./mockups/live-queue-ux.html), the agreed interactive mock. Its scenario switcher covers the main Voice channel tab states and its role switch covers member vs. mod; busy elsewhere, at capacity, unreachable, source unavailable, stale and play-failed are spec-only until the mock catches up. [`mockups/key-screens.html`](./mockups/key-screens.html) renders Preferences and the narrow bar. [`imports/voice-channel-mockups-v20.html`](./imports/voice-channel-mockups-v20.html) is the superseded PRD-phase mock. **This file and [EXPERIENCE.md](./EXPERIENCE.md) win over every mock on conflict.**

## Brand & Style

aria.fm is a **dark, minimal, collector's** music app: black ground, Creato Display, one rose accent, craft in spacing rather than chrome. This feature adds a *second room*: the friends' voice channel, its queue, and who picked what. It must read as aria.fm, never as a Discord widget bolted on.

The posture is **a window onto the room, not a remote control.** Where aria.fm can't act (transport, other people's Queue Entries), the UI parks the control or explains why in a reason line. Nothing looks actionable when it isn't.

The one deliberate break from the quiet is the **provider card**: every non-connected state of the Voice channel tab is one designed card introducing embeddable.music (U10, U26, U29), in neutral aria.fm chrome (U38).

Rules that shape everything below:

- **Buttons carry the action only** (D21). Context sits in adjacent labels, tooltips and helper text.
- **The bar's idiom wins** (D22). The output switch is the one new shape there (D24).
- **One button style** (U24, U27): slim outline pills. The single filled button is the picker's **Play in {channel}** on `{colors.primary-strong}` (U41).
- **Restraint on the hot path** (`docs/motion-and-shaders.md`). Queue activity moves three things: the **ack pulse**, the **arrive wash** and the **sent-marker fade**. Off the hot path: the card **reveal** and the **skeleton shimmer**.

## Colors

aria.fm colors are the existing `@theme` tokens plus three feature tokens, each added to fix a measured contrast failure: `{colors.primary-strong}` and its hover (white text on rose), and `{colors.primary-on-tint}` (rose text on a rose tint).

- **Rose `{colors.primary}`** is reserved for *live* and *playback intent*: the selected tab underline, the ack pulse and arrive wash, drop indicators, the now-playing title and eq bars, the mirroring speaker, the selected Match Candidate, and the focus ring. It never sits under white text; text-bearing rose fills use `{colors.primary-strong}`. Invite and sign-in buttons, chips other than Album audio, and disabled states never use rose.
- **Provider identity mark** (PRD FR-20, addendum A6.2): a monochrome glyph in `currentColor` that **never changes color or opacity to signal state and never uses the provider's brand color** (U5). The `#5865F2` literal never appears in aria.fm code.
- **Provider brand color** appears only inside the provider-supplied art header and wordmark (U38). The manifest carries no accent field.
- **`{colors.warning}`** marks recoverable trouble: problem-state eyebrows, the stale-strip glyph, the play-failure notice glyph, the out-of-tolerance delta and the Music video chip. **`{colors.destructive}`** is for glyphs and borders only (error toasts, danger menu items); at 3.9:1 it is never text.
- **Requester avatars** are provider images. The fallback, including for a Former member, is the provider's default avatar, never an aria.fm-generated color.

**Contrast floor.** All text ≥ 4.5:1, all state indicators and focus rings ≥ 3:1, measured against the real composited ground. Key pairs on `{colors.card}`: foreground 18.4:1, muted-foreground 6.7:1, muted-foreground @80% (section labels; the floor, never dimmed further) 4.7:1, @85% 5.1:1, primary 5.1:1, warning 9.6:1. **Instruction copy** (card helper and notes, menu reasons, empty-state hints) uses full `{colors.muted-foreground}`. The house hint at `/60` (3.1:1) and the house unvouched readout at `/45` (2.2:1) fail, so these surfaces don't use them. **Opacity never dims text that still informs**: stale rows dim artwork only. Disabled 40% labels are exempt; their reason lines are not. On the provider card body: eyebrow 6.9:1, lede 9.8:1, warning 9.9:1, helper 6.9:1.

## Typography

House roles cover the queue, menus, bar and picker. The provider card adds its own small scale (U10), because a promotional surface needs hierarchy rather than one size.

- **Tab label** `{typography.tab-label}`, single line; count badge `{typography.chip}` with `tabular-nums`.
- **Section labels** "Now playing" and "Up next ({n})" use `{typography.section-label}`, identical in both tabs (U40).
- **Rows** use `{typography.row-title}` and `{typography.row-meta}` (`TrackRow dense`). Titles and channel names truncate; they never wrap.
- **Readouts** (row and picker durations, deltas, the bar's time) use `{typography.readout}`.
- **Menu reason lines** use `{typography.menu-reason}`, wrapping beneath the label and indented to its start.
- **Card:** eyebrow `{typography.card-eyebrow}`, headline `{typography.card-headline}`, lede `{typography.card-lede}`, perks and notes `{typography.card-body}`, footer helper and account line `{typography.card-helper}`. The inline wordmark renders at 14 px. **A channel name inside an eyebrow is never uppercased or letter-spaced.**
- **Buttons** `{typography.button}`; **toasts** `{typography.toast}`.
- **Channel names** render their Unicode as-is inside a bidi isolate, with combining-mark height clamped (addendum A8.2).

## Layout & Spacing

**Queue panel** (`{spacing.panel-width}`, fixed right, `bg-card border-l`), top to bottom: the existing header ("Queue" + close); the **tab bar** (`px-3`, `border-b`, tabs `px-2.5 pt-2 pb-2.5`, the selected underline overlapping the border); the **body** (`px-4 py-3`, scrolling). When connected, the body holds the stale strip (when stale), the channel header row, Now playing, the play-failure notice (when present), then Up next ({n}). Otherwise it holds the provider card alone.

**Voice channel row grid:** `{spacing.grip-width}` grip · artwork · meta (flex 1, `min-w-0`) · end cluster (duration · × · avatar). The grip column and the × slot are **always reserved**, so rows a member can't edit stay aligned with rows they can. Now Playing reserves the grip column and leaves it empty.

**Hit areas.** The ×, the grip and the toast dismiss get a `{spacing.hit-min}` square hit area by padding, without changing their visuals.

**Provider card**, top to bottom: art header (`{spacing.card-art-height}`), body (`{spacing.card-pad}` sides, 16 px top), then a reveal row, a CTA footer, a note row, or nothing. The CTA footer and the note row each sit below a **full-bleed 1 px hairline** (U32). Footer buttons hug their labels, left-aligned, wrapping with an 8 px gap. Shared-server rows: at most 4, then a fifth "+{k} more servers" row that expands the list in place [ASSUMPTION: cap of 4].

**Now-playing bar, Mirrored Playback:** the left cell holds artwork, title and "{artist} · {avatar} {Requester}" (`{spacing.avatar-subline}` avatar). The center holds the parked transport. The right cluster is time readout · Lyrics · Queue, a 1 × 16 px `{colors.border}` divider, then the **output group** (switch + volume, `gap-2.5`), keeping `{spacing.output-clearance}` from the transport at every width ≥ `md` (D25).

**Match Candidates dialog:** `w-[470px] max-w-[90vw]`, `p-5`, `gap-3.5`, over `{colors.scrim}` @75%. Above `max-h-[50vh]` the candidate list scrolls inside the dialog; title and footer stay fixed.

**Toast stack:** top-right. While the Queue panel is open, the stack sits left of the panel (`right` offset = `{spacing.panel-width}` + 16 px), so toasts never cover the tabs or the close button.

## Elevation & Depth

- House layering: the Queue panel, context menu (`{colors.popover}`), toasts and dialog use `shadow-2xl`. Tooltips and the presence list sit one step above the row on `{colors.accent}` with no shadow.
- The **provider card** carries a soft, low, neutral drop (`{components.provider-card}`).
- **Drag uses tone, not lift.** The dragged row drops to 35%; during a member's reorder, rows they may not displace drop to 40% (FR-22; inactive drop targets, exempt from 1.4.3). There is no ghost card and no scale.
- **Focus** (`{components.focus-ring}`) draws on top of every layer, including inside menus (`{components.menu-item-focus}`): a 2 px ring, never a background tint alone. Disabled items take the same ring.

## Shapes

- **Circles mean people:** Requester avatars, the presence stack, the account-line avatar and the bar sub-line avatar are `{rounded.full}`. Artwork is never round.
- **Pills mean a choice or small state:** every button, the count badge, chips and the output switch.
- **Rounded rectangles mean containers:** rows `{rounded.row}`, server rows `{rounded.server-row}`, menu and toasts `{rounded.md}` with items `{rounded.item}`, candidate rows `{rounded.md}`, dialog and provider card `{rounded.lg}`. Server icon tiles are `{rounded.sm}` squares: servers are not people.

## Components

This section owns the look. Behavior, states and copy: EXPERIENCE.md Component Patterns (same names) and Voice and Tone.

### Queue panel tab bar

Two tabs, **Your queue** and **Voice channel** (U40). It shows the provider mark (14 px, leading, `currentColor`), the label and the count badge. The label never changes and never names the channel (D26). There is no live dot.

- **Selected:** `{colors.foreground}` text, 2 px `{colors.primary}` underline. **Unselected:** `{colors.muted-foreground}`, hover `{colors.foreground}`.
- **Drop target:** `{components.queue-tab.drop-target-bg}` fill, top corners `{rounded.item}`, text `{colors.foreground}`.
- **Count badge** (`{components.count-badge}`) reuses `QueueBadge`.
- **Ack pulse:** tab background from `{colors.primary}` @28% to transparent over `{motion.ack-pulse}`; badge text `{components.count-badge.text-ack}` (4.8:1) for its duration.

### Channel header row

The first line of the connected body: up to 4 overlapping `{spacing.presence-avatar}` avatars with a 2 px `{colors.card}` ring, a "+{k}" pill beyond 4, then "{n} in channel" in `{typography.row-meta}`. Activating it shows a `{colors.accent}` list of display names [ASSUMPTION: OQ-5 presence stack].

### Voice channel queue row

- **Grip:** 6-dot glyph (12 px) in a 14 × 22 visual, invisible until row hover or `:focus-within`, `cursor-grab`.
- **Artwork:** `TrackRow dense` size (32 px, 36 px from `sm`), `{rounded.sm}`. Search-text entries crop the source thumbnail square.
- **Meta:** title on line 1; artist on line 2, plus the **picked chip** "Picked" (`{components.picked-chip}`) [ASSUMPTION: shortened from FR-11's visible text]. Now Playing's title is `{colors.primary}`, with the house `eq-bar` trio before the artist.
- **Duration:** `{components.vc-row.duration}`, always visible, first in the end cluster (FR-11). Pending entries show none.
- **Remove ×:** 22 px circle, 13 px glyph, between duration and avatar, invisible until hover or `:focus-within`, `{components.vc-row.remove-hover-bg}` on hover. Never on Now Playing.
- **Requester avatar:** `{spacing.avatar-row}`, focusable. Tooltip (`{components.requester-tooltip}`), two lines, above and right-aligned.
- **Former member** (FR-11): the provider's default avatar and the name "Former member" in the tooltip; the row is otherwise unchanged.
- **Pending entry** (Requester only): house `Loader2` in `{colors.primary}` over the artwork slot, "Finding the song…", no grip, no ×, no duration.
- **Stale:** artwork at 50%, text at full contrast, grips and × suppressed.
- **Arrive wash:** `{colors.primary}` @14% to transparent over `{motion.arrive-wash}`.

**Sent marker.** A 14 px provider mark at the end of the source row, opaque for 3 s, then fading over 1 s (`{motion.sent-marker}`).

**Loading skeleton.** Three skeleton rows (section-label bar, artwork block, two text lines, 22 px avatar dot) in `{components.skeleton}`, shimmering over `{motion.skeleton-shimmer}`; static under reduced motion.

**Play-failure notice** (`{components.play-failure-notice}`). A single unboxed line between Now playing and Up next: the warning triangle and the failure sentence. It wraps to two lines at most, then truncates the title.

### Track-list grip and drop indicator

**Track-list grip** (U33, D49). While the Queue panel is open, every track list outside it swaps the track number for `{components.track-list-grip}` on row hover or focus. With the panel closed, rows show numbers only.

**Drop indicator** (`{components.drop-indicator}`):

- **Positioned:** a 2 px inset rose line on the top edge (pointer in the row's upper half) or bottom edge (lower half) of the target row.
- **List end:** the same line on the bottom edge of the list body, shown whenever a positioned drop isn't allowed (U34, D50).
- **Refused:** no line and a not-allowed cursor; during a member's reorder, others' rows sit at 40%.
- **Tab:** the drop-target fill on the tab, which always means append.

### Provider card

One adaptive card for every non-connected state (U26, U29). The frame is constant; only the body changes.

- **Frame** (`{components.provider-card}`): `{rounded.lg}`, `{colors.border}` hairline, neutral near-black body, neutral shadow (U38).
- **Art header slot:** `{spacing.card-art-height}` tall, full card width, top corners `{rounded.lg}`, the provider's art asset at `object-fit: cover`, `aria-hidden`. aria.fm renders the asset and never draws into it. The art brief (the "e." mark, EQ texture) is the provider's (U18–U23).
- **Eyebrow:** `{typography.card-eyebrow}` in `{components.provider-card.eyebrow}`. Problem states use `{components.provider-card.eyebrow-problem}` with a leading 12 px warning triangle.
- **Headline, lede:** `{typography.card-headline}`, `{typography.card-lede}`. The lede carries the provider **wordmark** inline (manifest SVG, 14 px; U8).
- **Perks:** three rows, each a 16 px muted stroke icon (list-plus, people, eq bars) + `{typography.card-body}`.
- **Account line** (`{components.account-line}`, FR-2): below the lede, "Signed in as" + 16 px avatar + display name (truncating), then a **Switch account** text button (13 px swap icon) in `{components.toast-action}` style.
- **Shared-server rows** (`{components.shared-server-row}`, U25, D48): full-width buttons with a 26 px server icon tile (provider image; initials on a tonal tile as fallback), the truncating server name, and an open-in-Discord glyph revealed on hover or focus.
- **Note row:** under the hairline, unboxed `{typography.card-body}` in `{colors.muted-foreground}`, with a leading 15 px music-note icon when it suggests playing and none otherwise (U31). Bolded command names are `{colors.foreground}`.
- **Reveal row** (U17, D47): at rest, one **Add bot to server** button (outline primary; secondary **Add to another server** when there are shared servers). Activating it replaces the row with the **CTA footer** via `{motion.card-reveal}`: hairline, helper in `{components.provider-card.helper}`, then **Add embeddable.music to a server** (primary) and **Copy invite link** (secondary).

| Variant | Eyebrow | Body | Ending |
|---|---|---|---|
| Signed out | neutral | lede + perks | Footer: helper + **Sign in with Discord** (primary) |
| No session, no shared servers | neutral | lede + account line + perks | Reveal row |
| No session, shared servers | neutral | lede + account line + server rows | Reveal row (secondary) |
| Idle | neutral | lede | Note (music icon) |
| Not permitted | problem | lede | Note (no icon) |
| Sign-in expired | problem | lede | Footer, no helper: **Sign in with Discord** (primary) |
| Disconnected (rejoin failure) | problem | lede | Note (music icon) |
| Busy elsewhere, at capacity, unreachable, source unavailable | problem | lede | None |

### Plain empty state

The only remaining `EmptyState` use is **connected, empty**. Per U28: a 28 px muted voice-channel speaker (`aria-hidden`) with no disc, the title in `{typography.empty-title}`, the hint in `{typography.empty-hint}` at full muted-foreground (6.7:1), `max-w-[32ch]`.

**Stale strip:** one line at the top of the body: a `{colors.warning}` 12 px spinner glyph (static under reduced motion) and "Reconnecting to {channel}…" in `{typography.row-meta}`.

### Buttons

- **Outline** (`{components.button-outline}`) and **outline primary** (`{components.button-outline-primary}`): every button in the card and empty states, and the picker's Cancel. Primary is a brighter hairline, never a fill. No button is full-width.
- **Playback** (`{components.button-playback}`): the picker's **Play in {channel}** only, white on `{colors.primary-strong}` (5.53:1).
- **Icons** (U14): every text button has a leading `currentColor` icon, 13–14 px (13 px in toast actions and card buttons), with a 6 px gap. Sign in with Discord → provider mark · Add bot to server / Add embeddable.music to a server / Add to another server → plus-in-rounded-square · Copy invite link → link · Switch account → swap arrows · View → open-in-panel · Undo → undo arrow · Play → play triangle · Cancel → × · Play in {channel} → speaker glyph.

### Row menu items

Standard `ContextMenu` items.

- **Play in {channel}:** aria.fm's speaker glyph leading (shared with the output switch); "Play in {channel}" or "Play in voice channel", truncating within 280 px; the provider mark as a 12 px trailing badge in `currentColor` (A6.2, U5).
- **Move up · Move down · Move to top** (A8.1): arrow-up, arrow-down and bar-over-arrow glyphs, grouped under a separator on rows the user can reorder (both tabs).
- **Disabled-with-reason:** label, glyph and badge inherit the 40% label color; the **reason line** (`{components.menu-item-reason}`) sits beneath, indented to the label. Links in it are underlined `{colors.foreground}`. The same variant serves Remove from {channel}, the Move items and the FR-26 local actions.
- **Danger items** (if any): `{colors.foreground}` label with a `{colors.destructive}` glyph.

### Match Candidates dialog

1. **Title** in `{typography.dialog-title}`.
2. **Lede**, muted.
3. **Known-duration strip:** 1 px dashed `{colors.border}`, `{rounded.item}`; the library source on the left, the length on the right with the time **bold** in foreground mono.
4. **Candidate list** (`{components.candidate-row}`): 16 px radio with `accent-color: {colors.primary}`, title, then kind chip · channel · duration; right-aligned **delta** in `{typography.readout}`. Within tolerance is `{components.delta-within}` with a leading ✓; outside is `{components.delta-outside}` [ASSUMPTION: the mock's green is not a token]. The ✓ keeps the distinction readable without color.
5. **Footer:** the ranking note on the left; **Cancel** (outline) and **Play in {channel}** (playback) on the right. No countdown (U42).

### Now-playing bar: Mirrored Playback

- **Sub-line:** "{artist} · {14 px avatar} {Requester}". Parts truncate independently; the name truncates last.
- **Transport:** existing buttons in the house `PARKED` look (40%, `cursor-not-allowed`), kept in place so the bar never changes shape.
- **Seek slider:** house `slider-edge`, fill `{colors.primary}`, `cursor-not-allowed`; on hover the thumb shows at 50% and nothing moves.
- **Time readout:** source duration; when stale, italic full `{colors.muted-foreground}` (6.7:1), not the house `/45`.
- **Nothing playing:** "Nothing playing in {channel}" in the label cell; the channel segment stays selected.

### Output switch

A two-segment pill (`{components.output-switch}`, 2 px inner padding, near-black ground). Segment 1 is the monitor glyph only (*This device*). Segment 2 is the speaker glyph + channel name (11 px, ellipsis at `{spacing.channel-segment-max}`, full name in the tooltip). The selected segment gets the `{colors.accent}` fill, the `{components.output-switch.segment-selected-border}` hairline and foreground text, so selection never rests on tone alone; while mirroring, its speaker turns `{components.output-switch.speaker-mirroring}`. Absent unless connected.

### Toasts

House `Toast` (`bg-card`, `{rounded.md}`, `{typography.toast}`):

- **Text is always `{colors.foreground}`** (18.4:1). The kind color goes on the glyph and the border only (`border-destructive/60` for errors).
- **Action slot:** a trailing text button (**View**, **Undo**, **Play**, **Cancel**) in `{components.toast-action}`, before the dismiss ×.
- **Glyph:** the provider mark for adds, summons, moves and sign-in prompts; the toast's own glyph at foreground @70% otherwise; the house spinner for "Signing in with Discord…".

### Plugin card (Preferences → Plugins)

User-facing, this feature is a **plugin**, not a provider (U47). Preferences gets a **Plugins** tab in the rail (puzzle icon) after Account, and the streaming account stays under Account. Each installed plugin is one card in the modal's own language: a `{colors.border}` hairline, 12 px radius, faint fill and 16 px padding.
- **Title row.** The provider **wordmark** leads (≈20 px, the provider's SVG asset), followed on the same baseline by its kind in muted 13 px text: "bot for Discord". The trust-tier chip (Official) sits on the right.
- **Description.** One line in 12.5 px muted foreground.
- **Account sub-row.** A tinted inset row with a 32 px Discord avatar (signed out: a muted user glyph in a subtle 1 px outlined circle, U49) wearing the monochrome identity-mark badge, then name + handle + a status line. The slim outline action sits on the right: **Sign in with Discord**, **Sign out** (with an inline confirm), or **Sign in again**. In the expired state the status line is in `{colors.warning}` with a triangle.
- **Meta.** One 11 px muted line naming the scopes, plus "kept in your system keyring" when signed in.

## Do's and Don'ts

These double as the feature's anti-pattern list: the Discord-widget look, saturated avatar discs in the art (U19–U20), the live dot (D26), and solid white or full-width buttons (U24, U27) were each tried and rejected.

- **Do** render the provider mark through `currentColor` from manifest data, and keep the card's chrome neutral. **Don't** tint or dim the mark to signal state, add a provider accent to the card's borders, eyebrows, shadows or buttons (U38), or put `#5865F2` or the word "Discord" in aria.fm code.
- **Do** make every non-connected Voice channel tab state the provider card. **Don't** add a status line or footnote outside it (U26).
- **Do** use the outline button everywhere but the picker's **Play in {channel}**.
- **Do** give every text button its leading icon (U14), and every icon-only control (dismiss ×, transport, grips) an accessible name.
- **Do** show the 2 px `{colors.ring}` focus ring on every interactive element, never a background tint alone.
- **Do** reserve the grip column on every Voice channel row; show track-list grips only while the Queue panel is open.
- **Don't** use rose for anything but live or playback intent, put white text on `{colors.primary}`, or dim informative text with opacity.
- **Don't** put the channel name in the tab, or context inside a button label (D21, D26).
- **Don't** add motion beyond the five in Brand & Style. Under `prefers-reduced-motion` all are static (`{motion.reduced}`).
- **Don't** show a hover affordance (×, grip) that will be refused. Hide it and let the menu explain.
