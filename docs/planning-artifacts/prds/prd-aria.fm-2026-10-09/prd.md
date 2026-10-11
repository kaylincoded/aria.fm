---
title: "External Live Queues — play into a Discord voice channel from aria.fm"
status: final
created: 2026-10-09
updated: 2026-10-10
---

# PRD: External Live Queues
*Working title — confirm. Feature name in user-facing copy: TBD (see OQ-1).*

## 0. Document Purpose

This PRD defines a feature spanning **aria.fm** (desktop music client) and **embeddable.music** (whose Discord bot becomes a voice-channel music bot), for Kaylin as PM and owner of both, and for UX (Sally, `bmad-ux`), architecture (Winston, `bmad-create-architecture`) and epics/stories. §3 fixes the vocabulary. FR IDs are global and stable, not sequential; a missing or out-of-order number is never a gap. Unconfirmed inferences are tagged `[ASSUMPTION]` inline and indexed in §9.

`addendum.md` holds technical direction (A1–A5), ADR amendments (A6), the copy catalog (A7), the v19 UI specification (A8), rationale (A9) and proof procedures (A10). Content an FR points to in A7, A8 or A10 is part of the requirement. Reasoning trail: `.decision-log.md`.

**Copy convention.** Quoted copy is shown *rendered*. Any word naming the provider platform, its bot or its places (Discord, embeddable.music, a channel name, "server") is provider data interpolated into an aria.fm-owned template (FR-20, FR-21). aria.fm's code never contains those words.

Builds on `docs/adr/0001-providers-sdk.md`, which this feature needs amended (§6.3, A6), and the UX baseline in `docs/planning-artifacts/ux-designs/ux-aria-fm-2026-07-07/`. Agreed UX: `mockups/voice-channel-mockups.html` (v19), now superseded by the feature's UX spec, `docs/planning-artifacts/ux-designs/ux-aria-fm-2026-10-10/` (`DESIGN.md`, `EXPERIENCE.md`). **From D53 on, `EXPERIENCE.md` Voice and Tone is the source of truth for rendered copy**; A7 keeps the reason codes and points there, and on any conflict the UX spec wins.

## 1. Vision

People spend their evenings in Discord voice channels, and music bots are a familiar part of that. Choosing what to play happens elsewhere: in the music app that holds the listener's library, search and taste. Today that means copying a link out of aria.fm, switching to Discord, opening the voice channel's side chat, typing `m!play <url>`, and repeating that for every song.

External Live Queues removes the round trip. One action in aria.fm, **Play in ✌️・ｖｉｂｉｎｇ**, sends any track to the listener's voice channel. The channel's queue appears as a tab in aria.fm's Queue panel and shows whose pick each track is, including friends who use only Discord. While the channel plays, aria.fm's now-playing bar and progress slider follow it. The listener searches, browses, queues and watches the queue without leaving aria.fm.

The bot is embeddable.music's, expanded to play audio, so each product becomes a reason to try the other. For embeddable.music users: "use aria.fm to queue from where you already listen." For aria.fm users: "bring your library into the voice channel."

## 2. Target User

### 2.1 Jobs To Be Done

- **Functional:** When I'm in a voice channel with friends and think of a song, let me queue it from the app where I found it, without switching to Discord chat.
- **Functional:** Let me browse my library, follow artists and related artists for inspiration, and queue as I go, many times a session.
- **Social:** Let me move from listening alone to sharing with friends, and invite their picks alongside mine.
- **Social:** Let me see who queued what, including friends who don't use aria.fm.
- **Emotional:** The track should be the *song I meant*: the album version, not a music video with a spoken intro or a close-enough cover.

### 2.2 Non-Users (v1)

- Discord users who don't use aria.fm. They are *participants*: their `/play` picks appear with attribution, but the Session Bot's Discord commands serve them.
- Servers that use only third-party music bots (Jockie Music, Lara). Discord's terms don't allow controlling them (A3).

### 2.3 Key User Journeys

- **UJ-1. Kaylin turns a solo session into a shared one.**
  - **Persona + context:** Kaylin has been listening alone in aria.fm. She joins her friends' voice channel ✌️・ｖｉｂｉｎｇ, where the Session Bot is connected.
  - **Entry state:** aria.fm open and playing; signed in with Discord; in the voice channel.
  - **Path:** She opens the track menu on what's playing, or on any library track. The action reads **Play in ✌️・ｖｉｂｉｎｇ** with the Discord icon. She picks it, and aria.fm pauses her local playback.
  - **Climax:** The Voice channel tab pulses and a toast confirms the add; her track sits there under her avatar. When it starts, her now-playing bar and slider follow the voice channel, in step with what she hears in Discord.
  - **Resolution:** Solo listening has become listening with friends, who add their own picks.
  - **Edge case:** Only a music video and a live version exist, so the strict Song Match fails. aria.fm shows ranked Match Candidates with their duration differences; nothing is queued until she picks one or cancels.

- **UJ-2. A song pops into Kaylin's head mid-hangout.**
  - **Persona + context:** Kaylin is chatting in the voice channel; aria.fm isn't playing, or isn't open.
  - **Path:** She searches, or scrolls her library for inspiration. When everything feels overplayed, she follows related artists "until something feels right." She uses **Play in ✌️・ｖｉｂｉｎｇ** on one track, then drags two more onto the Voice channel tab without leaving the artist page.
  - **Climax:** All three appear behind her friends' picks, acknowledged by one toast ("3 tracks added to ✌️・ｖｉｂｉｎｇ"). She never opened the Discord side chat.
  - **Resolution:** aria.fm is the one place she searches, queues and watches the queue.

- **UJ-3. Kaylin sees who picked what.**
  - **Persona + context:** Her friend Dee doesn't use aria.fm and types `/play` in the voice channel's side chat.
  - **Path:** Dee's track appears in Kaylin's Voice channel tab with Dee's avatar; hovering shows Dee's display name. Out of habit Kaylin drags the progress slider; the cursor shows "not allowed" and nothing changes. She removes one of her own picks. Dee's rows offer her no remove control, and their menu explains why.
  - **Edge case:** Someone plays music in another voice channel of the same server, and another friend plays in a different server. Neither appears anywhere in Kaylin's aria.fm.

## 3. Glossary

- **Session Bot** — embeddable.music's Discord bot, expanded to join voice channels and play audio. One Session Bot instance may serve many servers, but Discord allows it at most one voice connection per server. *Today's code calls it embeddable.bot.*
- **Server** — a Discord server (Discord's API calls it a *guild*). This PRD says "server" throughout.
- **Voice Session** — the signed-in user's presence in one Discord voice channel of a server the Session Bot is a member of. A user has zero or one Voice Session at a time. Every Voice Session has exactly one sub-state:
  - **connected** — the Session Bot is in this channel;
  - **idle** — the Session Bot is in no voice channel of this server and is permitted in this one;
  - **not permitted** — the Session Bot lacks View Channel, Connect or Speak in this channel;
  - **busy elsewhere** — the Session Bot is connected to another voice channel of this server;
  - **at capacity** — the Session Bot's host has reached its concurrent-voice-channel ceiling (NFR-4).
- **Live Queue** — the ordered list of Queue Entries the Session Bot will play in one voice channel, plus the Now Playing entry. Exactly one Live Queue exists per voice channel with the Session Bot connected, so at most one per server. It is a provider-owned remote collection that aria.fm mirrors, not an aria.fm playback queue (§6.3).
- **Queue Entry** — one track in a Live Queue: the track's metadata, its Song Match, its Requester, and a server-issued entry ID that every edit addresses.
- **Requester** — the Discord member who added a Queue Entry, from aria.fm or from Discord. Shown by server display name and server avatar.
- **Mod tier** — embeddable.music's existing mod/admin permission tier in a server. "Mods" in this PRD means members with mod tier.
- **Song Match** — the playable source (YouTube) the Session Bot resolved for a track. A Song Match is either **confirmed** (passed the strict match) or **chosen** (the Requester picked it from Match Candidates).
- **Match Candidate** — one ranked source offered to the Requester when no confirmed Song Match exists.
- **Topic upload** — a YouTube upload from an auto-generated `"<Artist> - Topic"` channel: the album audio, not a video. Labelled "Album audio" in user-facing copy.
- **Mirrored Playback** — aria.fm's now-playing bar and progress slider showing the Live Queue's Now Playing entry and its position, while the output switch is set to the voice channel and local playback is paused or idle (FR-13).
- **Output switch** — the now-playing bar's two-segment control, **this device** | **{channel name}**, that chooses between local playback and Mirrored Playback (FR-13). A UI term only; it is not an Output in ADR 0001 §8's sense.
- **Your queue tab** — the existing local queue, shown as the first tab of aria.fm's Queue panel. Both tabs divide into the sections "Now playing" and "Up next" (D51).
- **Voice channel tab** — the new tab at the top of aria.fm's Queue panel that shows the Live Queue for the current Voice Session.
- **Play in voice channel** — the aria.fm track action that adds a track to the Live Queue. Its label is "Play in voice channel" with no Voice Session, and "Play in {channel name}" with one.
- **Live Queue role** — a new, provider-neutral role in the Providers SDK that exposes Voice Sessions, Live Queues and the Play in voice channel action.
- **Discord provider** — the provider, in its own repository, that implements the Live Queue role by talking to embeddable.music.

## 4. Features

Rendered copy for states, reason codes and toasts is in A7; layout and interaction specifics from the v19 mock are in A8.

### 4.1 Discord sign-in and Voice Session detection

**Description:** Once signed in with Discord, aria.fm tracks the user's Voice Session and sub-state with no user action. Realizes UJ-1, UJ-2.

#### FR-1: Sign in with Discord
The user signs in and out of Discord from Preferences, as a provider account, independently of their streaming-provider sign-in.

**Consequences (testable):**
- Sign-in uses the system browser and needs no secret shipped in the aria.fm binary.
- The core's secret store (OS keyring) holds the tokens; the Discord provider never touches the keyring (ADR 0001 §9).
- Signing out turns the Voice channel tab to its signed-out card (**Sign in with Discord**, D46) and reverts the action label to "Play in voice channel" within 2 s.
- An expired or revoked grant shows a re-sign-in prompt with a reason in the tab's card, never a silently empty tab. It raises no toast; the card is the one surface (UX U29).

#### FR-2: Detect the Voice Session
aria.fm reflects the user's current Voice Session: server, voice channel and sub-state (§3).

**Consequences (testable):**
- Joining a voice channel in a server with the Session Bot shows the Voice Session in aria.fm within 3 s. [ASSUMPTION: 3 s target]
- Leaving or moving channels updates aria.fm within 3 s, and the previous channel's Live Queue disappears. A sub-state change (for example the bot leaving, or becoming busy elsewhere) also shows within 3 s.
- Voice presence comes from the Session Bot (A5), so "no Voice Session" also covers "in a server without embeddable.music". When any of the user's servers have the Session Bot, that state names them ("IN {n} OF YOUR SERVERS"), listing each server's icon and name, and the disabled Play in reason names them too ("Join a voice channel in {A} or {B}."). This needs the `guilds` scope, intersected server-side with the bot's servers (D48). The state shows a small account line, "Signed in as {avatar} {display name}" with a **Switch account** text button, so a user on the wrong account can tell and fix it. It offers the bot's invite link (A7.3): every user gets **Add embeddable.music to a server** (primary, opens Discord's add-app screen) and **Copy invite link**, with the owner/admin scope in the helper text, not the button label. aria.fm doesn't gate them on a detected role, because any user may administer some server. Both sit behind a single **Add bot to server** button (**Add to another server** when shared servers are listed) and appear, with the divider and helper, only once the user opts in (D47, UX U16/U17). Rendered copy: `EXPERIENCE.md` (D53). It never suggests `/play`, which doesn't exist in a server without the bot. The install URL is provider data (FR-20).
- In a server with the Session Bot, each other sub-state has its own copy and reason code (FR-10, FR-21); none is shown as "no Voice Session":
  - **Idle:** Play in voice channel is **enabled** and names the channel. Using it runs the matcher, then brings the bot in and starts the track (FR-16).
  - **Not permitted:** disabled; the reason says a server admin must allow embeddable.music to Connect and Speak there, and users who can manage the channel get the concrete fix as provider help content (FR-20). **Gated:** this consequence stays open behind a `bd gate` naming OQ-9's real-server test. If OQ-9 resolves negatively, the "no Voice Session" copy must admit the ambiguity ("…or embeddable.music can't see this channel").
  - **Busy elsewhere:** disabled; the reason says embeddable.music is playing in another voice channel of this server. It never names that channel or shows its contents (FR-3), except in the one-time move notice (FR-19).
  - **At capacity:** disabled; the reason says embeddable.music is at capacity and to try again later (NFR-4).

#### FR-3: Scope isolation
aria.fm shows only the Live Queue of the voice channel the user is in. Realizes UJ-3 edge case.

**Consequences (testable):**
- Setup: the Session Bot is connected in channel A of server S1 and in a channel of server S2; user U is in channel B of S1 (busy elsewhere). U receives no data about A or S2: no entries, Requesters, now-playing or channel name. Sole exception: if a mod moved the bot from B to A, U receives A's name once, in the move notice (FR-19, D41).
- A user moved out of channel A while their change stream is open receives no event published after the move (FR-18).
- embeddable.music's server enforces isolation, not aria.fm filtering. A request for another channel's Live Queue is refused.

**Out of Scope:** seeing Live Queues of channels you aren't in, for privacy.

### 4.2 Play in voice channel

**Description:** Every track action surface offers **Play in voice channel**, which appends the track to the Live Queue with the user as Requester. Realizes UJ-1, UJ-2.

#### FR-4: Action placement and label
Play in voice channel appears on every single-track action surface (library, search, album, artist, playlist, Your queue rows and their right-click menu, the now-playing bar) with the Discord provider's identity mark (§6.3). Live Queue entries don't offer it. (D27)

**Consequences (testable):**
- Each surface's menu has exactly the items and order in A8.1. On Voice channel rows, Add to queue, Save to Liked Songs and Go to album follow FR-26; Remove from {channel} follows FR-12.
- With a Voice Session in ✌️・ｖｉｂｉｎｇ, the label reads exactly "Play in ✌️・ｖｉｂｉｎｇ" in every sub-state. It renders the name's Unicode (emoji, full-width characters) correctly and truncates with an ellipsis, never wrapping, per A8.2's rendering rules.
- With no Voice Session, the label reads "Play in voice channel", the action is disabled, and the reason ("Join a voice channel in a server that has embeddable.music.") shows inline beneath it. Other sub-states follow FR-2. The action is never hidden (AGENTS standing constraint 5; ADR 0001 §5).
- The action is enabled only in the connected and idle sub-states. After a failed rejoin (FR-25) the Voice Session is idle and the tab shows its disconnected card; the action stays enabled and summons. Signed out, the item's behavior is OQ-7, owned by UX (`EXPERIENCE.md` proposes it enabled, starting sign-in).
- It applies to music tracks only. On podcast episodes, audiobook chapters and local files it is disabled with the reason "Only songs can be played in a voice channel."
- aria.fm owns the label template and the action's glyph; the identity mark and channel name are provider data (FR-20).

#### FR-5: Add to the Live Queue
Play in voice channel appends the track to the Live Queue without interrupting Now Playing, as `/play` does (D16, D27, D28).

**Consequences (testable):**
- For a confirmed Song Match, the Queue Entry appears in the Voice channel tab, with the user as Requester, within 2 s.
- If matching takes longer than 2 s, the user's tab shows a pending entry ("Finding the song…") that only they see. Architecture sets the matcher's give-up time; it ends in Match Candidates or "No playable version found" (FR-9).
- Adding doesn't switch the Queue panel's tab; FR-23's in-place acknowledgement applies. (D28)
- Every add carries the ID of the voice channel the user was shown. The Session Bot refuses an add from a user not currently in that channel (as with `/play`) and an add whose channel ID doesn't match the user's current channel. On a mismatch aria.fm adds nothing and re-prompts: "You're now in {channel}. Play it there?"
- Each failure (bot offline, rate limited, not in channel, channel changed) shows a specific message; no add is silently dropped.

#### FR-6: Pause local playback on add
Adding a track from aria.fm pauses local playback, if any, and switches the now-playing bar to Mirrored Playback once the Live Queue plays. Realizes UJ-1.

**Consequences (testable):**
- No double audio: after FR-5 succeeds, local playback is paused.
- Leaving the Voice Session doesn't resume local playback automatically. [ASSUMPTION]

**Out of Scope (v1):** whole albums or playlists; "play next"/insert positions. [ASSUMPTION]

### 4.3 Song Match

**Description:** Every add, from aria.fm or a Discord `/play` (Spotify/Apple Music link or search text), goes through one matcher that finds *the song* — the album version, not a music video, live take, remix or cover — and asks the Requester rather than guess. Builds on embeddable.music's YouTube Music matcher (A1, A2). Realizes UJ-1 edge case.

#### FR-7: One matcher for every add
All adds resolve through the same Song Match logic, whatever the entry point, including the add that summons an idle Session Bot (FR-16).

**Consequences (testable):**
- A Spotify link `/play`ed in Discord and the same track added from aria.fm resolve to the same YouTube source.
- No code path queues an unfiltered YouTube search result (today's bot resolver does; A1).
- `/play` with search text first resolves to catalog metadata (title, primary artist, duration, ISRC where available), then applies FR-8. With no single clear lookup result, the Requester gets Match Candidates (FR-9). Search text never bypasses FR-8.

#### FR-8: Strict acceptance
A Song Match is confirmed only when the source is the same recording and the Session Bot can play it.

**Consequences (testable):**
- An ISRC match, when available, is accepted.
- Otherwise the source must match title (ignoring case and punctuation, but *not* version qualifiers such as Live, Remix, Acoustic, Sped Up), primary artist, and duration within a tolerance. [ASSUMPTION: tolerance set in architecture, e.g. ±3 s]
- Album-first lookup and Topic uploads are preferred over other uploads.
- Before acceptance and ranking, the matcher drops sources the Session Bot can't stream from its host: region-blocked for the host, age-restricted, members-only, premieres, livestreams and Shorts.
- On the frozen 50-track test set (OQ-3, NFR-6), the wrong-version rate among confirmed matches is 0: no music videos, live takes, remixes, covers or sped-up versions.

#### FR-9: Match Candidates
With no confirmed Song Match, the Requester chooses from ranked Match Candidates; nothing plays unconfirmed.

**Consequences (testable):**
- Ranking prefers Topic uploads over music videos and weights the difference from the duration aria.fm knows. A Topic upload within tolerance always ranks above any music video.
- The aria.fm picker shows the known duration and, per candidate, kind label, channel, duration and duration difference, with within-tolerance differences shown distinctly (A7.4). Its primary action, "Play in {channel}", queues the selection as a chosen Song Match.
- The picker opens with the top-ranked candidate pre-selected and focus on the candidate list, not the primary button. Arrow keys change the selection; Enter confirms the highlighted candidate. (D39)
- Cancel and Escape behave identically: nothing is added, and a toast says "Nothing was queued".
- The aria.fm picker has no time limit and shows no countdown: it waits until the Requester chooses, cancels, or leaves the channel (D52). The Discord-side ephemeral picker times out, adds nothing, and posts a notification that stays until dismissed. [ASSUMPTION: 60 s Discord-side timeout]
- Pickers are serialized: a later add needing a pick waits behind the open one. A chosen track is appended when chosen, after anything added meanwhile.
- A picker lives only as long as its Voice Session in that channel. Leaving or moving closes it with "You left {channel}; nothing was added"; it is never retargeted.
- With zero playable candidates, nothing is added: "No playable version found for {track}". The Discord-side picker does the same.
- The picker appears only on the surface where the add originated. In Discord only the Requester sees it, and its timeout stays well inside Discord's interaction-token lifetime.
- An idle Session Bot isn't summoned until the first track is confirmed or chosen (FR-16).

### 4.4 Voice channel tab

**Description:** The Queue panel gains tabs: **Your queue** first, then **Voice channel** whenever the Discord provider is enabled (D46, D51), showing Now Playing and upcoming Queue Entries with Requester avatars. Users remove and reorder where policy allows (FR-12, FR-22); playback isn't controllable from aria.fm (FR-15). Realizes UJ-1, UJ-2, UJ-3.

#### FR-10: Tab presence
The Voice channel tab is visible whenever the Discord provider is enabled, whether or not the user is signed in, with a state for each case (D46).

**Consequences (testable):**
- Each state in A7.1, from signed out (the promo card with **Sign in with Discord**, D46) to playback source unavailable, has distinct copy and maps to exactly one reason code (FR-21). The no-Voice-Session state carries FR-2's invite block; reconnecting marks the contents stale (FR-14).
- The tab reads "Voice channel" with the provider's identity mark in every state, with no live indicator and no channel name (the name is in the output switch, FR-13). The mark is monochrome `currentColor` and never encodes state (UX U5). (D26)
- While connected, a count badge of upcoming entries sits beside the unchanging label. It is hidden at 0, shows "99+" above 99, has the accessible name "{n} upcoming", and pulses once on each add (FR-23).
- Two permission gates are independent capabilities: mod tier (FR-17 remove/move) and may-fix-channel (FR-2 fix); the invite actions are shown to everyone with no gate (D47). Holding one never implies another.

#### FR-11: Live Queue contents
The tab shows the Live Queue in the Session Bot's order and updates live.

**Consequences (testable):**
- Adds, removals, skips and moves from Discord (`/play`, `/remove`, `/skip`, `/move`, FR-16) appear within 2 s.
- Each Queue Entry shows artwork, title, artist, duration and the Requester's avatar. Hover shows "Added by {name}" and the add's origin ("via aria.fm" or "via Discord"; the platform name is provider data). [ASSUMPTION: avatar + tooltip, per Kaylin "or at least"]
- Entries from Requesters who don't use aria.fm look identical to others.
- Names and avatars are the *server* ones (server nickname over global name over username; server avatar over user avatar). A Requester who left the server or deleted their account shows the default avatar and "Former member"; the entry stays.
- The same track may be queued more than once; each copy has its own entry ID, so an edit to one never touches another.
- A chosen Song Match shows a "Picked from candidates" chip to every viewer.

#### FR-12: Permission-aware removal
The user can remove a Queue Entry where the control policy (FR-17) allows: their own entries as any member, any entry as a mod. Reorder is FR-22; the tab has no skip or transport control. (D19, D37)

**Consequences (testable):**
- A remove control (×) appears on hover and keyboard focus only on entries the Session Bot reports the user may remove. Elsewhere it is hidden, never shown and then refused.
- Every upcoming row's right-click menu offers "Remove from {channel}". Where removal isn't allowed, the item is disabled with the reason inline: "Only the person who added it, or a mod, can remove it." (D37; satisfies ADR 0001 §5)
- Permissions come from the latest capability update (FR-18). If the Session Bot refuses a removal because a capability changed in flight, the row is restored with the reason; aria.fm never removes locally alone.
- Removal is immediate, with no confirmation. Its toast offers **Undo** for about 5 s, which restores the entry to the slot it held. (D40)
- The Now Playing entry has no remove control or menu item; ending it early is a skip, which stays in Discord (FR-17).
- Removing from aria.fm and `/remove` in Discord give the same result, enforced by the Session Bot. The tab carries no blanket "view only" label.
- Clicking an entry doesn't play it locally. [ASSUMPTION]

#### FR-26: Local actions on Voice channel rows
Add to queue, Save to Liked Songs and Go to album on a Voice channel row (including Now Playing, and dragging a row onto Your queue) act on the user's own streaming provider's copy of the track, not the YouTube source. (D35)

**Consequences (testable):**
- The entry is re-resolved to the user's active streaming provider: ISRC first, then title, primary artist and duration with FR-8's strictness.
- With no match, the items are disabled with the reason inline: "Not found on {streaming provider}." With no streaming provider signed in, the reason says to sign in to one. A drop on Your queue is refused with the same reason.
- During re-resolution, the items are disabled with "Finding it on {streaming provider}…". An item is never enabled and then fails.
- The local queue only ever receives the streaming provider's track, so it stays single-provider (ADR 0001 §8).

#### FR-22: Drag to reorder
Both queue tabs support reordering with a drag handle on each row's left edge. (D27)

**Consequences (testable):**
- The handle appears on hover and keyboard focus. From a focused handle, keyboard steps move the row, so reordering never requires a pointer (keys, boundary announcement, step batching: A8.4). Row menus offer **Move up**, **Move down** and **Move to top** under the same rules, so reordering never requires dragging either (A8.1; WCAG 2.5.7).
- A drop indicator shows exactly where the row will land before release.
- In the Voice channel tab, handles appear only on entries the user may move, and the Session Bot enforces the rule. **Members may reorder only their own entries, and only among the positions those entries already hold.** Others' entries keep their positions, so no one moves ahead in line. Mods move any entry anywhere. (D29)
- During a member's drag, entries they may not displace are dimmed and refuse the drop; keyboard steps jump between their own positions.
- A reorder is a permutation of entry IDs against the Live Queue version the user saw, never positions. If the queue changed underneath, the Session Bot re-applies it slot-preservingly or rejects it. A rejection, including one because mod tier changed (re-checked per edit), snaps the rows back with the reason. The tab always reconciles to the order the Session Bot accepted.
- Now Playing is pinned: no handle, not a drop slot. A drag whose entry starts playing mid-drag is cancelled.
- A reorder from aria.fm and the same `/move` from Discord give every member the same result within 2 s (FR-11, FR-16).

#### FR-23: Drag a track onto the Voice channel tab
A track dropped on the Voice channel tab, from Your queue or any track list, plays in the voice channel exactly as **Play in voice channel** would (FR-5, FR-9). (D27)

**Consequences (testable):**
- While the Queue panel is open, every track list in the app (artist Popular, album and playlist tracklists, search results, library) shows a drag handle on each row: the track number swaps to a grip on hover. When the panel is closed, handles disappear and rows are not draggable (D49).
- During a valid drag over the tab, the tab highlights as a drop target and the cursor shows copy, not move. Hovering never opens the tab.
- **Dropping never switches tabs**, so sequential drags need no navigation (D28). Drops and menu sends are acknowledged in place (A8.5): the tab pulses and its badge (FR-10) goes up; the source row stays put (adding is a copy) and briefly shows a "Sent to {channel}" mark; a toast names the track and channel, offering **View** only when the tab isn't showing. Adds close together collapse into one toast per channel.
- The only interruption is the Match Candidates picker (FR-9); closing it returns the user to the tab they were on.
- Dropped onto the tab, a track is appended. Dropped into the open Voice channel list, it lands where the drop indicator shows, in one motion (D50). The indicator follows FR-22's fairness rule: a member's new pick can land only beside their own picks, taking a place within their own run of slots, and anywhere else falls back to the end, so no one jumps the line. A mod can drop anywhere. The placement carries through the matcher and the Match Candidates picker. Dropping into Your queue lands anywhere.
- The tab accepts drops only in the connected and idle sub-states; otherwise the cursor shows not-allowed. The target re-evaluates on every Voice Session change, including mid-drag. The Session Bot refuses a drop that races a change (FR-5 channel ID), with copy.
- A track dropped on Your queue joins the local queue; a Voice channel row dropped there follows FR-26.

### 4.5 Mirrored Playback

**Description:** While a Live Queue plays, the now-playing bar shows its Now Playing entry with a latency-corrected position that matches what the user hears in Discord. The slider can't control the voice channel. Realizes UJ-1, UJ-3.

#### FR-13: Mirror Now Playing
When the Voice Session is connected, the Live Queue is playing, the output switch is set to the voice channel, and local playback is paused or idle, the now-playing bar shows the Now Playing entry and its Requester.

**Consequences (testable):**
- Voice-channel track changes reach the bar within 1 s.
- The left sub-line reads "{artist} · {Requester avatar} {Requester display name}" (server display name, FR-11).
- While connected, the bar shows the output switch beside volume, clear of the duration readout at every supported width, with both segments always visible and the current one filled (layout, truncation and accessible names: A8.3). It is absent in every other sub-state. (D18, D22–D25)
- *This device* resumes local playback, exits Mirrored Playback and selects Your queue. The channel segment pauses local playback, enters Mirrored Playback and selects the Voice channel tab. Assistive tech sees a two-option radio group; after switching, focus stays on the option just chosen and the outcome is announced (UX accessibility review M1).
- Starting local playback any other way also exits Mirrored Playback; the Voice channel tab keeps updating.
- If the Live Queue runs out while mirroring, the channel segment stays selected and the bar reads "Nothing playing in {channel}", never falling back silently to the local track.
- If the Voice Session ends while mirroring (the user or bot leaves, FR-19), the bar reverts to the paused local track or to empty, a toast says "Left {channel}", and the switch disappears.
- *This device* with nothing to resume leaves the bar idle and playback stopped.
- Mirrored tracks are never reported to any streaming provider. Until the Live Queue SDK ADR decides on local listening history (§6.3), nothing is recorded.

#### FR-14: Accurate position
The progress slider matches the voice channel's actual playback position.

**Consequences (testable):**
- Measured per NFR-6 against audio from the Discord desktop client in the same channel, the p95 error between slider and audible position is ≤ 250 ms over full tracks, including after pause, resume or skip. Discord mobile clients are best effort. [ASSUMPTION: p95 ≤ 250 ms; Kaylin to confirm]
- Position derives from the Session Bot's timestamps, not from time counted locally since the last event, so it doesn't drift (A5).
- Slider and duration use the Song Match source's duration, not the catalog's. An entry without catalog metadata (search text) shows the source's title, channel and thumbnail.
- The Session Bot sends a heartbeat on the change stream. With none for 5 s, the bar shows "Reconnecting to {channel}…", the slider stops, and the tab marks its contents stale. [ASSUMPTION: 5 s heartbeat window]
- On reconnect and on wake from sleep, aria.fm re-estimates the clock offset, re-checks the Voice Session and fetches a full snapshot instead of replaying missed events.

#### FR-15: Not-allowed transport
Transport controls show state but don't act on the voice channel in v1. (D13, D37)

**Consequences (testable):**
- Hovering the slider shows the `not-allowed` cursor; dragging doesn't move it.
- Play/pause/next/previous are disabled, never hidden, with the reason "Voice channel playback is controlled in Discord" on hover and keyboard focus (`control.external`, FR-21).

### 4.6 Session Bot: voice playback (embeddable.music)

**Description:** embeddable.music's bot learns to join a voice channel and play a Live Queue (most code exists unwired, A4), takes slash commands from Discord-only users, and publishes the state aria.fm shows.

#### FR-16: Voice commands
Members can `/play` (link or search text), `/queue`, `/skip`, `/pause`, `/resume`, `/remove` and `/move`. `/leave` is mod-only. (D34, D36, D55)

**Consequences (testable):**
- `/play` and Play in voice channel require the member to be in a voice channel. With the bot idle and permitted there, the add runs the matcher (FR-7–FR-9) **before** the bot joins; the first confirmed or chosen track starts as Now Playing, and aria.fm shows "embeddable.music joined {channel} and is playing “{track}”" with **View**. Otherwise the bot refuses with a specific reason: busy elsewhere in this server, not permitted (missing View Channel/Connect/Speak), or at capacity.
- Summons are serialized per server: of two simultaneous summons, the first wins and the other gets the busy-elsewhere refusal, closing any picker open for its add.
- `/queue` lists Now Playing and upcoming entries with Requester and an entry reference. `/remove` and `/move` accept that reference, which keeps pointing at the same entry when positions shift.
- `/remove` removes immediately. The bot's reply carries an **Undo** button that, for about 5 s, restores the entry to the slot it held, as in FR-12. (D40)
- `/move <entry> <position>` follows FR-22's rule exactly: members move only their own entries, among the positions those entries hold; mods move any entry anywhere. A refused move says why.
- `/leave` from a member without mod tier is refused with a reason. Any leave (`/leave`, a mod disconnect, or FR-19) discards the Live Queue. A restart or redeploy isn't a leave (FR-25).
- Spotify and Apple Music album or playlist links add their tracks, within the D56 caps (25 per add, 50 pending per Requester, 500 per Live Queue). Over a cap, the add keeps what fits and says what was left out and why. (D56)
- When each track starts, the bot posts a now-playing message to the voice channel's text chat with title, artists and Requester. (D57)
- Every add records the Requester's Discord user ID at add time.

#### FR-17: Control policy
Members can remove their own Queue Entries; mods control any entry; skipping someone else's entry is a vote.

**Consequences (testable):**
- A member without mod tier who removes or moves another member's entry is refused with a reason.
- The Session Bot evaluates mod tier at each edit, not from a sign-in cache.
- A skip of someone else's entry passes when votes reach a strict majority of the non-bot members currently in the channel. Votes are recomputed as members join or leave, and reset when the track changes. [ASSUMPTION: majority]
- The Requester or a mod skips immediately.
- Any member in the bot's voice channel may `/pause` or `/resume`. [ASSUMPTION: no vote] (D55)
- A Requester who leaves the channel keeps their entries, which still play. They can't remove or move them from aria.fm until they rejoin, because state goes only to members in the channel (FR-18).

#### FR-19: Leaves when idle, and moderator moves
The Session Bot leaves a voice channel after it has been empty of other non-bot members, or idle with an empty Live Queue, for a set time; a paused Live Queue counts as idle. Leaving discards the Live Queue (D36), and aria.fm shows the idle state (FR-10). [ASSUMPTION: 5 min]

**Consequences (testable):**
- When a mod moves the Session Bot to another voice channel of the server, the Live Queue moves with it and members of the new channel receive it (FR-18). aria.fm users left in the old channel see "embeddable.music moved to {channel}", and their sub-state becomes busy elsewhere. (D41)
- A mod disconnecting the Session Bot counts as `/leave`: the Live Queue is discarded and aria.fm shows the idle state. (D36, D41)

#### FR-18: Publish Live Queue state
The Session Bot publishes each Live Queue's state and changes, per voice channel, to authorized clients.

**Consequences (testable):**
- State includes Now Playing, position timestamps sufficient for FR-14, upcoming entries with entry IDs, the Live Queue version, Requester IDs, each add's origin (aria.fm or the platform), Song Match kind (confirmed or chosen), a heartbeat, and per-entry may-remove and may-move flags for the receiving user.
- Only clients whose Discord user is currently in that channel receive it (FR-3). Membership is re-checked on every published event, and a client's stream closes on its voice-state change, before the next event.
- Capability changes, including mod tier, reach affected clients within 2 s.
- Play-time failures and restart outcomes are published as events (FR-25).

#### FR-24: Live Queue API access
embeddable.music exposes the Live Queue to aria.fm through an authenticated API: Voice Session lookup, snapshot, change stream, add, remove, move and candidate choice (A5).

**Consequences (testable):**
- Sign-in uses OAuth2 authorization code with PKCE; a callback without a matching `state` is refused.
- Every request is authorized against the Session Bot's current voice-state cache: the requester must be in the voice channel the request names (FR-3, FR-5).
- Every refusal carries a reason code (FR-21), never a bare error status.
- Requests over per-user rate limits (set in architecture) are refused with `rate_limited` and visible copy; nothing is dropped silently.
- An expired grant produces FR-1's re-sign-in prompt.

#### FR-25: Play-time failure, restarts and source availability
An entry that can't play when it reaches Now Playing is never skipped silently, a restart never silently loses the Live Queue, and the YouTube source's availability is visible. (D33, D42)

**Consequences (testable):**
- When an entry's source fails at play time (removed, made private, throttled, extraction broken), the Session Bot tries one strict re-match (confirmed only, FR-8). If that fails, it skips the entry and publishes a failure event; the Voice channel tab and the Discord channel both show "Couldn't play {track} added by {Requester}".
- After three consecutive play-time failures, the Session Bot stops advancing and publishes the "playback source unavailable" state instead of skipping through the queue. [ASSUMPTION: three consecutive failures]
- The Live Queue, including Now Playing and its position, survives a Session Bot restart or redeploy. The bot rejoins the voice channel within N minutes and resumes the Now Playing entry near the position it had reached. [ASSUMPTION: N = 2] Meanwhile aria.fm shows the reconnecting state (FR-14).
- If the bot can't rejoin within that bound, aria.fm and the Discord channel announce the failure; it is never silent. (D42)
- yt-dlp updates automatically; an update that fails the extraction self-check rolls back to the pinned version.
- An operator kill switch turns voice playback off everywhere. While on, every Voice Session shows the `source.unavailable` copy, Play in voice channel is disabled with it, and Discord commands reply with it.

### 4.7 Live Queue role (Providers SDK)

**Description:** A new, provider-neutral SDK role keeps aria.fm's core and frontend free of anything Discord- or embeddable.music-specific (ADR 0001 §1). The Discord provider implements it in its own repository; another service could later implement it without aria.fm changes. It needs ADR 0001 amended (§6.3); A9 says why it is a new role.

#### FR-20: Role contract
The SDK defines a Live Queue role covering:
- the current Voice Session and its sub-state (§3), and members if allowed (OQ-5);
- the Live Queue snapshot and change stream: entries with entry IDs, Requester refs, add origin, Now Playing, position timestamps, Live Queue version and heartbeat;
- per-entry capabilities for the requesting user;
- the actions add (carrying the channel ID), remove, move and candidate choice, with Match Candidates;
- provider data for copy: agent name, platform name, place (channel) name and container (server) noun; the identity mark; the install URL; and help content for fixes the user can make;
- reason codes with typed parameters (FR-21).

**Consequences (testable):**
- The mock provider implements the role, and the conformance kit tests it.
- aria.fm's core and frontend contain no strings, IDs or branches naming Discord or embeddable. Provider-specific nouns (embeddable.music, Discord, the channel name, Discord-side fix steps, the invite URL) arrive only as provider data, interpolated into aria.fm-owned templates. A CI grep check enforces this and is shown failing on a planted "embeddable" string before it lands.

#### FR-21: Capabilities with reasons
The provider reports every Live Queue action it can't perform as a capability "no" with a reason code. Session-level "no"s (transport) and menu items are shown disabled with the reason. Per-row hover affordances (remove ×, drag handle) are hidden where the capability is "no", and the same action in the row's menu is disabled with the reason, which satisfies ADR 0001 §5. (D37)

**Consequences (testable):**
- v1 declares add = yes (subject to sub-state); remove = **per item** (yes on entries the user may remove under FR-17, otherwise no with `item.not_owner`); reorder = **per item** (FR-22); skip, seek, pause = no, with `control.external`.
- Every reason code has aria.fm-owned copy with provider-supplied parameters (`{agent}`, `{platform}`, `{channel}`, `{track}`, `{Requester}`). The v1 codes and copy are A7.2; names stay provisional until the Live Queue SDK ADR.
- Changing a capability to yes in a future provider needs no aria.fm UI change for the control to appear enabled. [ASSUMPTION; FR-15 transport controls exist but are disabled]

### Cross-cutting NFRs

- **NFR-1 Platform terms.** No automation of any user's Discord account and no undocumented Discord endpoints; the Session Bot or documented OAuth scopes take every Discord action. (D1) YouTube's terms are a separate, accepted risk (§6.4, D33).
- **NFR-2 No silent failure.** Every state where the feature can't work has visible, specific copy (AGENTS standing constraint 5; A7): signed out; no Voice Session, including servers without embeddable.music; bot not permitted; bot busy elsewhere; bot moved by a mod; at capacity; bot offline or unreachable; stream stale or reconnecting; bot failed to rejoin after a restart; rate limited; channel changed during an add; no match, cancelled or timed-out pick; couldn't play an entry; playback source unavailable; and no match on the user's streaming provider (FR-26).
- **NFR-3 Privacy.** aria.fm receives only data for the user's voice channel (FR-3) and doesn't persist members' Discord IDs, names and avatars beyond a session cache. [ASSUMPTION] Proof: inspect aria.fm's on-disk state after a session ends, from outside the app, and record the result in the verification doc (NFR-8).
- **NFR-4 Capacity.** The Session Bot's heavy lifting runs on a dedicated, higher-resource host (D45, superseding D11): voice connections, transcoding, source extraction and the matcher, at minimum. The Discord gateway and command handling may stay on embeddable.music's existing infrastructure. Architecture decides the split and states the dedicated host's concurrent-voice-channel ceiling; past it, the bot refuses new joins with the at-capacity reason (FR-2, FR-10) rather than degrade audio for everyone.
- **NFR-5 Audio quality.** No audible stutter: zero Opus frame underruns over a 60-minute session with the host at its NFR-4 ceiling. Architecture sets the instrument. [ASSUMPTION: zero underruns over 60 minutes at the ceiling]
- **NFR-6 Proof.** Isolation and permissions (FR-3, FR-12, FR-17, FR-22), sync accuracy (FR-14) and match quality (FR-8) are proven in a real Discord server, with a real second account, from outside the system that produced them (AGENTS standing constraints 3, 4, 6). Device or mock proofs don't close these. The procedures in A10.1–A10.3 are part of this NFR: guard-removed failing runs before every permission probe; sync read from pixels or an external recording, never app logs, over at least 20 tracks on real hardware per desktop OS [ASSUMPTION: at least 20 tracks]; and a match-quality set frozen with independent labels before any matcher change. FR-2's not-permitted state stays behind its `bd gate` until verified in a real server (OQ-9).
- **NFR-7 Branding.** User-facing copy, including the provider's manifest and parameters, says aria.fm and embeddable.music in full: never bare "aria", "the embeddable bot" or "embeddable.bot" (the internal codename, §3).
- **NFR-8 Proof discipline across repositories.** The AGENTS proof rules (gates, close tokens, verification records, coverage floors, named human-owned steps) apply in aria.fm, the Discord provider's repository and embeddable.music, as listed in A10.4.
- **NFR-9 Accessibility.** Every pointer interaction has a keyboard equivalent (FR-22, FR-23 via Play in), and every drag has a single-pointer alternative (FR-22 row-menu Move items). The aria.fm surfaces impose no time limit a user can't pause (FR-9, D52). Toasts are announced as status messages. Disabled reasons are reachable by keyboard and screen reader. With reduced motion requested, the tab pulse, sent-marker fade and equalizer animation don't animate.

## 5. Non-Goals (Explicit)

- Controlling third-party music bots (Jockie Music, Lara, others). (D2)
- Interactive control of voice channel playback from aria.fm (seek, pause, skip) in v1. Queue editing — remove (FR-12) and reorder (FR-22) — is in scope; transport isn't. It may come later, "thoughtfully designed before implementing." (D13)
- Streaming aria.fm's own provider audio (e.g. Spotify) into Discord. Rebroadcasting isn't permitted; the Session Bot plays from YouTube via Song Match (risk accepted, §6.4).
- Listen-along: aria.fm playing the voice channel's track locally on the user's own provider.
- Seeing Live Queues of voice channels the user isn't in.
- A Discord Activity (in-Discord embedded app).
- A mixed-provider local queue. Add to queue from a Voice channel row puts the user's streaming provider's matched track in the local queue, never the YouTube source (FR-26, D35). Live Queue entries never play locally through the Live Queue.
- Multi-select drag in v1; sequential single-track drags are the supported flow. (D28)

## 6. MVP Scope

### 6.1 In Scope

- Discord sign-in in Preferences (§4.1), given the Providers-in-Preferences epic.
- Voice Session detection with all sub-states, and isolation.
- Play in voice channel on single tracks, including Your queue rows (FR-4).
- Song Match hardening and Match Candidates, in aria.fm and Discord.
- Voice channel tab with permission-aware remove and undo (FR-12) and slot-preserving reorder (FR-22). Kaylin chose remove and reorder for v1 in the mock review (D19, D27, D29; A9).
- Drag handles and reorder in both queue tabs (FR-22); drag onto the Voice channel tab (FR-23).
- Local actions on Voice channel rows via re-resolution (FR-26).
- Mirrored Playback with latency-corrected position and a visible stale state.
- Session Bot voice playback; slash commands including `/move` and mod-only `/leave`; control policy; moderator moves; state publishing; the Live Queue API; play-time failure handling; Live Queue persistence across restarts.
- Live Queue SDK role, mock, conformance tests.
- A footer-notes mention on both products' sites. [ASSUMPTION]

### 6.2 Out of Scope for MVP

- Albums and playlists from aria.fm's Play in voice channel (v2; likely the first ask). The bot itself accepts them from Discord and the embeddable.music Activity, capped (D56).
- Vote-skip from aria.fm (v2, once v1 shows how people use the tab).
- Server-configurable control policies (v2).
- Other platforms' live queues (a later provider implementing the same role).

### 6.3 Dependencies

- `aria.fm-lf48.3.5` (queue on SDK types): the Voice channel tab builds on the SDK queue model.
- `aria.fm-lghp` (Providers in Preferences): home for Discord sign-in; needs the same manifest identity mark.
- **Live Queue SDK ADR** in `aria.fm-sdk/docs/adr/`, amending ADR 0001. It decides five things (detail and affected sections: A6): provider-parameterized reason codes; a manifest identity mark; the canonical actions Play in, Remove from and Reorder; the Live Queue as a provider-owned remote collection; and whether mirrored plays enter local listening history.
- The Discord provider runs at trust tier **official**, in-process (ADR 0001 §12), declaring `discord.com` and `api.embeddable.music` as its network domains.
- Discord developer approval of the Session Bot's privileged intents once it is visible to more than 10,000 users (A3).
- **YouTube as the playback source, through yt-dlp** (external, unversioned by us; §6.4).

### 6.4 Risks

| Risk | Decision / mitigation |
|---|---|
| **YouTube terms of service.** The Session Bot streams YouTube audio, which YouTube's terms don't permit; large public music bots have been shut down over it. | Accepted knowingly as the norm for music bots (D33); not a launch blocker. The operator kill switch limits exposure (FR-25). |
| **yt-dlp breakage.** YouTube changes break extraction regularly. | Auto-update with a pinned fallback; a visible "playback source unavailable" state; one strict re-match, then a visible "couldn't play" (FR-25). |
| **Discord privileged-intent review.** Required once the app is visible to more than 10,000 users; embeddable.bot already requests MESSAGE_CONTENT for sharing. | The voice feature needs only GUILD_VOICE_STATES, which isn't privileged; mod tier is re-checked by REST, not the privileged member intent (FR-17). Approval is a dependency (§6.3). |
| **One voice connection per server.** A bot account can be in only one voice channel per server. | Stated as a constraint (§3) and made visible by the busy-elsewhere sub-state (FR-2). Multiple bot accounts: OQ-4. |
| **Host capacity.** Voice, transcoding and source extraction are CPU- and bandwidth-heavy; today's bot host (Fly `shared-cpu-1x`, 256 MB) cannot carry them. They move to a dedicated, higher-resource host (D45). | A stated ceiling, refusal past it (NFR-4), and an audio-quality bound (NFR-5). |

## 7. Success Metrics

**Primary**
- **SM-1: Side-chat round trips avoided.** Among aria.fm users with a Voice Session, the share of their Live Queue adds made from aria.fm rather than Discord. Target ≥ 70% after four weeks. Validates FR-4, FR-5.

**Secondary**
- **SM-2: Match trust.** Share of adds that resolve to a confirmed Song Match without candidates; target ≥ 90%. Quality half: in a monthly audit of 50 confirmed production matches, judged independently of the matcher as in NFR-6, the wrong-version rate is < 1%. [ASSUMPTION: monthly audit of 50] A user-facing "report wrong song" action is OQ-13. Validates FR-7–FR-9.
- **SM-3: Sync fidelity.** Slider error in the NFR-6 test, p95 ≤ 250 ms, the same bound as FR-14. Validates FR-14.
- **SM-4: Cross-product reach.** Servers using the Session Bot for voice where at least one member queues from aria.fm. Tracked, no v1 target (OQ-14).

**Counter-metrics (do not optimize)**
- **SM-C1: Candidate prompts.** Don't raise SM-2 by loosening FR-8; a wrong song is worse than a question. Counterbalances SM-2.
- **SM-C2: Queue domination.** Don't celebrate aria.fm users' adds crowding out Discord-only members; watch the share of Live Queue entries by Requester. Counterbalances SM-1.

## 8. Open Questions

None blocks the next phase (D43). Each names its owner and revisit point.

- **OQ-1** User-facing feature and marketing name (tab title "Voice channel" is settled, D26). Also: may aria.fm own "voice channel" as a generic noun, or should the provider supply the place kind, as it does "server" (FR-20)? *Owner: Kaylin; revisit before launch copy.*
- **OQ-2** Voice presence comes from the Session Bot's gateway (decided; FR-2, A5). Remaining: the lookup API's transport and authentication, and whether api.embeddable.music accepts the Discord token directly or exchanges it for its own session token (so the core keyring holds two secrets). *Owner: Winston (architecture); revisit at `bmad-create-architecture`.*
- **OQ-3** The 50-track matching test set: who curates it, and which hard cases it includes (live albums, remasters, K-pop with separate MV uploads, regional variants). Its curation and freezing gate FR-8's proof (NFR-6). *Owner: Kaylin; revisit before launch.*
- **OQ-4** One bot account across all servers, or sharded? Are multiple bot accounts in scope, to serve more than one voice channel per server? Where is the gateway / heavy-lifting split drawn on the dedicated host (D45), and what is its concurrency ceiling (NFR-4)? A separate audio node driven by the gateway bot (the Lavalink pattern) is the conventional shape; weigh it against the voice-transport spike (embeddable.music-ref-2d1.1.1). *Owner: Winston; revisit at `bmad-create-architecture`.*
- **OQ-5** What, if anything, does the tab show for members listening without queueing? The mock's avatar stack ("4 in channel · embeddable.music") depends on this and on NFR-3. *Owner: Sally (UX); revisit at `bmad-ux`.*
- **OQ-6** Does Mirrored Playback appear in system media controls (MPRIS/OS now-playing), or stay within the window? *Owner: Sally; revisit at `bmad-ux`.*
- **OQ-7** First-run and signed-out journey: is Play in voice channel shown to users not signed in with Discord, and with what call to action (in-context "Sign in with Discord", or Preferences only)? Include an embeddable.music user discovering aria.fm this way. *Owner: Sally; revisit at `bmad-ux`.*
- **OQ-8** *Resolved by D29 (FR-22):* member reorder is slot-preserving.
- **OQ-9** Does the Session Bot receive voice-state events for channels it can't view (making the not-permitted sub-state detectable), or do they look like "no Voice Session"? Gated real-server test (NFR-6). *Owner: Winston; revisit at `bmad-create-architecture`; closes only via the gated test.*
- **OQ-10** `/play` with a direct YouTube or YouTube Music URL: accept it as a chosen Song Match after the playability check, or re-match it through FR-8? *Owner: Winston; revisit at `bmad-create-architecture`.*
- **OQ-11** *Resolved by D41 (FR-19, FR-3):* the Live Queue follows a mod's move, with a notice to the old channel; a mod disconnect counts as `/leave`. Server-mute isn't covered by D41 and is deferred (§8.1).
- **OQ-12** *Resolved by D42 (FR-25):* the Live Queue survives a restart or redeploy; a failed rejoin is announced. The rejoin bound N stays open, assumed 2 minutes in FR-25. *Owner of N: Winston; revisit at `bmad-create-architecture`.*
- **OQ-13** Should Queue Entries offer "report wrong song" (aria.fm row menu and Discord), feeding SM-2 alongside the audit? *Owner: Kaylin; revisit after the first real sessions.*
- **OQ-14** SM-4's target and instrument (for example aria.fm Discord sign-ins originating from the bot's invite or help copy), and which product's telemetry measures SM-1 and SM-4. *Owner: Kaylin; revisit after the first real sessions.*
- **OQ-15** *Resolved by D39 (FR-9):* the picker pre-selects the top candidate and focuses the list; Enter confirms the highlighted one.
- **OQ-16** *Resolved by D40 (FR-12, FR-16):* removal is immediate, with an Undo of about 5 s in aria.fm and in Discord.

### 8.1 Deferred edge cases

Medium and low edge cases not folded into this draft, by ID in `review-edge-cases.md`: EC-09 (two aria.fm clients on one Discord account), EC-12 (Stage, AFK and full channels), EC-19 (Requester renames mid-session), EC-42 (pause on add after the user chose *this device*), EC-45 (clock steps and noisy offset estimates), EC-46 (volume's effect during Mirrored Playback). Also deferred: a mod server-muting the Session Bot (outside D41).

## 9. Assumptions Index

- §4.1 FR-2 — 3 s Voice Session detection target.
- §4.2 FR-6 — Local playback isn't auto-resumed on leaving.
- §4.2 FR-6 — Single tracks only; no albums/playlists/insert positions in v1.
- §4.3 FR-8 — Duration tolerance set in architecture (e.g. ±3 s).
- §4.3 FR-9 — 60 s timeout on the Discord-side candidate picker (the aria.fm picker has none, D52).
- §4.4 FR-11 — Requester shown as avatar + name tooltip.
- §4.4 FR-12 — Clicking an entry doesn't play it locally.
- §4.5 FR-14 — p95 ≤ 250 ms sync target.
- §4.5 FR-14 — 5 s heartbeat window before the stale state.
- §4.6 FR-17 — Vote-skip passes at a strict majority of non-bot members.
- §4.6 FR-19 — 5 min idle leave.
- §4.6 FR-25 — Three consecutive play-time failures trigger "playback source unavailable".
- §4.6 FR-25 — The Session Bot rejoins within N = 2 minutes after a restart or redeploy (OQ-12).
- §4.7 FR-21 — Future capability changes need no UI change.
- NFR-3 — No persistence of member identity beyond session cache.
- NFR-5 — Zero Opus frame underruns over 60 minutes at the capacity ceiling.
- NFR-6 — Sync proof over at least 20 tracks.
- §6.1 — Footer-notes marketing mention on both sites.
- §7 SM-2 — Monthly audit of 50 confirmed matches.
