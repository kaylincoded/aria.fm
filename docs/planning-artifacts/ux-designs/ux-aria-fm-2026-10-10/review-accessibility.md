# Accessibility Review: External Live Queues (UX spec + mocks)

**Standard:** WCAG 2.1 AA. The spec's own floor is WCAG 2.2 AA (EXPERIENCE.md, Accessibility Floor), so criteria that exist only in 2.2 are reviewed as well and marked **(2.2)**.
**Date:** 2026-10-10
**Method:** the `design:accessibility-review` checklist (Perceivable / Operable / Understandable / Robust, contrast table, keyboard table, screen reader notes). It was applied by reading source, not by running the app. Contrast ratios come from the WCAG relative-luminance formula, with alpha composited over the real background, computed from the exact HSL values in the CSS. No screen reader was run. Every SR claim below is a prediction that needs an outside check (NVDA+Firefox, Orca, VoiceOver) before anything closes.

**Subjects**

- `EXPERIENCE.md`: Component Patterns, Interaction Primitives, Accessibility Floor, Key Flows
- `DESIGN.md`: colors, contrast targets, sizing
- `mockups/live-queue-ux.html` (v31): CSS and JS
- `.working/key-screens-extra.html`: Preferences provider row, narrow bar with More sheet
- `frontend/src/components/ContextMenu.tsx`, `EmptyState.tsx`, plus `Toast.tsx` and `TrackRow.tsx` because the spec extends them

## Summary

**Findings: 34.** Critical 2, High 8, Medium 15, Low 9.

On paper the spec is strong. It requires focusable disabled items with reasons, it has an Alt+arrow reorder, it keeps problem states from relying on color, and it covers reduced motion. Most of the risk sits underneath it. The spec's keyboard and screen reader parity depends entirely on the context menu ("drag-into-position via the Play in menu item", removal via the menu, every disabled reason). Today the real `ContextMenu` never moves focus into itself, and the rows that should open it cannot take focus. Next in weight are three time limits (the 5 s Undo, the 60 s picker, and sticky toasts that start an 8 s countdown on the first keypress), two text-contrast failures in key places (error toast text, and the picker's Play button), and a missing single-pointer alternative to drag-reorder, which the spec's own 2.2 floor requires.

---

## Findings

Severity is about user impact on this feature. **Location** names a spec section, a mock selector, or a source file and line. "Mock gap" means the spec is right and the mock does not do what it says. Those are listed because the mock is what implementers will copy.

### Critical

#### C1. `ContextMenu` cannot be used with a screen reader, and its submenus cannot be used from the keyboard at all
- **WCAG:** 2.1.1 Keyboard, 4.1.2 Name/Role/Value, 2.4.3 Focus Order
- **Location:** `frontend/src/components/ContextMenu.tsx`. Keys are handled at document level (l.224–274). Nothing calls `.focus()` and there is no `aria-activedescendant`. `activeIdx` only drives a CSS highlight (l.448). Submenu rows always get `isActive={false}` (l.384), and ArrowDown and Enter keep acting on the root list after ArrowRight has opened the submenu.
- **Impact:** DOM focus stays on whatever opened the menu, so a screen reader announces nothing while the user arrows through it. Items under a submenu (for example Add to playlist) cannot be reached by keyboard at all. Focus is not returned when the menu closes. Tab does not close the menu, so focus wanders through the page behind it. There is no Home, End or Space handling. EXPERIENCE names this menu as the keyboard and SR substitute for every drag, every removal and every disabled reason, so all of those parity claims fail together.
- **Fix:** Move focus to the first item on open, with items at `tabindex=-1` and roving focus. Add Home and End. Space and Enter activate. Tab or Escape closes and returns focus to the invoker (the mock's `openMenu`/`closeMenu(true)` already does this and can serve as the reference). Give submenu parents `aria-haspopup="menu"` and `aria-expanded`. ArrowRight should open the submenu and focus its first child, and ArrowLeft or Escape should return focus to the parent. This has to ship with the feature, not after it.

#### C2. No queue or track row can take focus, so the row menu cannot be opened from the keyboard
- **WCAG:** 2.1.1 Keyboard, 2.4.3 Focus Order
- **Location:** EXPERIENCE Interaction Primitives ("Shift+F10 / Menu key gives the same items") with no focus host defined. In `TrackRow.tsx` (l.186–200) the row is a `div` with `onClick`/`onContextMenu`, no `tabIndex` and no ⋯ button. No source file handles Shift+F10 or the ContextMenu key. In the mock, `.row` in both tabs has no focusable element of its own. Rows the user cannot edit (Dee's) expose only the avatar, and Now Playing rows expose nothing.
- **Impact:** A keyboard user cannot open Remove from {channel}, cannot read the `item.not_owner` reason (UJ-3's climax), cannot run FR-26 local actions on Voice channel rows, and cannot play a track row. Shift+F10 might work by accident when the title button inside a TrackRow happens to have focus, since the browser fires `contextmenu` and it bubbles, but nothing specifies or tests that.
- **Fix:** Define a row focus model in EXPERIENCE. One option is each row focusable with roving tabindex across the list, where Enter plays (Your queue / track lists), Shift+F10 or the Menu key opens the row menu anchored to the row's rect, and grip, × and avatar are inner stops. The other is a visible ⋯ button on every row, shown on focus. Then state explicitly that Shift+F10 on any focused descendant of a row opens that row's menu.

### High

#### H1. Disabled-with-reason (NFR-9) is the opposite of what `ContextMenu` does today, and the mock reads the reason twice
- **WCAG:** 4.1.2, 1.3.1, 3.3.2
- **Location:** `ContextMenu.tsx` uses the native `disabled` attribute (l.437), which removes the item from the accessibility tree's focus order. `stepActionable` skips disabled items (l.62), and there is no reason slot. In the mock (`openMenu`), the `.why` reason sits *inside* the `menuitem`, so the accessible name becomes "Play in voice channel Join a voice channel in…" and `aria-describedby` then repeats the same text.
- **Fix:** Use `aria-disabled="true"` with no `disabled` attribute, keep the item in arrow order, and make activation a no-op. Name the item with `aria-labelledby` pointing at the label span only, and link the reason with `aria-describedby`. Put a `reason?: string` field on `ContextMenuActionItem` so callers in `lib/menus/*` can supply it.

#### H2. Toasts that carry actions expire before keyboard and screen reader users can reach them
- **WCAG:** 2.2.1 Timing Adjustable
- **Location:**
  - EXPERIENCE Toasts: Undo is 5 s, and removal is immediate.
  - `Toast.tsx` presence arming (l.~205): any `keydown` starts an 8 s countdown on *sticky* toasts. The spec's sticky toasts ("You're in {channel}. Play it there?" + **Play**, `session.not_member`, `match.timed_out`) would therefore disappear 8 s after the user's first Tab.
  - Neither the house Toast nor the mock pauses on hover or focus.
  - The real toast container is the last child of the provider, so reaching it takes many Tabs.
- **Impact:** For keyboard and SR users, × removal is in practice irreversible. UJ-4's only completion path, the Play toast, can vanish before a keyboard user reaches it.
- **Fix:**
  - Pause every countdown while the toast region has hover or focus-within.
  - Toasts carrying a decision (Play) must stay sticky without arming. They end only on action or dismiss.
  - Give Undo a keyboard route that does not need travel: a global Ctrl+Z / Cmd+Z while the toast is alive, or F6 into the toast region. Announce it, for example "Removed “Ribs”. Undo with Control Z."
  - Extend Undo to at least 20 s, or keep it alive until the next queue action.

#### H3. The Match Candidates 60 s countdown has no way to extend it, and the warning comes too late
- **WCAG:** 2.2.1 Timing Adjustable
- **Location:** EXPERIENCE Match Candidates dialog ("60 s countdown … one polite announcement at ≤ 10 s … on timeout it closes"). Mock `playInVC` behaves the same way.
- **Impact:** 2.2.1 requires that the user can turn off, adjust or extend the limit. Extending needs a warning and at least 20 s to respond with a simple action. Here there is no extension at all, and the 10 s warning is shorter than 20 s. A screen reader user reading three candidates (title, kind, channel, duration, delta) can easily need more than 60 s.
- **Fix:** At 20 s left, announce "20 seconds left. Press E or choose More time to keep picking", with a **More time** button that resets the countdown. Or have any interaction inside the dialog reset the clock. If the bot's protocol caps the window, say so in the PRD; the essential-timing exception would need that written down.

#### H4. Drag-reorder has no single-pointer alternative, and positioned adds have only a slow keyboard path
- **WCAG:** 2.5.7 Dragging Movements **(2.2 AA, the spec's declared floor)**, 2.1.1
- **Location:** EXPERIENCE Keyboard reorder (Alt+↑/↓ only) and Accessibility Floor ("drag-into-position via the Play in menu item (appends; the keyboard user then reorders)").
- **Impact:** A pointer user who cannot drag has no way to reorder; Alt+arrow is a keyboard path, not a pointer one. For a mod, placing a pick at slot 2 of 30 by keyboard means appending and then pressing Alt+↑ 28 times, each step a permutation sent against a moving version.
- **Fix:** On rows the user may move, add row-menu items **Move up**, **Move down**, **Move to top of Up next** (mods) and **Move to my next slot** (members). On track rows, add **Play in {channel} → Next / At end** when the role allows a position, which gives a one-step positioned add. Also add Alt+Home and Alt+End to the grip.

#### H5. Error toast text fails contrast, and `Toast.tsx` contradicts its own comment
- **WCAG:** 1.4.3 Contrast (Minimum)
- **Location:** `Toast.tsx` l.~250 puts `text-destructive` on the whole toast for `kind === "error"`, while the comment two lines below says "Only the glyph carries the state color". The mock `.toast.error { color: var(--destructive) }` does the same. DESIGN says destructive is used "only on the glyph".
- **Measured:** destructive `hsl(0 70% 50%)` on card `#0F0F0F` = **3.87:1** at 12 px (needs 4.5:1). This affects `session.rejoin_failed`, `item.not_owner`, `match.none` and `play.failed`.
- **Fix:** Use `text-foreground` for the body and keep `text-destructive` on the glyph and the `border-destructive/60` border. That gives 18.3:1 and matches DESIGN.

#### H6. The picker's rose **Play in {channel}** button fails contrast
- **WCAG:** 1.4.3
- **Location:** DESIGN `button-playback` (primary fill, primary-foreground text, 12 px/500). Mock `.b.pri`.
- **Measured:** white on `hsl(350 80% 60%)` = **3.74:1**. It needs 4.5:1, and 12 px/500 is not large text. This is the dialog's default action.
- **Fix:** For text-bearing fills, use a darker rose: `hsl(350 80% 50%)` gives 4.61:1 and `hsl(350 80% 48%)` gives 4.94:1. Keep `{colors.primary}` for non-text marks. Black on the current rose (5.61:1) also passes, but it is off-brand. The local play/pause disc reuses this pair as well, but it has no text.

#### H7. Focus is lost when controls disappear or re-render under the user
- **WCAG:** 2.4.3 Focus Order (also 3.2.1 / 3.2.2)
- **Location:** EXPERIENCE gives a focus target only for the card reveal and the dialog. Nothing is specified for:
  - × removal, where the focused row is removed. In the mock, `removeWithUndo` re-renders through `innerHTML` and focus drops to `<body>`.
  - Another person's add, reorder or removal changing rows around the focused grip, × or avatar (FR-2: within 3 s).
  - Undo restoring a row.
  - "Selecting the tab strips View from live toasts" while focus is on **View**.
  - **Sign in with Discord** being replaced by the skeleton and then the queue.
  - Any state change that swaps the provider card variant, including "the reveal resets when the state changes" while focus is in the CTA footer.
  - The Undo, View and Play toast button vanishing on timeout.
- **Fix:** Add a "Focus continuity" rule to EXPERIENCE:
  1. If the focused control's row is removed, focus moves to the same control on the next row, then the previous row, then the section heading.
  2. Live reconciliation must preserve focus by entry ID. Implement it with keyed React rows, never `innerHTML`.
  3. When a card or footer is replaced, focus moves to the new card's heading (`tabindex=-1`).
  4. When a toast with focus disappears, focus returns to the element focused before the user entered the toast region.

#### H8. The focus indicator inside menus is nearly invisible
- **WCAG:** 2.4.7 Focus Visible, 1.4.11 Non-text Contrast (focus is a state indicator)
- **Location:** Mock `.ctx .it:focus-visible { background: var(--accent) }` with `outline: none`. `ContextMenu.tsx` uses `bg-foreground/10` for the active row. Mock disabled-item focus is `inset 0 0 0 1px var(--border-hover)`.
- **Measured:** accent `#1F1F1F` vs card `#0F0F0F` = **1.16:1**. `foreground/10` vs card = **1.28:1**. The 1 px border-hover ring = **2.07:1**. For comparison, the rest of the mock uses a 2 px primary outline at 5.11:1.
- **Fix:** For menu items, use a 2 px inset `{colors.ring}` ring, or `bg-foreground/10` plus a 2 px rose leading bar. Use the same ring on disabled items, so focus looks the same whether an item is enabled or not.

### Medium

#### M1. The output switch moves focus to the option the user *didn't* pick
- **WCAG:** 3.2.2 On Input, 4.1.2, 2.4.3
- **Location:** EXPERIENCE Output switch and A8.3 ("After switching, focus moves to the other segment"). In `key-screens-extra.html`, `pick()` gives the unchecked radio `tabindex=-1` and then focuses it, so focus sits on an element outside the tab sequence. EXPERIENCE also says "Left/Right move and select". With arrow selection in place, "move focus to the other one" either does nothing or bounces focus back.
- **Impact:** A screen reader announces "This device, radio button, not checked" right after the user chose the channel. Separately, an arrow key that pauses audio and switches the queue tab is a change of context triggered on input.
- **Fix:** Keep focus on the radio just selected, following the APG radio pattern, and announce the outcome through the status region ("Playing in {channel}"). Alternatively, make it two `aria-pressed` buttons in a `group` labelled "Play through", which activate only on Enter or Space and not on arrows. Remove the focus-swap rule from A8.3.

#### M2. The output switch shows its selected segment with fill and text tone alone, both too faint
- **WCAG:** 1.4.11, 1.4.1 Use of Color
- **Location:** DESIGN `output-switch` and mock `.seg button[aria-checked="true"]`.
- **Measured:** the selected fill (accent) against the pill ground `hsl(0 0% 4%)` = **1.19:1**. Selected text against unselected text (`#FAFAFA` vs `#999`) = **2.73:1**. The rose speaker appears only on the channel segment while mirroring. When *This device* is selected, the monitor glyph alone has no non-color cue.
- **Fix:** Give the selected segment a 1 px `foreground @32%` border (3.47:1 against the ground), or a small check, so selection is not carried by tone alone.

#### M3. Decorated Unicode channel names will be read badly in every announcement
- **WCAG:** 1.3.1, 4.1.2, 2.5.3 (Label in Name stays satisfied if the visible string is a prefix)
- **Location:** EXPERIENCE Accessibility Floor ("accessible names use the same string"). In the mock, "✌️・ｖｉｂｉｎｇ" appears in toast text, menu labels, the dialog title, the radio `aria-label`, and the remove × names.
- **Impact (predicted; verify on NVDA+eSpeak, Orca and VoiceOver):** fullwidth Latin (U+FF56…) and mathematical alphanumerics (𝓿𝓲𝓫𝓲𝓷𝓰) are often read letter by letter or by Unicode name, and "・" (U+30FB) as "katakana middle dot". That happens in every coalesced add toast, every Play in item and the dialog title.
- **Fix:** Extend A8.2 with an *accessible-name form*: NFKC-normalize (which folds fullwidth and math letters to ASCII), drop separator and box-drawing symbols (`・ ┃ ｜ ꒰ ꒱ ═`), and keep at most a leading emoji. Use it for `aria-label`, `aria-labelledby` targets and live-region strings. The visible text stays as-is. Fall back to "voice channel" if the result is empty.

#### M4. `aria-label` on generic elements will not be announced
- **WCAG:** 4.1.2
- **Location:** mock `who()` (`<span tabindex="0" aria-label="Added by…">`), `.chan` (`<div tabindex="0" aria-label="6 in channel: …">`), `.chip` (`<span aria-label="Picked from candidates">`), and the picker's `.delta` (`<span aria-label="Within tolerance, …">`). ARIA 1.2 prohibits naming the generic role, so many screen readers ignore these labels. A focusable span with no role is also announced inconsistently.
- **Fix:** Requester avatar: `role="img"` with the name, or a `button` whose tooltip is linked by `aria-describedby` (needed anyway for M5). Channel header: a `button` with `aria-expanded` that toggles the name list. Picked chip: visible text plus a visually hidden " from candidates". Delta: visually hidden "within tolerance" / "outside tolerance" text. Write the roles into EXPERIENCE, not only the names.

#### M5. Tooltips cannot be hovered or dismissed, and some information exists only in `title`
- **WCAG:** 1.4.13 Content on Hover or Focus, 2.1.1
- **Location:**
  - Mock `.tip`, `.ptip` and the slider `.bar .tip`, plus `.tip` in key-screens. All are `pointer-events: none`, so the pointer cannot move onto them, and Escape does not dismiss them.
  - Information available only through `title`: the full channel name when the switch segment truncates (104 px), "Sent to {channel}" on the sent marker (a `span` with an `aria-hidden` icon, invisible to AT), and "Drag to reorder" on grips.
- **Fix:** Use one house Tooltip that stays open while hovered, closes on Escape without moving focus, and is wired with `aria-describedby`. Do not use `title` as the only carrier of anything a user needs. The sent marker can stay purely visual, because the add toast already announces the send.

#### M6. The mocks for the mirrored transport and slider contradict the spec, and Space could fall through
- **WCAG:** 2.1.1, 4.1.2, 3.2.2
- **Location:** In the main mock, the transport is `<span>`s and the slider is a `div` with `aria-disabled` but no role or `tabindex`. Its reason appears on `.bar:hover` only. In key-screens, the transport buttons have `aria-disabled` but the `role="tooltip"` is not linked by `aria-describedby`, the seek line is a `span` with only `title`, and shuffle and repeat put the reason in the accessible *name* while prev, pause and next do not. EXPERIENCE (correctly) wants a focusable slider and transport with the reason linked by `describedby` and shown on focus.
- **Risk:** EXPERIENCE says "starting local playback any other way exits Mirrored Playback". If aria.fm has a global Space play/pause shortcut, Space pressed on a parked control, or anywhere outside a text field, would resume local audio and drop the user out of mirroring.
- **Fix:** Make the mock match the spec: `role="slider"` with `aria-disabled`, `aria-valuetext` of "1:37 of 4:18, controlled in Discord", and `describedby` pointing at the `control.external` reason. Use one pattern across all five controls (name = action, description = reason). While mirroring, swallow Space/Enter on parked controls and suppress the global play/pause shortcut.

#### M7. The "Album audio" chip as specified fails text contrast
- **WCAG:** 1.4.3
- **Location:** DESIGN `kind-chip-album-audio` (text `{colors.primary}` on `primary @15%`, 10 px).
- **Measured:** **4.41:1**, which fails. The mock uses `hsl(350 90% 78%)` on 16% and gets 7.65:1. The spec'd Music video chip (warning on 15%) is 7.42:1 and the Live chip (muted on fg 7%) is 5.71:1. Both pass.
- **Fix:** Write the mock's lighter rose into DESIGN, either as a provider-neutral `primary-on-tint` value or a literal with a contrast note.

#### M8. Dimmed and stale states push informational text below 4.5:1
- **WCAG:** 1.4.3
- **Location / measured:**
  - Stale stream: rows at 60% opacity. Row meta = **3.13:1**, and the Now Playing rose title = **2.51:1**. These rows are still content, not inactive controls, so the exemption does not apply.
  - Stale time readout, house unvouched `text-muted-foreground/45` = **2.23:1** on the bar (2.27:1 on card).
  - Mock "Queue is empty." `.qempty` at `muted/60`, italic = **3.13:1**.
  - Key-screens Preferences `.sect` and `.rc` labels ("Streaming account", "Providers") at `muted/60` = **3.13:1**. `.em` and `dt` at `muted/80` = 4.68:1, which passes narrowly.
- **Fix:** Show stale state with the strip, the suppressed affordances and an italic readout, without opacity. If dimming is wanted, dim only the artwork. The minimum for any text is `muted-foreground @85%` (5.14:1). Section labels at `/80` (4.68:1) are the floor and must not be dimmed further.

#### M9. `EmptyState.tsx` hint fails contrast and nothing announces that the queue has emptied
- **WCAG:** 1.4.3, 4.1.3 Status Messages
- **Location:** `EmptyState.tsx` l.16 `text-muted-foreground/60` = **3.13:1** (DESIGN acknowledges ≈3.1:1, but the component does not change). The icon wrapper `text-muted-foreground/40` = 2.04:1. That is fine only if the icon is decorative, so it should be `aria-hidden`. When "Nothing queued in {channel}" replaces the last row live, nothing is announced.
- **Fix:** Use full `text-muted-foreground` (6.71:1) as DESIGN requires. Mark the icon `aria-hidden`. When the list empties because of someone else's action, send "Up next is empty" to the status region. The title stays a `p`, and an `h3` would be better.

#### M10. Live-region rules are ambiguous, and the mock gets them wrong
- **WCAG:** 4.1.3 Status Messages
- **Location:**
  - EXPERIENCE: "coalesced adds updated rather than re-announced". If the update is not announced, a screen reader user never learns about the 2nd and 3rd adds.
  - Mock `h.update()` replaces the toast's `innerHTML` inside the `role=status` container, so the whole toast is re-read, button labels included ("3 tracks added to … View Dismiss").
  - The reorder announcements ("Moved to position {n} of {total}", boundaries) are specified but not implemented in the mock. At a boundary the mock does nothing, silently.
  - Arrivals from other people (UJ-3) are never announced, not even as an option.
- **Fix:** Announce toast text through one visually hidden status node, not the toast DOM, so action buttons are never read. Re-announce a coalesced toast at most once per second with its new count. Implement the reorder messages. Optionally add a "Announce queue changes from others" preference, off by default.

#### M11. Toasts can cover the Queue panel's controls, and there is no fast route to them
- **WCAG:** 2.4.11 Focus Not Obscured (Minimum) **(2.2)**, 2.4.1 Bypass Blocks
- **Location:** The house toast stack is `fixed top-4 right-4`, up to 384 px wide. The Queue panel is a fixed 320 px column on the right with its header and tablist at the top, so a sticky toast sits over the tabs and the close button. EXPERIENCE says toast actions are "keyboard-reachable in the toast region's tab order" but gives no way to get there.
- **Fix:** When the Queue panel is open, offset the stack to the left of it or below the tablist. Make the toast region a landmark (`role="region"`, `aria-label="Notifications"`) reachable with F6 (Electron app pane cycling) and document the key.

#### M12. The picker dialog does not announce its description or its time limit, and the mock does not trap focus
- **WCAG:** 1.3.1, 4.1.2, 2.4.3
- **Location:** The mock dialog has `aria-labelledby` but no `aria-describedby`. Focus goes straight to candidate 1, so "Nothing plays until you choose" and "Choose within 60 s" are never read. The mock also does not trap Tab: focus escapes to the page behind the `aria-modal` scrim. The spec requires a trap, so that part is a mock gap.
- **Fix:** Set `aria-describedby` to the lede plus a static "You have 60 seconds" (not the live countdown). Use a real focus trap, or Electron's native `<dialog>.showModal()`, so content behind the scrim is inert.

#### M13. `ContextMenu`: checked state is visual only, and danger items fail contrast
- **WCAG:** 4.1.2, 1.4.3
- **Location:** `ContextMenu.tsx` l.455. Checked items show a green `Check` (`#1db954`, 7.40:1, which is fine) inside a `role="menuitem"` with no `aria-checked`. `item.danger` applies `text-destructive` = **3.87:1** at 12 px.
- **Fix:** Use `role="menuitemcheckbox"`/`menuitemradio` with `aria-checked`. Draw danger items in foreground text with a destructive glyph, or with `hsl(0 80% 66%)` (6.00:1).

#### M14. `TrackRow`'s Add-to-queue button is invisible when it has keyboard focus
- **WCAG:** 2.4.7 Focus Visible
- **Location:** `TrackRow.tsx` l.325: `opacity-0 group-hover:opacity-100` with no `focus-visible:opacity-100`. The mock's `.more` gets this right (`.more:focus-visible { opacity: 1 }`). The spec's new hover-revealed grips and × also reveal on their own focus, which is correct; this item is only about the existing TrackRow button, because the spec extends `TrackRow`.
- **Fix:** Add `focus-visible:opacity-100` (and `group-focus-within:opacity-100` for every hover-revealed control in the row). Do the same for the shared-server open glyph and the track-list grips if they ever become focusable.

#### M15. Tabs: no roving tabindex and no Home/End, and a hovered drop target is not exposed
- **WCAG:** 2.1.1, 4.1.2 (APG conformance)
- **Location:** Mock `.tabs`. Both tabs are in the Tab sequence, and only Left/Right are handled. During a drag, the highlighted target tab (`.drop-target`) is shown visually only. That is acceptable for a pointer drag, but the keyboard path (H4) needs its own feedback.
- **Fix:** Give the unselected tab `tabindex=-1`, add Home and End, and keep automatic activation. A Tab press from the tablist should go to the tabpanel's first control.

### Low

#### L1. Target sizes pass 2.5.8 through the spacing exception but miss the AAA size
- **WCAG:** 2.5.8 Target Size (Minimum) **(2.2 AA)**, 2.5.5 Target Size (AAA, advisory)
- **Measured:**

| Target | Size | 2.5.8 | 2.5.5 |
|---|---|---|---|
| Buttons | 28 px tall | pass | fail |
| Row × | 22 × 22 | pass (spacing: 28 px centre to centre with the avatar) | fail |
| Grip | 14 × 22 | pass (rows 46 px apart) | fail |
| Output switch segments | ≈22 px tall, 2 px gap | pass (spacing) | fail |
| Toast dismiss | ≈16 × 16 | pass (≥24 px from Undo/View) | fail |
| Menu items | ≈29 px | pass | fail |

- **Fix:** Grow the × and grip *hit areas* to 24 × 24 with padding (the visual can stay the same) so they pass without relying on spacing, which a denser layout could break. Give the toast dismiss a 24 × 24 box.

#### L2. The reveal button's `aria-expanded` and `aria-controls` never mean anything
- **WCAG:** 4.1.2
- **Location:** EXPERIENCE Provider card and mock `#invite-reveal`. The button is `aria-expanded="false"` and `aria-controls="promo-cta"`, but the footer does not exist while the button does, and the button is removed on activation, so `true` is never exposed.
- **Fix:** Treat it as a plain button that reveals content and moves focus (already specified), and drop both attributes. Alternatively, keep the button in place and toggle `aria-expanded`.

#### L3. The mock's menu items read their reason as part of the name
Covered by H1's fix. Listed separately because the mock is the reference implementation.

#### L4. Reduced motion
- **WCAG:** 2.2.2 Pause, Stop, Hide; 2.3.3 (AAA, advisory)
- **Location:** EQ bars and the skeleton shimmer loop indefinitely and stop only under OS `prefers-reduced-motion`. In the mock under reduced motion, the sent marker never disappears, because `animation: none` with no re-render leaves it on screen forever. The spec ("the marker vanishes at 4 s") is correct.
- **Fix:** Remove the marker with a timer, not the animation end. Consider an in-app Reduce motion preference, so 2.2.2 does not depend on an OS setting.

#### L5. Outline button boundaries are faint, and button hierarchy depends on them
- **WCAG:** 1.4.11 (not a failure, because the label identifies the control)
- **Measured:** secondary hairline `fg @14%` against its fill = **1.40:1**. Primary `fg @32%` = **2.76:1**. Button text `hsl(0 0% 88%)` = 15.1:1, which passes. The only thing that tells primary from secondary is a border difference below 3:1 plus text at 88% vs 98%.
- **Fix:** Optional. Raise the primary border to `fg @40%` (≥3:1), or add weight to the primary label.

#### L6. The spec gives two different focus-return targets after the picker
- **Location:** EXPERIENCE says "Focus returns to the invoker" (dialog row and Accessibility Floor). UJ-1 says "Enter adds it … and returns focus to the row". For a drop-initiated pick the invoker is a drag, which has no focus target.
- **Fix:** One rule: the menu invoker for menu-initiated picks, the source row for drop-initiated picks (needs C2's focusable rows), and the tab otherwise.

#### L7. Loading and the More sheet
- When the skeleton resolves, the `aria-busy` panel fills silently. Consider "Voice channel queue loaded, {n} up next" in the status region, once per connection.
- In the narrow bar's More sheet (key-screens), opening does not move focus into the sheet, and the sheet is `role="group"` while acting as a popover. Escape-returns-focus is already correct. Move focus to the first radio on open, or make it a non-modal dialog with a label.

#### L8. Truncated channel names
The output switch segment truncates at 104 px. The full name lives in `title` and the accessible name, which is fine for screen readers. Sighted keyboard users get no tooltip on focus. Covered by M5's house tooltip.

#### L9. The mock's design notes contradict U5
The mock's "Sign-in expired" note says the tab's "mark dimmed", which contradicts U5 (the mark never encodes state). The code is correct: `badge(true)` ignores its argument. Fix the note so implementers do not copy the dimming.

---

## Color contrast check

Backgrounds: card `#0F0F0F`, bar `hsl(0 0% 3%)`, provider body `#0D0A0B`. Alpha is composited over the real background.

| Element | Foreground | Background | Ratio | Required | Pass? |
|---|---|---|---|---|---|
| Body / titles | `#FAFAFA` | card | 18.31 | 4.5 | ✅ |
| Row meta, card helper, notes, menu reasons | muted `#999` | card | 6.71 | 4.5 | ✅ |
| Card note / helper | muted | provider body | 6.91 | 4.5 | ✅ |
| Section labels "Now playing / Up next" | muted @80% | card | 4.68 | 4.5 | ✅ (narrow) |
| EmptyState hint, `.qempty`, Prefs `.sect` | muted @60% | card | 3.13 | 4.5 | ❌ |
| Unvouched readout | muted @45% | bar | 2.23 | 4.5 | ❌ |
| Stale row meta (row @60%) | muted @60% | card | 3.13 | 4.5 | ❌ |
| Stale Now Playing title (@60%) | primary @60% | card | 2.51 | 4.5 | ❌ |
| Card eyebrow (provider accent) | `hsl(335 82% 74%)` | provider body | 8.34 | 4.5 | ✅ |
| Problem eyebrow, countdown ≤10 s, delta outside | warning | card / body | 9.62 / 9.91 | 4.5 | ✅ |
| Now Playing title, tab underline | primary | card | 5.11 | 4.5 / 3 | ✅ |
| Picker **Play in** button text | white | primary | 3.74 | 4.5 | ❌ |
| Error toast body / danger menu item | destructive | card | 3.87 | 4.5 | ❌ |
| Outline button text | `hsl(0 0% 88%)` | black@35% over card | 15.06 | 4.5 | ✅ |
| Album audio chip (DESIGN) | primary | primary @15% | 4.41 | 4.5 | ❌ |
| Album audio chip (mock) | `hsl(350 90% 78%)` | primary @16% | 7.65 | 4.5 | ✅ |
| Music video chip (DESIGN) | warning | warning @15% | 7.42 | 4.5 | ✅ |
| Live chip (DESIGN) | muted | fg @7% | 5.71 | 4.5 | ✅ |
| Count badge | fg @80% | secondary | 11.23 | 4.5 | ✅ |
| Count badge during ack | primary | secondary | 4.79 | 4.5 | ✅ |
| Requester tooltip secondary line | muted | accent | 5.81 | 4.5 | ✅ |
| Disabled menu label (exempt) | fg @40% | card | 3.70 | n/a | exempt; reason line passes at 6.71 |
| Parked transport (exempt) | 40% | bar | 3.50 | n/a | exempt; reason must be exposed (M6) |
| Card EQ texture | white @22% | art | ≈1.98 | n/a | decorative, `aria-hidden` ✅ |
| Wordmark | `hsl(335 82% 65%)` | provider body | 6.27 | n/a | logotype, exempt; named "embeddable.music" ✅ |
| **Non-text** | | | | | |
| Focus ring (2 px primary) | primary | card / black | 5.11 / 5.61 | 3 | ✅ |
| Menu focus (mock accent bg) | accent | card | 1.16 | 3 | ❌ (H8) |
| Menu active (`ContextMenu` fg/10) | — | card | 1.28 | 3 | ❌ (H8) |
| Disabled item focus ring | border-hover | card | 2.07 | 3 | ❌ (H8) |
| Switch selected fill | accent | `hsl(0 0% 4%)` | 1.19 | 3 | ❌ (M2) |
| Grip glyph | muted | card | 6.71 | 3 | ✅ |
| Drop indicator line | primary | card | 5.11 | 3 | ✅ |
| Outline button border (secondary / primary) | fg @14% / @32% | fill | 1.40 / 2.76 | advisory | see L5 |

## Keyboard navigation (as specified → as mocked → as built)

| Element | Tab | Enter/Space | Escape | Arrows | Status |
|---|---|---|---|---|---|
| Track row | spec: undefined | play (built: mouse only) | — | — | ❌ C2 |
| Row context menu | Tab closes (mock ✅, built ❌) | activate (built: Enter only) | close + return (mock ✅, built: no return) | walk all incl. disabled (mock ✅, built: skips, visual only) | ❌ C1, H1 |
| Submenu | — | — | — | built: unreachable | ❌ C1 |
| Queue tabs | both tabbable | — | — | L/R auto-select ✅; no Home/End | M15 |
| Grip | stop on own rows | — | — | Alt+↑/↓ ✅; announcements spec'd, not mocked | M10, H4 |
| × remove | stop, revealed on focus ✅ | remove | — | — | H7 (focus after) |
| Requester avatar | stop ✅ | — | tooltip not dismissible | — | M4, M5 |
| Output switch | spec: radiogroup | select | — | L/R move+select (main mock: not implemented) | M1 |
| Provider card reveal | ✅ | reveals, focus → primary CTA ✅ | — | — | L2 |
| Match Candidates | focus → list ✅ | Enter confirms ✅ | cancel ✅ | ↑/↓ change pick ✅ | H3, M12 (trap, describe) |
| Toast actions | far end of DOM | ✅ | — | — | H2, M11 |
| Mirrored transport/slider | spec: focusable `aria-disabled` | swallowed | — | — | M6 |

**Keyboard paths for drag operations** (asked about in the brief):

- *Add to Voice channel* (drag onto tab): Play in menu item. ✅ in spec, but blocked today by C1 and C2.
- *Add into a position*: no direct path. The spec appends and then reorders. A member ends up with the same permutation by appending and pressing Alt+↑ within their own slots. A mod needs N steps. H4 proposes menu positions.
- *Voice row → Your queue*: "Add to queue" in the row menu (mock ✅). Needs a focusable row (C2).
- *Reorder*: Alt+↑/↓ on the grip ✅. There is no pointer alternative (H4, 2.2).

## Screen reader (predicted)

| Element | Announced as | Issue |
|---|---|---|
| Voice channel tab | "Voice channel, 4 upcoming, tab, selected" | ✅ (badge is `aria-hidden`, name from `aria-label`) |
| Play in item (disabled) | mock: "Play in voice channel Join a voice channel in…, dimmed" + same description | double read (H1) |
| Requester avatar | possibly nothing / "clickable" | `aria-label` on a generic `span` (M4) |
| Channel segment | "victory hand katakana middle dot fullwidth v…" (varies) | M3 |
| Coalesced toast update | entire toast + "View Dismiss" re-read | M10 |
| Error toast | "status: embeddable.music got disconnected…" (polite) | ✅ politeness; contrast H5 |
| Picker open | "Which “Neon Grave” should play in …, dialog; Neon Grave, radio, checked, 1 of 3" | lede and time limit not read (M12) |
| Provider card | `article` labelled by the headline; art `aria-hidden`; wordmark `role=img` | ✅ |
| Problem eyebrow | "⚠ CAN'T JOIN …" as text plus an `aria-hidden` triangle | ✅ not color-only |

## Verified as passing (no action)

- Problem states use icon + text + warning color. Candidate deltas use ✓ + color. Kind chips use text labels. The provider mark is monochrome `currentColor` and never encodes state (U5). The selected tab has an underline shape as well as color. Now Playing has a section label, rose title and EQ.
- Instruction copy (card helper and notes, menu reasons, empty hint per DESIGN) at full muted-foreground: 6.71–6.91:1.
- Eyebrow pink 8.34:1. Warning 9.6–9.9:1. Primary on card 5.11:1. DESIGN's stated targets are accurate (fg 18.3 vs stated 17, muted 6.71, @80 4.68, @60 3.13).
- The reduced-motion list covers every animation in the spec. The mock's `@media (prefers-reduced-motion)` covers eq, arrive, ack, sent, spin, skeleton and card reveal.
- Grips and × are revealed on their own `:focus-visible` (focus parity with hover). The mock's ⋯ button and the shared-server open glyph also reveal on focus.
- The tablist, tab and tabpanel wiring, `aria-selected`, `aria-busy` on the skeleton, and `aria-labelledby` on the tabpanel are correct in the mock.
- The dialog opens with focus on the list (D39), arrows change the pick, Enter confirms, Escape cancels with a "Nothing was queued." status, and focus returns.
- Disabled 40% labels are exempt from 1.4.3. Their reason lines are readable at 6.71:1.

## Priority fixes

1. **C1 + H1 + H8: rebuild `ContextMenu`'s keyboard and AT model.** Every keyboard and SR parity path in the spec runs through this menu. Without it, Play in, Remove, the disabled reasons and the FR-26 actions are mouse-only.
2. **C2: define a focusable row model** for track lists and both queue tabs, with Shift+F10 / Menu key wired to the row menu.
3. **H2 + H3: fix the time limits.** Pause toasts on hover/focus, never arm decision toasts, give Undo a shortcut, and add a picker "More time" with a warning at ≥20 s.
4. **H5 + H6 + M7: fix the four text-contrast failures in key places** (error toast body, picker Play button, Album audio chip, and stale dimming in M8).
5. **H4: add Move up/down/to top to the row menu**, which gives 2.5.7 conformance and positioned-add parity together.
6. **H7 + M1: write a focus-continuity rule into EXPERIENCE** and drop the "focus moves to the other segment" rule from A8.3.
