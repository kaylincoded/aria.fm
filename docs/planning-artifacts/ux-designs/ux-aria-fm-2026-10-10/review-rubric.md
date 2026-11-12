# Spine Pair Review — aria.fm External Live Queues

## Overall verdict
Mechanically the pair is clean. All 82 `{token}` references resolve, every `sources` path exists, and the DESIGN.md section order is canonical. A consumer can build the connected path, the Play in menu, the picker and the output switch straight from the spines. The pair is still not a safe extraction contract. The promoted mock is an older copy than the one the spines describe. The PRD and A7 still say "Up next" tab, "tab hidden" when signed out, and different card copy, while the spines claim to take both verbatim. Four card variants have no eyebrow or headline. Some FR-11 and FR-2 row and card content was dropped without a logged decision. Fix those, plus the contrast of the one filled button, before architecture and stories pull from these files.

## 1. Flow coverage — adequate
Checked UJ-1 to UJ-3 (PRD §2.3, names verbatim) and the new UJ-4 (OQ-7 assumption). Each has a named protagonist, numbered steps and a marked climax. UJ-1, UJ-2 and UJ-4 have failure paths, and UJ-3 has its isolation edge case.
### Findings
- **medium** An add enters Mirrored Playback while "She stays on Your queue" (UJ-1 step 3). FR-13 requires the output switch to be on the channel for mirroring, and the Output switch row says the channel segment selects the Voice channel tab. Nothing says whether an add moves the switch, or that it does so without selecting the tab (EXPERIENCE Key Flows UJ-1 §3; Interaction Primitives "Local playback on add"; PRD EC-42 is deferred). *Fix:* state that a successful add sets the switch to the channel segment without changing the selected tab (D28). Alternatively, state that the add leaves the switch alone, and say how FR-6's Mirrored Playback then begins.
- **medium** The UJ-4 failure path says "Sign-in cancelled in the browser: nothing changes". But "Signing in with Discord…" is a sticky spinner toast with no timeout or cancel, and the app cannot generally detect a browser that was abandoned. The path also doesn't cover landing in busy elsewhere, not permitted or at capacity after sign-in (EXPERIENCE UJ-4; Voice and Tone "Sign-in toasts"). *Fix:* give the sign-in toast a cancel action and/or a timeout with copy, and add one line covering a non-connected, non-idle sub-state after sign-in (no toast prompt; the card for that state).
- **low** PRD UJ-3's slider beat ("drags the progress slider; the cursor shows not allowed") is moved to UJ-1 step 4. That's harmless, but UJ-3 no longer traces it (EXPERIENCE UJ-3). *Fix:* add a half-line to UJ-3 or note the move.
- **low** The UJ-1 failure path says Enter "returns focus to the row". The Match Candidates row says "Focus returns to the invoker" (EXPERIENCE UJ-1 failure path vs Component Patterns). *Fix:* use "the invoker" in both.

## 2. Token completeness — adequate
Checked every frontmatter token and all 77 DESIGN / 5 EXPERIENCE `{…}` references (all resolve). All aria.fm colors are hex and match `globals.css`. The app is dark-only, so light/dark pairs don't apply. I recomputed the stated contrast targets: foreground is 18.4:1 (stated 17:1), muted 6.7:1, muted@80% 4.7:1, primary 5.1:1 and warning 9.6:1.
### Findings
- **high** The one filled button, **Play in {channel}** (`{components.button-playback}`), is `#FFFFFF` on `#EB4763`, which is **3.7:1** at 12 px / 500. That fails WCAG AA 4.5:1, which the Accessibility Floor claims for all new surfaces. The Colors contrast list omits this combination (DESIGN Colors "Contrast targets"; Components → Buttons). *Fix:* state the pair and resolve it, with a dark `primary-foreground` on rose or a darker rose fill for this button. Text size alone can't qualify as large.
- **medium** The Album audio chip is `{colors.primary}` on primary@15% over card, **4.4:1** at 10 px. That's just under AA (`components.kind-chip-album-audio`). *Fix:* raise the text lightness or drop the tint to about 10%, and add it to the contrast list.
- **medium** Stale rows at 60% drop row-meta to about **3.1:1**, and the stale "unvouched" readout (`text-muted-foreground/45`) is about **2.3:1**. Both still carry information while stale (DESIGN Components → Voice channel queue row "Stale"; Now-playing bar "Time readout"). *Fix:* dim artwork and grips but keep text at or above 4.5:1, or state an explicit exemption with the reason.
- **medium** Focus indication is unspecified. `{colors.ring}` is defined but never referenced, and the many controls that appear only on hover or focus (grip, ×, avatar, server rows, candidate rows, switch segments) have no focus-visible spec. *Fix:* add a focus-ring rule to Elevation or Components that references `{colors.ring}`, with offset and radius per shape.
- **low** Some provider-card values aren't spec-typed: `'#502B3A @ 55%'` and the shadow string. Alpha is written as `@ n%` prose throughout `components`, and `motion` and typography `class` keys are extensions (DESIGN frontmatter). *Fix:* give alpha a stated convention (e.g. `color-mix` or 8-digit hex) in one line, and keep provider values in a clearly marked `provider-defaults` block.
- **low** Several tokens are never referenced: `popover`, `border-hover`, `primary-hover`, `on-artwork`, `typography.toast`, `spacing.avatar-row`. Prose uses a literal "22 px" where `{spacing.avatar-row}` exists. *Fix:* reference them or drop them.
- **low** No contrast targets are stated on the provider body tint `#0D0A0B`. They pass when computed: eyebrow 8.3:1, lede@72% 9.9:1, muted 6.9:1. The `[ASSUMPTION]` fallback palette is unverified. *Fix:* add a single line under Colors.

## 3. Component coverage — adequate
DESIGN.Components has 12 component headings with sub-parts. EXPERIENCE Component Patterns has 17 rows. Names match across the pair, except for the items below.
### Findings
- **high** The play-time failure inline notice ("Couldn't play {track} added by {Requester}", above Up next until the next track change) appears only as a State Patterns cell. It has no DESIGN visual spec and no Component Patterns row covering dismissal, live-region announcement, or coexistence with the stale strip (EXPERIENCE State Patterns "Play-time failure"). *Fix:* add a DESIGN entry (glyph, color, placement) and a behavior row.
- **high** The Voice channel queue row omits two FR-11 testable consequences: per-entry **duration**, and the **"Former member"** label with default avatar for a Requester who left. No decision drops either (DESIGN Components → Voice channel queue row; EXPERIENCE Component Patterns). *Fix:* add a duration readout to the end cluster and the Former member variant, or log a U-decision plus a PRD change if the drop is intended.
- **medium** No keyboard model for the row list. Each upcoming row has up to three focus stops (grip, ×, avatar), all "invisible until hover or focus". No list semantics, tab order or roving-focus pattern is given (EXPERIENCE Accessibility Floor "Rows"). *Fix:* specify list/listitem semantics and either a roving tabindex per row or a stated tab order, plus reveal-on-`:focus-within`.
- **medium** Plain empty state and the stale strip have DESIGN specs but no Component Patterns behavior rows (announcement role, transitions in and out, interplay with the badge). *Fix:* add two rows.

## 4. State coverage — adequate
Walked the Voice channel tab (25-row State Patterns table), the provider card, track lists, menus, the bar and switch, the picker, toasts, Preferences and the OS media surface. Coverage of sub-states and reason codes is thorough.
### Findings
- **high** Four card variants have eyebrow and headline marked "owed": busy elsewhere, at capacity, bot unreachable and source unavailable. NFR-2 and FR-10 require distinct copy per state, and the mock has none of them, so a story cannot be written (DESIGN Provider card table, last row; EXPERIENCE State Patterns). *Fix:* design the four variants (eyebrow, headline, icon or none, note or none) before handoff.
- **high** The no-session card variants omit the **signed-in Discord avatar and name**. FR-2 and A7.3 require them "so a user on the wrong account can tell" (DESIGN Provider card table rows 2–3; EXPERIENCE State Patterns "No Voice Session"). *Fix:* add an account line to those variants, or log a decision to move it to Preferences only, and update FR-2.
- **medium** The loading skeleton has no exit if the first snapshot never arrives or the fetch fails (EXPERIENCE Component Patterns "Loading skeleton"). *Fix:* name the timeout and the state it falls to (stale strip or `provider_down` card).
- **medium** The shared-server list has no bound: no maximum count, overflow or scroll behavior, or ordering for a user in many servers. The Play in reason "Join a voice channel in {server} or {server}" has no rule for three or more servers (DESIGN Provider card "Shared-server rows"; EXPERIENCE Voice and Tone). *Fix:* cap the visible rows with "+{k} more", and define list joining for the reason line.
- **low** FR-26's "no streaming provider signed in" reason copy is absent from the spines. *Fix:* add it to the local-actions row.
- **low** "Disconnected (rejoin failure)" is treated as its own Play in-enabled state, but FR-4 enables only connected and idle. *Fix:* state that disconnected is the idle sub-state showing a sticky card.
- **low** Match Candidates has no rule for a long candidate list (maximum count or scroll). *Fix:* add a single line.

## 5. Visual reference coverage — thin
Files: `mockups/live-queue-ux.html`, `imports/voice-channel-mockups-v20.html` and, under `.working/`, `live-queue-ux-v21.html` and `key-screens-extra.html`. Each spine links the mock once, at the top. "Spines win" is stated in both files.
### Findings
- **high** The **promoted mock is stale.** `.working/live-queue-ux-v21.html` was edited at 01:01, after promotion (00:53) and after both spines (00:56 and 00:58), and the two copies differ by 68 lines. The promoted copy still carries v21 design notes that contradict the spines: "Signed out… No Voice channel tab" (vs D46/U15), and expired "mark dimmed" with a toast (vs U5/U29). It also has dead `.invite` and `.shared` styles, a scrim at .62 (spec 75%) and a dialog title at 15 px (`{typography.dialog-title}` = 14 px). *Fix:* re-promote the final working copy to `mockups/` and log it (U38).
- **medium** DESIGN says the mock's scenario switcher "covers every Voice channel tab state". It has 8 scenarios, and none covers busy elsewhere, at capacity, unreachable, source unavailable, stale or play-failed (DESIGN intro line). *Fix:* correct the claim, or add the scenarios once the owed variants exist.
- **medium** `.working/key-screens-extra.html` (U36) holds the Preferences Discord row in three states and the narrow bar's More sheet. It is referenced by neither spine and wasn't promoted, yet it is the only rendering of the < md output switch and the Preferences row. It also says "Preferences → Account" where EXPERIENCE IA says "Preferences → Providers". *Fix:* promote it, link it from Responsive & Platform and the IA Preferences row, and pick one name.
- **low** `imports/voice-channel-mockups-v20.html` appears only in `sources`. It is never linked inline or marked as superseded. *Fix:* add a single line saying it is the historical PRD-phase mock, superseded by the promoted mock.
- **low** The references are unspecific: no section points at the scenario that illustrates it (for example Provider card → "Not in a voice channel (bot in 2 of your servers)"). The spines-win rule appears twice where once is the convention. *Fix:* add scenario names inline in Provider card, State Patterns and Drag rules.

## 6. Bloat & overspecification — adequate
### Findings
- **medium** Rendered copy lives in three places: A7, EXPERIENCE "Copy this spine owns", and DESIGN's provider-card variant table (eyebrows, headlines, ledes). A consumer has to merge all three, and the visual spine owns strings. *Fix:* move the card copy into EXPERIENCE (or a single copy table there), and leave DESIGN's table with only visual differences between variants (eyebrow color, icon, ending type).
- **low** The provider art header is specified to the pixel (68 px mark, 4 px nudge, 22% white EQ, ≤ 23 px, bell envelope), but the art is a provider asset aria.fm "never draws" (DESIGN Provider card "Art header"). *Fix:* keep the slot spec (height, fit, `aria-hidden`), and move the art brief to the provider asset or SDK manifest docs.

## 7. Inheritance discipline — thin
### Findings
- **high** **"Your queue" renames a PRD glossary term.** Foundation claims the glossary is used "verbatim" and says the rename was "adopted by PRD D49". D49 is the track-list grip decision and mentions "Your queue" only in passing. PRD §3 ("'Up next' tab"), FR-4, FR-13 ("selects 'Up next'"), FR-23, FR-26, A8.1 ("'Up next' rows") and §6.1 still name the tab "Up next" (EXPERIENCE Foundation "Vocabulary"). *Fix:* log a PRD decision (D51) updating the glossary, those FRs and A8.1, or cite U3 as the source and flag the PRD as pending.
- **high** **Unlisted overrides of A7 and the PRD.** EXPERIENCE says "Rendered copy comes from addendum A7 by code", but the spines replace A7 in several places:
  - A7.1 Signed out "tab hidden" (and PRD FR-1 "Signing out hides the Voice channel tab") vs D46.
  - A7.1 Idle "Nothing playing in {channel}" / "…will join the channel." vs the card's "Start the music" / "…will join {channel}."
  - A7.1 Not permitted and No Voice Session titles and ledes vs the card.
  - A7.3 helper copy and role gating vs D47/U16.

  A story built from A7 ships the wrong strings. *Fix:* add an "Overrides A7" table to EXPERIENCE (key → new string → decision), and update A7.1, A7.3 and FR-1.
- **medium** The set of states where Play in is enabled (connected, idle, disconnected, signed out) and the set where drops are accepted (connected, idle, disconnected) exceed FR-4 ("enabled only in the connected and idle sub-states") and FR-23. Signed out is flagged as an OQ-7 assumption; disconnected is not flagged (EXPERIENCE Component Patterns "Play in menu item"; Drag rules, last rows). *Fix:* flag it, or map disconnected to idle explicitly (see State coverage).
- **low** The `item.not_owner` copy has drifted. Spines and mock: "Only the person who added it, or a mod, can remove it." A7.2: "…added it or a mod can remove it." The A7.2 move variant ("…can move it.") is absent from the spines. *Fix:* pick one punctuation, update whichever source loses, and add the move string.
- **low** FR-11's "Picked from candidates" chip is shortened to "Picked" (flagged `[ASSUMPTION]`). If accepted, FR-11 needs the matching change.

## 8. Shape fit — strong
The DESIGN.md sections are in canonical order. All EXPERIENCE required defaults are present, and Responsive & Platform is present (multi-width bar). No invented sections.
### Findings
- **low** There is no Inspiration & Anti-patterns section, though the log records clear rejects: the Discord-widget look, saturated avatar discs and then avatars removed from the art (U19–U20), the live dot (D26), and solid white and full-width buttons (U24/U27). They are currently scattered across Brand & Style and Do's and Don'ts. *Fix:* add a five-line anti-patterns list, or state why the section is dropped.

## Mechanical notes
- References: all 77 DESIGN and 5 EXPERIENCE `{…}` paths resolve, and `{design_ref}` resolves to EXPERIENCE frontmatter. All `sources` paths exist, including the PRD `.decision-log.md`. No Mermaid diagrams.
- Name inconsistencies:
  - "Preferences → Providers" (EXPERIENCE IA) vs "Preferences → Account" (key screens).
  - Glossary "**this device**" vs spine "*This device*".
  - "Your queue" vs the PRD "Up next" tab (see 7).
  - Mock version: DESIGN and EXPERIENCE say "v31", the promoted mock's eyebrow says "UX mock v21", and the working copy says "UX mock (final)".
- Stated vs computed contrast: foreground on card is 18.4:1, not 17:1 (understated, harmless). "@60% ≈ 3.1:1" is confirmed (3.14:1).
- Frontmatter: DESIGN has name, description, status, updated, scope, inherits and sources. EXPERIENCE has name, status, updated, design_ref, scope and sources (no `description`, which is optional).
- Decision log: U3 lists the rejoin copy, then U6, U7 and U30 supersede it in turn. The spines use the U30 final, correctly. U13's role-split helper and U10's full-width buttons are superseded by U16 and U24 respectively, and the spines follow the supersessions.
