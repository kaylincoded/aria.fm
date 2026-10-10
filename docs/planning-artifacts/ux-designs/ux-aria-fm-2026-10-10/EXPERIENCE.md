---
name: aria.fm — External Live Queues
status: final
updated: 2026-10-10
design_ref: ./DESIGN.md
scope: Behavior, copy, states, interactions and journeys for the Voice channel tab and its provider card, Play in voice channel, row menus and reorder, track-list drag, Mirrored Playback and the output switch, Match Candidates, and toasts.
sources:
  - ../../prds/prd-aria.fm-2026-10-09/prd.md
  - ../../prds/prd-aria.fm-2026-10-09/addendum.md
  - ../../prds/prd-aria.fm-2026-10-09/.decision-log.md
  - ./.decision-log.md
  - ./review-rubric.md
  - ./review-accessibility.md
  - ./DESIGN.md
  - ./mockups/live-queue-ux.html
  - ./imports/voice-channel-mockups-v20.html
---

# External Live Queues — Experience

Visual reference: [`mockups/live-queue-ux.html`](./mockups/live-queue-ux.html) (scenarios, a member/mod switch, a panel toggle for track-list drag) and [`mockups/key-screens.html`](./mockups/key-screens.html) (Preferences row, narrow bar). Precedence over the mocks: `{design_ref}`.

## Foundation

- **Form factor:** desktop Electron app (Linux, macOS, Windows), mouse and keyboard first.
- **UI system:** the existing aria.fm design system (`frontend/src/globals.css` `@theme`). `{design_ref}` owns visuals; this file owns behavior and copy. The feature extends, not replaces, `QueuePanel`, `TrackRow`, `ContextMenu`, `EmptyState`, `Toast` and `NowPlayingBar`; four of them need fixes before it can meet its floor (Component prerequisites).
- **Boundary:** every provider noun (names, URLs, fix steps, mark, wordmark, art) is provider data in aria.fm-owned templates (PRD FR-20). Copy is shown *rendered*.
- **Vocabulary:** PRD §3 glossary, verbatim: Session Bot, Voice Session (connected / idle / not permitted / busy elsewhere / at capacity), Live Queue, Queue Entry, Requester, Song Match, Match Candidate, Mirrored Playback, output switch, Voice channel tab, **Your queue** tab (U40, PRD D51). Both tabs use the sections **Now playing** and **Up next ({n})**. The **provider card** is the one adaptive card that fills the Voice channel tab in every non-connected state (U26, U29). **Disconnected** (rejoin failure) is the idle sub-state with its own card, not a sixth sub-state.
- **Copy source of truth:** this file (PRD D53). Addendum A7 points here; on conflict, this file wins.

## Information Architecture

| Surface | Reached from | Shows |
|---|---|---|
| Queue panel → **Your queue** tab | Bar Queue button; output switch *This device* | Local Now playing + Up next |
| Queue panel → **Voice channel** tab | Tab click; output switch channel segment; toast **View** | Connected: channel header row, Now playing, Up next. Otherwise: the provider card |
| Track lists | Navigation | Rows; grips while the Queue panel is open (U33) |
| Track menus (track lists, both tabs, bar) | Right-click / ⋯ / Shift+F10 | Addendum A8.1 |
| Now-playing bar | Always | Local playback or Mirrored Playback |
| Match Candidates dialog | An add with no confirmed Song Match | Ranked candidates |
| Toasts | Adds, removals, sign-in, session events | Status + optional action |
| Preferences → **Plugins** ([key screens](./mockups/key-screens.html)) | Settings | The embeddable.music plugin card: Discord sign-in/out, account, scopes (FR-1, U46, U47) |
| OS media surface | System | Mirrored track while mirroring (OQ-6) |

The Voice channel tab is present whenever the Discord provider is enabled (U15, D46). Only the output switch, **View**, a click, or sign-in from its own card selects it; an add never does (D28).

## Voice and Tone

House voice: plain, short, low-key. Additional rules:

| Rule | Do | Don't |
|---|---|---|
| **Name the room, not the feature** (D16) | "Play in ✌️・ｖｉｂｉｎｇ" | "Send to voice channel", "Add to Discord" |
| **Buttons carry the action only** (D21) | Button "Add embeddable.music to a server"; who-can in the helper | "Add to a server you admin" |
| **Product names in full** (NFR-7) | "embeddable.music", "aria.fm"; "the bot" only once embeddable.music is named on the surface, wordmark included (U16) | "aria", "embeddable.bot" |
| **Say who and why, never just no** | "Only the person who added it, or a mod, can remove it." | "Not allowed", a silently hidden item |
| **Never suggest what doesn't exist** (D30) | "Join a voice channel in a server that has embeddable.music." | "Type /play to start" in a server without the bot |
| **State the outcome when nothing happened** | "Nothing was queued." | Closing a dialog silently |
| **Say which system it happened to, in user terms** (U7, U30) | "embeddable.music got disconnected from {channel}…" | "restarted and couldn't rejoin" |
| **Curly quotes around titles; ellipsis character for in-progress** | "“Ribs” added to ✌️・ｖｉｂｉｎｇ", "Finding the song…" | Straight quotes, "..." |
| **No apology, no exclamation in status or error copy.** "Listen with your friends!" is the one promotional line (U9). | "Can't reach embeddable.music right now." | "Oops! Something went wrong 😢" |

### Provider card copy

[wordmark] = the inline wordmark image, named "embeddable.music". Visual differences per variant: `{design_ref}` Components → Provider card.

| Variant | Eyebrow | Headline | Lede | Ending |
|---|---|---|---|---|
| Signed out | FOR DISCORD | Listen with your friends! | "aria.fm is built with first-class support for the [wordmark] bot for Discord." Perks: "Queue songs from your own library" · "See who queued each song" · "Follow along with what’s playing" | Helper "Sign in with Discord to see your voice channel's queue and add to it." + **Sign in with Discord** |
| No session, no shared servers | FOR DISCORD | Listen with your friends! | Same lede, account line, perks | **Add bot to server** → helper "To get started, add the bot to a server you own or have admin privileges to, or copy an invite link to share with your server's administrator." + **Add embeddable.music to a server** · **Copy invite link** |
| No session, shared servers | IN {n} OF YOUR SERVERS | Jump into a voice channel | "[wordmark] is already in your servers. Join a voice channel in one of them and its queue shows up right here." Account line, server rows | **Add to another server** → helper "Add embeddable.music to another server you own or have admin privileges to, or copy an invite link to share with that server's administrator." + the same two buttons |
| Idle | READY IN {channel} | Start the music | "Play something and [wordmark] will join {channel}." | Note "Right-click any song and choose **Play in {channel}**, or drag it onto this tab." |
| Not permitted | CAN'T JOIN {channel} | It needs permission to join | "[wordmark] doesn't have permission to connect to {channel}." | Note, may-fix-channel (provider-supplied): "You can fix this. In Discord, open Edit Channel, then Permissions, and allow embeddable.music to Connect and Speak." Otherwise: "A server admin needs to allow embeddable.music to Connect and Speak in this channel." |
| Sign-in expired | SIGN-IN EXPIRED | Sign in to keep listening together | "Your Discord sign-in has expired. Sign in again to use the [wordmark] bot from aria.fm." | **Sign in with Discord** |
| Disconnected | DISCONNECTED | The queue was cleared | "[wordmark] got disconnected from {channel}, and the queue was cleared." | Note "Play something to start a new queue." |
| Busy elsewhere | PLAYING ELSEWHERE | It's in another channel | "[wordmark] is playing in another voice channel in this server." | — |
| At capacity | FULLY BOOKED | Try again in a few minutes | "[wordmark] is at capacity right now. Try again in a few minutes." | — |
| Unreachable | OFFLINE | Can't connect right now | "Can't reach [wordmark] right now." | — |
| Source unavailable | PAUSED | Songs can't play right now | "Playback in voice channels is unavailable right now." | — |

The last four rows' eyebrows and headlines are a second draft under review [ASSUMPTION: U39 copy, pending owner review, aria.fm-71wp.1].

**Account line** (no-session variants, FR-2): "Signed in as {avatar} {display name}" + **Switch account**.

### Other copy

- **Play in reasons:** no session `session.none` "Join a voice channel in a server that has embeddable.music."; shared servers "Join a voice channel in {A}." / "…in {A} or {B}." / "…in {A}, {B} or {k} other servers." (alphabetical, as the rows); expired "Your Discord sign-in has expired."; not permitted "embeddable.music doesn't have permission to join this channel." + "Allow it to Connect and Speak in the channel's permissions." (may fix) or "A server admin needs to allow it."; busy, capacity, unreachable, source unavailable: the A7.2 sentence for the code; non-music "Only songs can be played in a voice channel."
- **Ownership:** remove "Only the person who added it, or a mod, can remove it."; move "Only the person who added it, or a mod, can move it." (`item.not_owner`).
- **Move boundaries:** "Can't move further up." / "Can't move further down." [ASSUMPTION], shared by the menu reason and the keyboard announcement.
- **Local actions (FR-26):** "Finding it on {streaming provider}…"; "Not found on {streaming provider}."; none signed in "Sign in to a streaming provider in Preferences to use this." [ASSUMPTION].
- **Requester tooltip:** "Added by {name}" / "via aria.fm" or "via {platform}".
- **Play-failure notice:** "Couldn't play “{track}” added by {Requester}."
- **Undo toast:** "Removed “{track}”" + **Undo** [ASSUMPTION: U3 Undo copy, not yet reacted to].
- **Sign-in toasts:** "Signing in with Discord…" (sticky, spinner, **Cancel**), then "You're in {channel}. Play it there?" + **Play** (sticky).
- **Copy invite toast:** "Invite link copied. Send it to a server admin, or post it where one will see it."
- **Picker:** title "Which “{title}” should play in {channel}?"; lede "We couldn't confirm the album version, so you get to pick. Nothing plays until you choose."; known-duration strip "From your library · {album}" and "Length **4:00**"; footer "Best match first · duration difference vs. {length}".
- **Announcements:** reorder "Moved to position {n} of {total}."; first load "Voice channel queue loaded, {n} up next."; emptied by someone else "Up next is empty."; output switch "Playing in {channel}." / "Playing on this device."; removal "Removed “{track}”. Undo with Control+Z." [ASSUMPTION: shortcut].

## Component Patterns

Visual specs: `{design_ref}` Components. Names match.

| Component | Behavioral rules |
|---|---|
| **Queue panel tab bar** | Keys: Accessibility Floor. Label constant (D26). Count badge: upcoming entries, connected only, hidden at 0 and while loading, "99+" above 99, adds "{n} upcoming" to the tab's name [ASSUMPTION: house badge]. Each add: one ack pulse + badge increment. |
| **Loading skeleton** | Until the first snapshot; `aria-busy`; no badge; list drops refused, tab drops append. No snapshot in 5 s → stale strip (FR-14); failed fetch → unreachable card. Loaded: one announcement. |
| **Stale strip** | On `stream.stale` until the next heartbeat. Announced once, on entry. Badge keeps its count. |
| **Channel header row** | Connected only. A `button` with `aria-expanded` toggling the name list (hover also shows it). "{n} in channel" counts non-bot members; the list shows server display names only [ASSUMPTION: OQ-5 presence stack]. Session-cached (NFR-3). |
| **Voice channel queue row** | Order = the Session Bot's. Enter does nothing locally (FR-12 [ASSUMPTION] carried). Avatar: focusable `role="img"` named "Added by {name}, via {origin}", tooltip on hover and focus; a Former member reads "Added by Former member". Grip and × only where the capability is yes (D37), never while stale. × removes immediately with Undo; a refusal restores the row with the reason. "Picked" chip for every viewer, named "Picked from candidates" via hidden text. |
| **Pending entry** | Requester only, at the targeted slot, until the entry lands, the picker opens or `match.none`. Not draggable or removable [ASSUMPTION]. |
| **Play-failure notice** | On `play.failed`; lifetime and toast fallback per State Patterns. No dismiss; announced once. Below the stale strip if both show. |
| **Plain empty state** | Connected, empty. Replaces the list in place; announced when someone else emptied it. |
| **Sent marker** | On the source row of any add, removed by a 4 s timer, not the animation end, so it clears under reduced motion too. The row never moves. Not announced; the add toast covers it. |
| **Track-list grip, drop indicator** | Grips and dragging **only while the Queue panel is open** (U33, D49). The indicator shows only where a drop lands exactly; otherwise the list end. Re-evaluated on every pointer move and Voice Session change. |
| **Provider card** | Never alongside queue rows. **Reveal:** a plain button (no `aria-expanded`) that swaps itself for the CTA footer for every role (U17, D47) and focuses **Add embeddable.music to a server**; resets on state change. Add opens the install URL; Copy copies and toasts. **Sign in with Discord** starts sign-in (FR-1), then skeleton, then queue, tab still selected. **Switch account** restarts sign-in with the account chooser; the current account holds until the new one completes. |
| **Shared-server row** | OAuth `guilds` ∩ bot servers (D48), alphabetical. Button "Open {server} in Discord". Beyond 4, "+{k} more servers" expands in place and focuses the fifth row [ASSUMPTION: cap of 4]. |
| **Play in menu item** | Per A8.1 whenever the provider is enabled; never on Voice channel rows. **Enabled** while connected or idle (disconnected included) and, signed out, as the sign-in entry [ASSUMPTION: OQ-7]. Otherwise disabled with the state's reason. |
| **Remove from {channel} item** | Upcoming Voice channel rows; disabled with `item.not_owner` where not allowed. |
| **Move up · Move down · Move to top** | Every upcoming row, both tabs (A8.1). Your queue and Voice channel mods: anywhere below Now Playing. Member, own entry: previous/next own slot; **Move to top** = earliest own slot (D29). Member, others' entry: disabled, `item.not_owner`. At a boundary: disabled with the boundary reason. Same permutation as a drag; result announced. |
| **Local actions** (FR-26) | Disabled while re-resolving, then enabled or disabled with a reason. Never enabled-then-fails. |
| **Match Candidates dialog** | Modal, one at a time; later pickers queue behind it. Candidate 1 selected, **focus on the list** (D39). ↑/↓ change; Enter or **Play in {channel}** confirms; Cancel = Escape = "Nothing was queued." **No time limit** (U42): it waits for a choice, a cancel, or leaving the channel ("You left {channel}; nothing was added"). Background inert. A positioned drop's slot survives it (U34). |
| **Mirrored Playback bar** | While connected + playing + switch on channel + local paused/idle (FR-13); track changes within 1 s. Transport buttons and the `role="slider"` are focusable, `aria-disabled`, name = action, description = `control.external`; slider `aria-valuetext` "{position} of {duration}, controlled in Discord"; Space/Enter do nothing. A global play/pause shortcut does nothing while mirroring [ASSUMPTION]. |
| **Output switch** | Connected only. `radiogroup` "Play through"; radios "This device (local playback)" and the channel. APG radio keys; **focus stays on the chosen option**; outcome announced. *This device*: resume local, exit Mirrored Playback, select Your queue (idle if nothing to resume). Channel: pause local audio immediately, mirror, select the Voice channel tab (D18). Starting local playback any other way exits Mirrored Playback and selects *This device*. |
| **Toasts** | `region` "Notifications", reachable with F6. **View** only while the Voice channel tab isn't showing; opens the panel and selects it; selecting the tab strips View from live toasts. **Undo** about 5 s (D40). Adds within ~4 s per channel update one toast. Identical toasts dedupe. No toast for sign-in expiry (U29). Timing: Accessibility Floor. |

## State Patterns

"Tab" = Voice channel tab body (copy: Provider card copy). "Play in" = menu item.

| State | Tab | Play in | Bar / switch | Toast | Code |
|---|---|---|---|---|---|
| **Signed out** | Card (U15, D46) | Enabled, "Play in voice channel"; signs in, then confirms the channel (UJ-4) [ASSUMPTION: OQ-7] | Local only | Sign-in toasts | — |
| **Grant expired / revoked** | Card | Disabled | No switch | None (U29) | — |
| **No Voice Session** (with or without shared servers, D48) | Card | Disabled, "Play in voice channel"; names shared servers if any | No switch | — | `session.none` |
| **Loading** | Skeleton, no badge | Enabled | Switch shown | — | — |
| **Idle** | Card | **Enabled**; add runs the matcher *then* summons | No switch | "embeddable.music joined {channel} and is playing “{track}”" + View | `session.agent_idle` |
| **Disconnected** (idle after a failed rejoin) | Card until the next add, which summons [ASSUMPTION: lifetime] | Enabled | Switch disappears | Once, error: the lede | `session.rejoin_failed` |
| **Not permitted** (gated: OQ-9), **busy elsewhere** (never names the channel), **at capacity**, **bot unreachable**, **source unavailable** | Card | Disabled + the code's reason (unreachable: [ASSUMPTION]) | No switch | — | `session.agent_not_permitted`, `_busy`, `_capacity`, `provider_down`, `source.unavailable` |
| **Connected, empty** | Plain empty state "Nothing queued in {channel}" / "Play something to start the queue." | Enabled | Channel segment → "Nothing playing in {channel}" | — | — |
| **Connected, populated** | Header row, Now playing, Up next ({n}) | Enabled | Mirrored Playback per switch | Add / coalesced add + View | — |
| **Candidate pending** (> 2 s) | Pending entry | Enabled | — | — | — |
| **Candidates needed** | Unchanged behind the dialog | — | Unchanged | Cancel → "Nothing was queued."; none → `match.none` (error) | `match.*` |
| **Stale stream** (no heartbeat 5 s; also restart, rejoining) | Stale strip; artwork dimmed, no grips/× | Enabled (refused with copy if still down) | Slider stops; readout italic; "Reconnecting to {channel}…" | — | `stream.stale` |
| **Moved by a mod** | Becomes busy elsewhere | Disabled | Switch disappears; bar reverts | "embeddable.music moved to {channel}." (D41/D44) | `session.agent_moved` |
| **Session ended while mirroring** | Per new state | Per new state | Paused local; switch disappears | "Left {channel}" | — |
| **Play-time failure** | Play-failure notice [ASSUMPTION: until next track change] | Unchanged | Advances | Same sentence when the tab isn't showing | `play.failed` |
| **Channel changed during add** | Unchanged | — | — | Sticky: "You're now in {channel}. Play it there?" + **Play** [ASSUMPTION: toast, not dialog] | `session.not_member` |
| **Rate limited** | Unchanged | — | — | Existing ADR 0001 copy (warn) | `rate_limited` |
| **Capability changed in flight** | Row restored / order snapped back | — | — | Reason (error) | `item.not_owner` |

## Interaction Primitives

**Row focus model** (both tabs and every track list). Each section's rows form a `list`; each row is a focusable `listitem` with a roving tabindex, so a list is one Tab stop. ↑/↓ move between rows; Home/End jump. →/← move into the row's inner controls (grip, ×, avatar), which `:focus-within` reveals; Escape returns to the row. Enter plays on Your queue and track-list rows and does nothing on Voice channel rows. **Shift+F10 or the Menu key, on a row or anything inside it, opens that row's menu** anchored to the row. The row's accessible name is "{title}, {artist}, {duration}, added by {name}" (Voice channel) or "{title}, {artist}".

**Menus.** Per addendum A8.1 exactly. On open, focus moves to the first item. ↑/↓, Home and End walk every item, disabled included; Enter and Space activate (a no-op on disabled items). Tab or Escape closes and returns focus to the invoker. Submenu parents have `aria-haspopup="menu"` and `aria-expanded`; → opens and focuses the first child; ← or Escape returns to the parent. Disabled items use `aria-disabled` (never `disabled`), are named by the label alone (`aria-labelledby`) and carry the reason by `aria-describedby`, shown on focus as well as hover (NFR-9). Checked items are `menuitemcheckbox`.

**Drag and drop rules** (FR-22, FR-23, D29, D50):

| Drag source → target | Result |
|---|---|
| Your queue row → Your queue position | Reorder at the indicator |
| Voice channel row → Voice channel position, **mod** | Move anywhere except above Now Playing |
| Voice channel row → Voice channel position, **member** | Only onto slots their own entries hold; others' rows dim and refuse; own entries permute among those slots (D29) |
| Track-list row → **open Your queue list** | Inserted at the indicator, anywhere; "“{track}” added to your queue" (U34) |
| Track-list or Your queue row → **open Voice channel list** | As Play in, at the indicator: mods anywhere below Now Playing; members only beside their own entries, else appended (D50) |
| Any track → **Voice channel tab** / **Your queue tab** | Append (Voice channel: as Play in, cursor *copy*) |
| Voice channel row → Your queue tab or position | FR-26 re-resolution; refused with the no-match reason |
| Anything → Voice channel tab or list outside connected / idle | Not-allowed cursor; re-evaluated on every Voice Session change, mid-drag included |
| Now Playing row | Not a drop slot; a drag whose entry starts playing mid-drag cancels |

A positioned add carries its slot through the picker; the Session Bot applies fairness and the tab reconciles. **Never switch tabs** (D28). No multi-select. A reorder sends an entry-ID permutation against the version the user saw; a rejection snaps back with the reason.

**Reorder without dragging** (A8.4, WCAG 2.5.7). Pointer: the row menu's **Move up · Move down · Move to top**. Keyboard: on a focused row or grip, **Alt+↑ / Alt+↓** moves one place (members: previous/next own slot) and **Alt+Home** moves to the highest slot the user may reach. Both paths keep focus on the moved row; at a boundary, announce it and keep focus. Consecutive steps batch into one reorder after ~300 ms idle. Positioned *adds* by keyboard append, then use these.

**Focus continuity.** Focus never falls to the body.

1. The focused row is removed (own ×, someone else's change): focus moves to the same control on the next row, else the previous row, else the section heading (`tabindex="-1"`).
2. Live reconciliation is keyed by entry ID and preserves focus on surviving rows.
3. Content containing focus is replaced (card variant change, reveal reset, sign-in → skeleton → queue): focus moves to the new card's headline or the list's first row.
4. A toast holding focus closes (action, dismiss, or View stripped): focus returns to the element focused before the user entered the toast region.
5. Picker closes: focus goes to the menu invoker for menu-initiated picks, the source row for drop-initiated picks, otherwise the selected tab.

**Undo.** Removal only; restores to the held slot even if others changed the queue meanwhile. Reachable by F6 into the toast region, or **Ctrl+Z / Cmd+Z** while the toast lives [ASSUMPTION: shortcut].

**Local playback on add.** A successful add pauses local playback and **sets the output switch to the channel segment without selecting the Voice channel tab** (D28); the bar enters Mirrored Playback once the Live Queue plays (FR-6, FR-13). Leaving the session never auto-resumes local playback. Signing in from the card connects without touching local playback.

## Accessibility Floor

- **WCAG 2.2 AA** on all new surfaces; contrast floor per `{design_ref}` Colors.
- **Focus visible:** every interactive element shows `{design_ref}` `components.focus-ring` on `:focus-visible`, disabled menu items included. Controls revealed on hover are also revealed on their own focus and on the row's `:focus-within`.
- **Time limits** (2.2.1): the picker has none (U42); the Discord-side picker's 60 s belongs to the bot. Every toast countdown pauses while the toast has hover or focus-within, and the Undo window stays open while the toast holds focus. Sticky toasts (Play, Signing in, `session.not_member`) never start a countdown, on any input; they end only on action or dismiss.
- **Tabs:** `tablist` / `tab` / `tabpanel`, `aria-selected`, roving tabindex (only the selected tab is a Tab stop); Left/Right/Home/End move and select; Tab moves on to the panel's first control.
- **Names and roles:** × is "Remove “{track}” from {channel}"; grip is "Move “{track}”. Alt+Up or Alt+Down."; avatar and channel header per Component Patterns; candidate deltas carry visually hidden "within tolerance" / "outside tolerance". No information lives only in `title`.
- **Tooltips** (1.4.13): stay open while hovered, close on Escape without moving focus, linked by `aria-describedby`.
- **Provider card:** an `article` labeled by its headline; art `aria-hidden`; wordmark an image named "embeddable.music"; problem eyebrows are text plus icon.
- **Live regions:** all announcements go through one visually hidden polite status node, never the toast DOM, so action labels are not read. A coalesced add re-announces its new count at most once per second. Every other event is announced once.
- **Dialog:** `role="dialog"`, `aria-modal`, labeled by its title, described by its lede; focus contained.
- **Reduced motion:** nothing animates (`{motion.reduced}`), eq bars included; state still changes.
- **Unicode channel names:** visible text per A8.2. **Accessible-name form** for `aria-label`, `aria-labelledby` targets and announcements: NFKC-normalized (folds fullwidth and math letters), separator and box-drawing symbols (`・ ┃ ｜ ꒰ ꒱ ═`) dropped, at most a leading emoji kept, falling back to "voice channel".
- **Target size:** ×, grip and toast dismiss have 24 × 24 hit areas.
- **Screen reader claims above are predictions.** They close only after an outside check on NVDA+Firefox, Orca and VoiceOver (AGENTS standing constraint 3).

### Component prerequisites

Defects in existing aria.fm components that this feature's floor depends on. Each is its own bead, fixed in the component (not worked around in feature code), and blocks the stories that rely on it.

1. **`ContextMenu` focus and semantics** (review C1, H1, H8, M13): Interaction Primitives → Menus, a `reason?: string` on action items, the focus ring, danger items in foreground text.
2. **`TrackRow` focusable rows** (C2, M14): the row focus model, Shift+F10 / Menu key, and `focus-visible` / `group-focus-within` reveal of every hover-revealed control, including today's Add-to-queue button.
3. **`Toast` timers and text** (H2, H5, M10, M11): the time-limit and live-region rules above, foreground body text, the F6 region, and the offset beside an open Queue panel.
4. **`EmptyState` contrast** (M9): hint at full `muted-foreground` (6.7:1, not `/60`), icon `aria-hidden`.

## Key Flows

Protagonists and context from PRD §2.3. Names verbatim.

### UJ-1. Kaylin turns a solo session into a shared one.

Dayseeker is playing. Kaylin joins ✌️・ｖｉｂｉｎｇ, where embeddable.music is connected.

1. Within 3 s the tab's card gives way to a skeleton, then the queue (badge "4"); the bar grows the output switch, *This device* selected.
2. She right-clicks "Pale Moonlight" in the bar: **Play in ✌️・ｖｉｂｉｎｇ**.
3. She chooses it. Local playback pauses, the switch moves to the channel segment, and the bar mirrors the channel's "Ribs": "Lorde · (avatar) Dee 🌙". The tab pulses; badge 5; toast "“Pale Moonlight” added to ✌️・ｖｉｂｉｎｇ" + **View**. She stays on Your queue.
4. **Climax:** her Queue Entry reaches Now Playing: "Dayseeker · (her avatar) Kaylin", the slider in step with Discord, the speaker rose. Hovering the slider: not-allowed, "Voice channel playback is controlled in Discord." (PRD UJ-3's slider beat, moved here.)

**Failure path — no confirmed match.** "Neon Grave": after 2 s a pending row for her alone, then the picker: Album audio ±0:00 (✓, selected), Music video +0:37, Live +0:12 (amber), focus on the list, no clock. Enter adds it with "Picked" and returns focus to the invoker. Escape: "Nothing was queued."

### UJ-2. A song pops into Kaylin's head mid-hangout.

Kaylin is chatting in ✌️・ｖｉｂｉｎｇ; aria.fm is open on Your queue.

1. On a related artist she right-clicks a track → **Play in ✌️・ｖｉｂｉｎｇ**. Toast + View; a provider mark sits on the row for ~4 s.
2. Popular's numbers turn into grips. She drags a second track onto the Voice channel tab: it highlights, cursor *copy*, and never opens. Then a third.
3. **Climax:** one toast, updated in place: "3 tracks added to ✌️・ｖｉｂｉｎｇ". She never left the artist page or opened Discord.
4. Later she drags a fourth straight into the list: over Dee's row the end line shows; beside her own Queue Entry it lands there. **Move down** on another of hers hops it over Dee's to her own next slot.

**Failure path — channel changed.** Moved mid-drag to 🎮・ｇａｍｉｎｇ (bot busy elsewhere), the tab turns not-allowed. Had the move raced the drop: "You're now in 🎮・ｇａｍｉｎｇ. Play it there?" + **Play**; nothing is added until she answers.

### UJ-3. Kaylin sees who picked what.

Dee doesn't use aria.fm; she types `/play` in Discord.

1. Dee's track lands within 2 s with her server avatar: "Added by Dee 🌙" / "via Discord", styled like Kaylin's own rows.
2. She hovers her own Queue Entry: grip and × appear. She clicks ×. Toast: "Removed “Pale Moonlight”" + **Undo**.
3. **Climax:** she hovers Dee's row: no ×, no grip. She right-clicks it and sees **Remove from ✌️・ｖｉｂｉｎｇ** disabled, "Only the person who added it, or a mod, can remove it." The tab never claims "view only"; it tells the truth per row.
4. She hits Undo; her entry returns to its old slot.

**Edge — isolation.** Other channels and servers never appear; Kaylin sees only her own channel's queue.

### UJ-4. Marco arrives from embeddable.music. [ASSUMPTION: OQ-7, new journey]

Marco uses embeddable.music and has never heard of aria.fm. The bot's `/play` reply links to it.

1. He installs aria.fm and signs in to his streaming provider, not Discord. The Voice channel tab shows the card: "Listen with your friends!" + **Sign in with Discord**.
2. He right-clicks a track instead. **Play in voice channel** is enabled (signed out is not a dead end).
3. Choosing it shows "Signing in with Discord…" with **Cancel** and opens Discord sign-in in the system browser. He approves and returns.
4. aria.fm finds him in ✌️・ｖｉｂｉｎｇ. He was never shown a channel, so a sticky toast asks "You're in ✌️・ｖｉｂｉｎｇ. Play it there?" + **Play** (FR-5).
5. **Climax:** Play. The card gives way to the queue; his Queue Entry sits under his own avatar. He drags the next one onto the tab.

**Failure path.** Dismissing the toast queues nothing; he stays signed in. Not in a voice channel, or in any non-idle, non-connected state, when sign-in completes: no Play toast, nothing queued, the tab shows that state's card. An abandoned browser can't be detected, so the sign-in toast stays until **Cancel**, which changes nothing; the item stays enabled.

## Responsive & Platform

| Width | Behavior |
|---|---|
| ≥ `lg` | Full right cluster per `{design_ref}` Layout & Spacing (D25). |
| `md`–`lg` | Readout hides (existing); output group keeps both segments; the channel segment truncates first. |
| < `md` | The right cluster hides (existing); the output switch moves into the bar's More sheet above volume, same radiogroup [ASSUMPTION]. Opening the sheet moves focus to the selected radio; Escape closes it and returns focus. Rendered in `mockups/key-screens.html`. |
| Queue panel | Fixed 320 px at every width; tab labels never truncate; names truncate; card buttons wrap. |

**OS media controls** [ASSUMPTION: OQ-6]. While mirroring, MPRIS, SMTC and macOS Now Playing show the channel's track with "in {channel} · added by {Requester}", as *playing*, with transport reported **unavailable**, so media keys never fall through to the local player. macOS and Windows need human proof on real hardware (AGENTS standing constraint 6).

**Electron specifics.** Sign-in, install links, invite links and server links open in the system browser or the Discord client, never an in-app window.
