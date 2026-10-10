# Reconciliation: PRD vs ADR 0001, mock v18, AGENTS.md

Inputs: `prd.md`, `addendum.md`, `.decision-log.md`; `docs/adr/0001-providers-sdk.md`; `mockups/voice-channel-mockups.html`; `AGENTS.md` (standing constraints). Read-only review, 2026-10-09.

Each finding has a quote, what's wrong, and a resolution tagged **PRD fix** or **ADR amendment** (or both). Severity: **H** blocks architecture or epics, **M** must be settled before UX spec, **L** hygiene.

---

## 1. ADR 0001 (Providers SDK)

### 1.1 [H] FR-20's own grep gate contradicts the PRD's copy
- PRD FR-20: "aria.fm's core and frontend contain no strings, IDs or branches naming Discord or embeddable (grep check in CI)".
- The same PRD writes those strings as aria.fm UI copy: FR-2 "**Add embeddable.music to a server**", "allow embeddable.music to Connect and Speak", "(Edit Channel → Permissions)"; FR-4 "Join a voice channel in a server that has embeddable.music"; FR-15 "Voice channel playback is controlled in Discord"; NFR-7 "copy says aria.fm and embeddable.music in full". The mock adds "via Discord", "4 in channel · embeddable.music", "embeddable.music joined {CH}…".
- ADR §1 bans vocabulary in the core/frontend. ADR §10 says "Each code has a stable, user-facing message key owned by aria.fm". So the copy can't be hard-coded in aria.fm, and under §10 the provider can't supply it as free text either.
- **Resolution (both):**
  - **ADR amendment:** reason codes may carry **typed, provider-supplied parameters** that aria.fm-owned templates interpolate. Suggested parameters: `{agent_name}` (embeddable.music), `{platform_name}` (Discord), `{place_name}` (channel name), `{remediation_url}`, `{actor_can_fix: bool}`. Templates and sentence structure stay aria.fm's. Only nouns come from the provider.
  - **PRD fix:** rewrite every copy line in FR-2, FR-4, FR-10, FR-15 and FR-21 as a template plus a reason code, e.g. "`{agent_name}` can't join `{place_name}`. A `{platform_name}` admin needs to allow it." NFR-7 then applies to the *provider's* manifest/params, not to aria.fm strings. Add a consequence to FR-20: "the grep gate is shown failing on a planted 'embeddable' string before it is landed" (AGENTS "What counts as proof").

### 1.2 [H] Platform-specific remediation steps have no home in the contract
- PRD FR-2: "Users with permission to manage the channel get the concrete steps instead (Edit Channel → Permissions)." Mock (mod): "In Discord, open Edit Channel, then Permissions, and allow embeddable.music to Connect and Speak." The invite box ("Copy invite link", "Add … to a server", "Discord's own picker lists only those servers") is the same kind of thing.
- Step-by-step UI navigation of another product is service vocabulary (ADR §1). An aria.fm-owned template can't express it without naming Discord's menus.
- **Resolution: ADR amendment** (in the new Live Queue SDK ADR, `aria.fm-sdk/docs/adr/`), choosing one of these:
  - (a) Remediation is a provider-hosted help link (`remediation_url`, in the manifest's declared domains). aria.fm shows a generic "How to fix" link. Recommended.
  - (b) A new, explicitly bounded "provider help text" field, rendered as quoted provider content. This is a deliberate exception to "no vocabulary fields" and must say so.
- Also add an **onboarding affordance** to the role: `install_url`, plus `viewer_can_install` (the provider maps Discord's Manage Server onto it). Then "Copy invite link" / "Add {agent_name} to a {container_name}" are aria.fm-owned actions over neutral data.
- **PRD fix:** FR-2 points at whichever option is chosen and drops literal Discord UI paths.

### 1.3 [H] The Discord icon is used as an action glyph, but the manifest has no icon field
- PRD FR-4: "the icon comes from the provider manifest (ADR 0001 §6)". D16: "the icon is the provider's manifest `icon`, not an action glyph". FR-10: tab "with the Discord provider icon". FR-23: "a small provider mark".
- ADR §4: "The manifest has **no vocabulary or glyph fields.**" ADR §6: aria.fm "owns the actions, their names, and their glyphs", and a provider "never sets a glyph". The field D16 relies on doesn't exist. Also, in the mock the provider mark sits in the menu-item *glyph slot* (`.it .ic`), so it is functionally the action glyph. The mock also hard-codes the brand colour `--discord: #5865F2`.
- **Resolution: ADR amendment.** Add a manifest **identity mark** (monochrome SVG, plus an optional brand tint) and distinguish it explicitly from action glyphs. Identity marks may appear wherever the UI identifies *which provider* something belongs to (Preferences, tab, Requester origin, "sent" marker). Then pick one:
  - (i) "Play in {place}" uses an aria.fm glyph (the mock already has `#vcspeaker`), with the identity mark as a secondary badge. Keeps §6 intact. Recommended.
  - (ii) Amend §6 so that actions targeting a provider's session display that provider's identity mark.
- **PRD fix:** FR-4 cites the amended section, not §6. Note that `aria.fm-lghp` (Providers in Preferences) needs the same field, so this amendment isn't Discord-specific.

### 1.4 [H] "Play in voice channel", "Remove from {place}" and "Reorder" are new canonical actions the ADR doesn't list
- PRD FR-4/FR-5/FR-12/FR-22. ADR §6 lists only Like/Unlike, Save/Remove, and Follow (reserved), declared per entity kind.
- **Resolution: ADR amendment** (Live Queue SDK ADR). Add these canonical actions to the role: *Send to live session* (label template "Play in {place_name}" / "Play in voice channel"), *Remove from live session*, *Move within live session*. Each carries per-item capability (FR-21). Also check that "voice channel" as an aria.fm-owned generic noun is acceptable vocabulary. Arguably it's Discord's term, and a neutral role might call it a "session" or "room". Kaylin should decide this explicitly (OQ-1 is the natural place).

### 1.5 [H] A second, provider-owned queue vs ADR §8 "Queue: owned by the core. v1 is one provider per queue"
- The PRD adds a second queue tab whose order, edits and policy belong to a remote bot (FR-11, FR-12, FR-22). Its entries come from more than one origin: tracks aria.fm sent from the streaming provider's catalog, plus Discord `/play` picks resolved to YouTube.
- Worse, FR-4 says "Voice channel rows offer the inverse, **Add to queue** (to the local queue)". The mock implements it, both from VC rows and by dragging a VC row onto the "Up next" tab. That puts a Discord/YouTube-origin entry (Dee's "Sunflower") into the core-owned local queue. This breaks "one provider per queue" unless the entry is re-resolved to the local streaming provider.
- It also contradicts the PRD's own Non-Goal: "Mixing Live Queue entries into aria.fm's local queue."
- **Resolution: both.**
  - **ADR amendment / new SDK ADR:** a Live Queue is a *provider-owned remote collection mirrored by the core*, not a core playback queue. ADR §8's queue invariants, including core ownership, gapless and one provider, don't apply to it. The core owns only the local queue.
  - **PRD fix:**
    - Either drop "Add to queue" from VC rows, or keep it and specify that it resolves the entry to the active streaming provider via the Identity role (ISRC first, then metadata), with a visible reason when that fails. Then reword the Non-Goal to "Live Queue entries are never played *through the Live Queue* locally".
    - Apply the same rule to "Save to Liked Songs" and "Go to album", which the mock offers on VC rows and the VC Now Playing row. They need a resolved provider ref, or a per-item capability "no" with a reason.

### 1.6 [M] The Remote Devices role already exists; the PRD doesn't say why it isn't used
- ADR §3: "Remote Devices — List and control playback on other devices". The output switch ("this device | {channel}", radiogroup "Play through") is a remote-device picker in all but name, and FR-13 calls it an "output switch".
- ADR §8's Output is the core's audio engine; a voice channel is not an Output in that sense.
- **Resolution: PRD fix.** In FR-20, state why the Live Queue is a new role rather than a Remote Devices extension: multi-requester queue, attribution, per-item policy, no transport. Rename "output switch" / "output group" in FR-13 so they aren't confused with ADR §8 Output. Architecture records the decision in the new SDK ADR.

### 1.7 [M] Reason codes the PRD needs aren't in the ADR §10 vocabulary
- FR-21 reasons ("only the person who added it or a mod can remove it", "controlled in the voice channel") and the FR-2/FR-10 states (no session, agent absent, agent idle, agent not permitted, at capacity per NFR-4, not in channel per FR-5, match pending or timed out per FR-9) have no codes. ADR §10 covers only auth expired, not entitled, region locked, rate limited, not found, unavailable, provider down, and device errors.
- **Resolution: ADR amendment** (extend §10 through the Live Queue ADR) with something like `session.none`, `session.agent_absent`, `session.agent_not_permitted`, `session.agent_capacity`, `session.not_member`, `item.not_owner`, `control.external`, `match.cancelled`, `match.timed_out`. Reuse `rate_limited` and `provider_down` for "bot offline/unreachable".
- **PRD fix:** FR-21 and NFR-2 list these codes, and each FR-10 state maps to exactly one code.

### 1.8 [M] Mirrored Playback has no controller, so ADR §8 and §11 are silent on it
- ADR §11: listening history "is always recorded locally from controller events". Mirrored Playback drives the now-playing bar with no controller. The PRD doesn't say whether mirrored tracks enter local history/stats (aria.fm-wl67) or upstream Reporting.
- OQ-6 (MPRIS) is the same question for the OS.
- **Resolution: PRD fix.** Add an FR-13 consequence: "Mirrored tracks are / are not recorded in local listening history and are never reported upstream." Choose one; the safe default is "not recorded". Optionally record it in the SDK ADR: "a non-controller now-playing source".

### 1.9 [L] Auth and runtime placement are implied, not stated
- FR-1 is consistent with §9 (core keyring, PKCE). But ADR §12 matters: community providers are disabled until WASM isolation is verified. The PRD should state that the Discord provider is trust tier **official**, runs **in-process**, and declares `discord.com` plus `api.embeddable.music` as network domains.
- The token flow is also unclear. A Discord token is used against embeddable.music's API, and the PRD doesn't say whether api.embeddable.music accepts the Discord token directly or swaps it for its own session token. In the second case the core keyring holds two secrets.
- **PRD fix:** add these to §6.3 Dependencies / FR-1.

---

## 2. Mock v18 vs PRD

### 2.1 [H] Context-menu contents per surface are only in the mock
The mock builds menus as follows (`openMenu`):

| Surface | Items |
|---|---|
| Library row | Play · Add to queue · Play in {CH} · — · Save to Liked Songs · Go to album · Copy link |
| Up next row | Play · Play in {CH} · Remove from queue · — · Save · Go to album · Copy link (no Add to queue) |
| Voice channel row | Add to queue · Remove from {CH} (only if permitted) · — · Save · Go to album · Copy link (no Play, no Play in) |
| VC Now playing row | Add to queue · — · Save · Go to album · Copy link (no Remove, even for mods) |

Where this differs from the PRD:
- PRD FR-4 says Play in is on "every single-track action surface … and the now-playing bar". The mock omits it on VC rows and the VC Now Playing row, and the now-playing *bar* has no menu at all in the mock.
- FR-12 mentions only a hover remove control, not a menu item "Remove from {CH}".
- **PRD fix:** add this table to FR-4. State that Play in is omitted on entries already in the Live Queue. Decide whether a mod may remove Now Playing (that would be a skip, which FR-17 makes a vote). Specify what the now-playing bar's menu offers in Mirrored Playback.

### 2.2 [H] Disabled-reason placement and copy differ
- PRD FR-4: disabled "with a reason on hover". The mock renders the reason **inline under the item** (`.why`), always visible. That's better for touch and assistive tech, and it's the agreed UX.
- Not-permitted copy in the mock:
  - Menu, member: "embeddable.music doesn't have permission to join this channel. A server admin needs to allow it."
  - Menu, mod: "…Allow it to Connect and Speak in the channel's permissions."
  - Panel, member: "embeddable.music can't join {CH}" / "It doesn't have permission to connect to this channel. A server admin needs to allow embeddable.music to Connect and Speak here."
  - Panel, mod: "You can fix this. In Discord, open Edit Channel, then Permissions, …"
- **PRD fix:** change "on hover" to "inline beneath the label". Put the copy into a copy table keyed by reason code (see 1.1, 1.2).

### 2.3 [H] The empty states have exact copy, plus states the mock omits
- **No Voice Session:** heading "No voice channel with embeddable.music". Body "Join a voice channel in a server that has embeddable.music, and its queue shows up here." Invite helper: "Your server doesn't have it yet? A server admin can add it." For those who can install: "…You can add it to any server where you're an owner or admin." Buttons: primary **Add embeddable.music to a server** (installers only), then **Copy invite link**. Toasts: "Invite link copied. Send it to a server admin, or post it where one will see it." and "Opens Discord's Add App screen, which lists only servers where you're an owner or admin" (the second is a mock stand-in).
- **Idle:** "Nothing playing in {CH}" / "Play something and embeddable.music will join the channel."
- **Not permitted:** see 2.2.
- **Missing from the mock** but listed in PRD FR-10: *connected with an empty Live Queue*, *bot unreachable*, and *signed out* (tab hidden). OQ-7 (first-run sign-in prompt) is also unmocked.
- **Contradictions:**
  - The mock dims the tab icon in **not-permitted** as well as no-session. FR-10 says "dimmed when there is no Voice Session".
  - The mock gates invite **Add** and the not-permitted **steps** on the same "Mod / admin" toggle as remove/reorder. The PRD names three distinct permissions: embeddable mod tier (FR-17), Manage Server (FR-2 invite), and manage-channel (FR-2 steps).
- **PRD fix:** add a state × copy table (via templates, per 1.1). State that the three permission gates are independent and that the provider reports each one as its own capability. Mock the missing two states before the UX spec.

### 2.4 [H] The idle-bot summon flow skips the matcher, and the glossary contradicts FR-2
- In the mock, `playInVC` in the idle branch returns before the `needsPick` check. So summoning with "Neon Grave" plays it at once, without Match Candidates. That contradicts FR-7 ("All adds … resolve through the same Song Match logic") and FR-9.
- The summoned track becomes **Now Playing** immediately (not appended), mode switches to stream, and the toast reads "embeddable.music joined {CH} and is playing “{t}”" with **View**.
- Glossary: Voice Session = "presence in one Discord voice channel where the Session Bot is connected", and "Play in {channel name}" applies only "with one". But FR-2 Bot idle enables "Play in {channel}" where the bot is *not* connected, and FR-13's output switch appears only "while the user has a Voice Session". The mock hides the switch when idle.
- **PRD fix:**
  - Redefine Voice Session as "presence in a voice channel of a server that has the Session Bot", with sub-states connected, idle and not permitted.
  - FR-16: the summon path runs the matcher, and a candidate pick happens *before* the bot joins.
  - Specify the summon toast and "starts the track as Now Playing".
  - Treat the mock's skip as a mock bug, not intended behaviour.

### 2.5 [H] The Match Candidates dialog is specified only in the mock
- **Title:** "Which “{title}” should play in {CH}?"
- **Lede:** "We couldn't confirm the album version, so you get to pick. Nothing plays until you choose."
- **Known-duration line:** "From your library · {album}" … "Length **4:00**".
- **Candidate row:** title; kind chip (**Album audio** = Topic, rose; **Music video**, amber; **Live**, grey); channel · duration; right-aligned delta (±0:00 green "within tolerance", +0:37 / +0:12 amber).
- **Footer:** "Best match first · duration difference vs. 4:00".
- **Buttons:** Cancel / primary **Play in {CH}**, focused by default.
- **Cancel toast:** "Nothing was queued".
- **After choosing:** the entry shows a **"picked"** chip ("Picked from candidates") to *everyone* in the VC tab.

Gaps against the PRD:
- FR-9 lists only "title, channel, duration and the duration difference". It's missing kind labels, the known-duration line, delta colouring and its tolerance semantics, the copy, and the "picked" chip. FR-18 publishes match kind, but no FR says it's displayed, or to whom.
- **Contradiction:** pressing Escape removes the dialog *without* the "Nothing was queued" toast. FR-9 says cancelling "adds nothing and says so".
- **Tension:** the first candidate is pre-selected and the primary button is focused, so Enter queues an unconfirmed match by default. That works against "ask before guessing" / SM-C1.
- The 60 s timeout has no UI.
- **Naming:** the glossary says "Topic upload" while the UI says "Album audio". Pick one user-facing term.
- **PRD fix:** add these to FR-9. Escape behaves exactly like Cancel. Decide whether the default focus goes on Cancel or on the list. Specify the timeout's visible countdown or end message. Add FR-11: "chosen matches show a 'picked' chip to all members."

### 2.6 [M] Acknowledgement details: toasts, badge, sent marker
- **Toast copy in the mock:** "{icon} “{t}” added to {CH}"; burst "N tracks added to {CH}"; "Added to your queue" (menu → local); "“{t}” added to your queue" (drop → Up next); "Removed from your queue"; "Removed “{t}” from {CH}". Toasts are `role=status` and last 3.2 s; the burst window is 4 s.
  - The mock shows **View** only when the VC tab isn't already selected. FR-5/FR-23 imply it always appears.
  - The burst collapses *menu* adds too, not just drops. The PRD says "Drops within about 4 s".
  - **PRD fix:** add a toast table. "View appears only when the Voice channel tab isn't visible." "Burst applies to all adds." Specify the duration.
- **Tab count badge:** shown whenever connected, not only after a drop. It counts upcoming entries, is labelled "N upcoming", and turns rose during the ack pulse. FR-10 doesn't list the badge, and FR-23 mentions it only as drop acknowledgement.
  - **PRD fix:** move it into FR-10, and say whether "connected, empty" shows 0 or nothing.
- **Sent marker:** the mock shows it only on **Up next** rows, titled "Sent to {CH}", for 4 s, and also after menu sends. Library rows never show it, because the mock spreads a copy of the object. FR-23 says "the source row … shows a small provider mark" for any list.
  - **PRD fix:** confirm it shows on every source list, add the tooltip text, and confirm it applies to menu sends too. Fix the mock.

### 2.7 [M] Remove/reorder affordances and the role switch
- **Mock behaviour:**
  - Remove × is opacity 0 until row hover **or keyboard focus** (`:focus-visible`).
  - Its tooltip differs by case: "Remove from queue" (own) vs "Remove {name}'s pick (mod)".
  - Removal is immediate, with no confirm or undo.
  - The VC Now Playing row never has a grip or remove.
  - During a member's drag, other members' rows dim (`.pinned`).
  - The role switch changes: remove/grip visibility, drag dimming, invite **Add** button, not-permitted copy, and the menu's disabled reason.
- **PRD gaps:** FR-12 says "on hover" only, with no keyboard visibility. There's no undo decision for a mod removing someone else's pick. Now Playing isn't stated as non-removable/non-movable.
- **PRD fix:** add "and on keyboard focus" to FR-12. Add an undo or confirm decision for removing *others'* picks. State that Now Playing is excluded from FR-12/FR-22.
- **Stale:** the mock comment says "[ASSUMPTION, ask Kaylin]", but D29 resolved it.

### 2.8 [M] Now-playing bar and avatar stack
- **Now-playing left sub-line:** "{artist} · {14 px requester avatar} {name}". FR-13 says only "shows … its Requester". **PRD fix:** specify the format and that the name uses the guild display name (per FR-11).
- **Requester tooltip:** "Added by {name}" plus a "via Discord" / "via aria.fm" sub-line. FR-11 promises only the display name. FR-18 publishes no add-origin field, and "via Discord" is provider vocabulary (see 1.1). **PRD fix:** add an `origin` to the FR-18 state ("this app" vs `{platform_name}` param), or drop it from the mock.
- **Avatar stack:** "4 in channel · embeddable.music" is shown above Now playing. It depends on OQ-5 (still open) and FR-20's "members if allowed", it has privacy implications (NFR-3), and it names the bot in core copy. **PRD fix:** resolve OQ-5. If kept, add an FR covering member list visibility, ordering and overflow, and use the `{agent_name}` template.
- **Output switch:** matches FR-13. Extra details only in the mock:
  - "this device" is icon-only (title "This device (local playback)").
  - Focus moves to the other segment after switching.
  - The switch is absent in idle and not-permitted.
  - In local mode the bar shows the local track with enabled transport.
  - **PRD fix:** add the accessible names and the focus rule.

### 2.9 [L] Smaller mock-only behaviours to capture or drop
- Section labels "Now playing" and "Next up (N)" appear in both tabs. "Next up" collides with the tab name "Up next"; pick one.
- The `prefers-reduced-motion` handling (no pulse, eq or fade) has no PRD NFR. **PRD fix:** add an accessibility NFR (reduced motion, keyboard parity, `role=status` toasts).
- In the mock, the Now Playing row can't be dragged to Up next, but its menu offers "Add to queue". These are inconsistent; resolve under 1.5.
- The mock eyebrow reads "UX mock v0" while the agreed version is v18. Update it so reviewers cite the right revision.

---

## 3. AGENTS.md standing constraints vs NFRs

### 3.1 [H] Permission enforcement has no proof requirement
- NFR-6 covers sync (FR-14), isolation (FR-3) and match quality (FR-8). It doesn't cover the server-enforced control policy in FR-12, FR-17 and FR-22: own-only remove, slot-preserving reorder, "never shown and then refused".
- A UI that hides controls proves nothing about enforcement (constraint 3: "a probe that calls the policy function directly … would miss an unmounted guard").
- **PRD fix:** extend NFR-6. From a second real account, send *raw API requests* bypassing aria.fm's UI: remove another member's entry, reorder across another member's slot, and read another channel's Live Queue. Show each one refused. Show each probe **failing first** against a build with the guard unmounted. Do the same for `/remove` in Discord.

### 3.2 [H] Sync proof needs an independent instrument with controls at both ends
- FR-14/NFR-6/SM-3 promise "±250 ms … measured against audio captured from the Discord client". Problems:
  - The addendum calibrates "a constant output-latency term … during NFR-6 proof". Calibrating and validating on the same run is circular.
  - The capture method has no self-test. Per project memory, `pw-record --target` on a stream node can silently record the microphone, and a dead recorder looks like a silent app.
  - There's no sample size, and no rule about how the slider's position is captured. Reading the app's own position log isn't proof (constraint 3; "animation proof needs pixels").
- **PRD fix:** NFR-6 sync proof must
  - (a) calibrate on one session and validate on a held-out session;
  - (b) capture Discord audio through a self-tested null sink, with a known tone at both ends of the run;
  - (c) read the slider's position from screen pixels or an external recording, not app logs;
  - (d) report p95 over at least N tracks, including pause, resume, skip and a reconnect;
  - (e) run on real hardware for each shipped desktop OS. macOS/Windows runs are human-owned.

### 3.3 [H] Silent failure in Mirrored Playback and in OQ-9
- FR-14 derives position locally from bot timestamps. If the change stream drops, the slider keeps extrapolating and looks healthy. That is the macOS-updater failure ("looked exactly like being up to date"). NFR-2 lists "bot offline" but nothing covers a stale stream *while mirroring*.
- OQ-9: if voice-state events for channels the bot can't view never arrive, the not-permitted state silently shows as "no Voice Session", which sends the user to the wrong fix.
- **PRD fix:**
  - Add to FR-13/14: "If no state heartbeat arrives within X s, the bar shows a stale/reconnecting state and stops advancing."
  - Gate FR-2's not-permitted consequence on OQ-9 with a `bd gate` naming the real-server test. If OQ-9 resolves negatively, the copy for "no Voice Session" must admit the ambiguity ("…or embeddable.music can't see this channel").

### 3.4 [M] Match quality proof needs an independent judge and a frozen test set
- FR-8 says "music-video rate among confirmed matches is 0" on OQ-3's 50-track set, but doesn't say who judges. A judge that is the matcher's own classifier isn't proof. Tuning the matcher against the set it's scored on adjusts the test to pass (constraint 4).
- **PRD fix:** freeze and commit the test set and its labels *before* matcher changes. Labels come from a human listening, or a source independent of the matcher. Report confirmed-match rate, wrong-version rate and candidate-prompt rate. Show the gate failing on today's `results[0]` fallback (addendum A1) before it passes.

### 3.5 [M] Proof artifacts, gates and cross-repo placement aren't named
- NFR-6 says device and mock proofs "don't close these", but doesn't require the AGENTS mechanism: `bd gate` per unproven FR, close tokens (`Proof:` / `Verified:` / `WAIVED:`), `docs/verification/<bead>.md`, and recordings outside git referenced by sha256.
- The proofs span three repos (aria.fm, the Discord provider repo, embeddable.music), and the PRD doesn't say where each gate lives.
- New packages also need coverage floors (the ratchet).
- Real-hardware rule (constraint 6): the Discord-side candidate picker (FR-9 "picker only the Requester can see") and Unicode channel-name rendering/truncation (FR-4) need checks on a real phone and on each desktop OS, not emulation.
- **PRD fix:** add NFR-8 "Proof discipline", listing the gate per risky FR, its repo, and the human-owned steps (OAuth consent, macOS/Windows, phone).
- Product name: NFR-7 is adequate. No bare "aria" was found in the PRD, addendum or mock user copy; the only matches are `aria-*` attributes and paths.

### 3.6 [L] Privacy claim has no proof method
- NFR-3 says identities aren't persisted "beyond a session cache", with no test. **PRD fix:** inspect the on-disk state after a session ends (an outside check), and record the result in the verification doc.

---

## Doc hygiene (L)
- OQ numbering runs 1–6, then 9, then 7, and OQ-8 (resolved by D29) is silently gone. Renumber, or mark OQ-8 resolved in place.
- §6.1 "Voice channel tab, read-only" contradicts FR-12/FR-22 (remove and reorder are in v1).
