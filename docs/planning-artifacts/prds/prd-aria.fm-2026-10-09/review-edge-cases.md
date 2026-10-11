---
title: "Edge-case review — External Live Queues PRD"
reviewed: prd.md (draft, 2026-10-09) with addendum.md and .decision-log.md (D1–D32) as context
method: bmad-review-edge-case-hunter (exhaustive path/boundary enumeration; only unhandled paths reported)
date: 2026-10-09
---

# Edge-case review: External Live Queues

Scope: every state, transition and boundary implied by FR-1 to FR-23 and NFR-1 to NFR-7. A path is listed only when the PRD, the addendum and the decision log give it no explicit handling. Paths already covered are left out (for example FR-1 revoked grant, FR-5 "not in channel" refusal, FR-23 drop with no Voice Session, OQ-9 voice states in channels the bot can't view).

Severity scale: **critical** = breaks a stated privacy or fairness invariant, or plays into the wrong room. **high** = a core flow reaches an undefined or silently failing state. **medium** = visible inconsistency or a gap that architecture/UX must decide. **low** = polish or rare.

## Summary

| Severity | Count |
|---|---|
| critical | 3 |
| high | 13 |
| medium | 23 |
| low | 8 |
| **total** | **47** |

---

## A. Voice Session state machine and transitions

**EC-01 · Glossary / FR-2 / FR-10 / FR-13 / FR-23 · high**
- Scenario: the user is in a channel where the bot is idle (not connected). FR-2 enables "Play in {channel}" there, but the Glossary says a Voice Session exists only where the Session Bot *is connected*.
- Why unhandled: every FR keyed on "has a Voice Session" becomes ambiguous in the bot-idle and bot-not-permitted states. That covers the FR-4 label, the FR-13 output switch, the FR-23 drop acceptance, the FR-10 icon dimming and the FR-5 add. For example, does the tab accept drops when the bot is idle?
- Resolution: redefine Voice Session as "the user's presence in a voice channel in a server with the Session Bot". Add a sub-state field (connected / idle / not-permitted / busy-elsewhere / at-capacity) and give each FR a row per sub-state.

**EC-02 · FR-2 / FR-10 / FR-16 · high**
- Scenario: the bot is already playing in channel B of the same server, and the user is in channel A.
- Why unhandled: FR-16 refuses this case, but FR-10's seven states have no "bot busy in another channel here". The user sees either "bot idle" (Play in enabled, then refused) or a state with no copy. That contradicts the FR-12 principle "never shown and then refused".
- Resolution: add a "bot busy elsewhere in this server" state with disabled Play in and copy naming the problem, without leaking B's name or contents (FR-3).

**EC-03 · FR-16 / FR-2 · medium**
- Scenario: two users in different idle-bot channels of one server summon the bot at the same moment, either both from aria.fm or one from aria.fm and one via `/play`.
- Why unhandled: the PRD doesn't say who wins, or what happens to the loser's pending add or open Match Candidates picker.
- Resolution: the server serializes summons per guild. The loser gets the EC-02 refusal, and any pending candidate picker for that add is cancelled with copy.

**EC-04 · FR-5 / FR-23 · critical**
- Scenario: the user moves from channel A to channel B while dragging a track, or between choosing Play in and the server receiving it.
- Why unhandled: neither FR says which channel the add targets. The label and drop target were bound to A, but the add can land in B, in front of a different group. The coalesced toast can also say "3 tracks added to A" when one went to B.
- Resolution: every add carries the voice-channel ID shown to the user. The server refuses on mismatch and the client re-prompts with the new channel name. Toasts coalesce per channel ID.

**EC-05 · FR-23 · medium**
- Scenario: the Voice Session ends (user leaves, bot leaves via FR-19, bot kicked) while a drag is hovering over the Voice channel tab.
- Why unhandled: FR-23 defines drop refusal only for a session that was already absent when the drag began. It doesn't say the highlight must revoke mid-drag, or what a drop in that same instant does.
- Resolution: the drop target re-evaluates on every session change and switches to the not-allowed cursor at once. A drop that races the change gets the EC-04 server refusal with copy.

**EC-06 · FR-9 · high**
- Scenario: the user leaves or moves channel while the aria.fm Match Candidates picker is open, then picks a candidate.
- Why unhandled: the picker's lifetime isn't tied to the Voice Session. Choosing a candidate either queues into A (the user is no longer there, so it's refused) or into B (not what was shown).
- Resolution: close pickers when their channel's session ends, with copy ("You left ✌️・ｖｉｂｉｎｇ; nothing was added"). Never retarget a picker.

**EC-07 · FR-2 / FR-18 / FR-19 · high**
- Scenario: a moderator drags the Session Bot into another voice channel, or disconnects it from voice. Variants: the bot is kicked from the guild, a mod server-mutes or suppresses it, or the voice region changes and it reconnects.
- Why unhandled: a Live Queue is "per voice channel", so it isn't defined whether the queue follows the bot or is destroyed. The old channel's members lose their session with no copy. The new channel inherits Requesters who aren't present. A muted bot keeps "playing" and Mirrored Playback keeps advancing while nobody hears anything.
- Resolution: specify the bot's response to each forced voice-state change: on a move, either the queue follows or the bot returns; on disconnect, the queue is kept for N minutes; on mute, playback pauses and publishes a "muted" state. Each has visible copy (NFR-2).

**EC-08 · FR-10 "bot unreachable" / FR-18 · high**
- Scenario: the Session Bot process restarts, the gateway reconnects, or the host is redeployed during a session.
- Why unhandled: the PRD doesn't say whether the Live Queue (entries, Requesters, chosen matches, position) survives a restart. Nor does it say what Mirrored Playback shows during the outage, or how the voice-state cache is rebuilt. A user who joined during the outage gets no join event, and FR-2 only times *join* events.
- Resolution: state queue durability across bot restarts. During an outage, freeze the slider with an "unreachable" overlay. On reconnect, require a full snapshot rather than event replay.

**EC-09 · FR-2 / FR-5 / FR-6 / FR-9 / FR-13 · medium**
- Scenario: two aria.fm clients (desktop and laptop) are signed into the same Discord user.
- Why unhandled: FR-6 pauses local playback only on the client that made the add, so the other can keep playing (double audio). It isn't said which client shows the Match Candidates picker or whether answering it on one closes it on the other. FR-13's output switch state isn't defined across clients.
- Resolution: pickers are scoped to the originating client, and resolving one notifies all clients. Optionally, mirroring is per client, with no cross-client local pause, and the PRD says so.

**EC-10 · FR-14 / NFR-6 · medium**
- Scenario: the user hears the voice channel on Discord mobile, or on another machine, while aria.fm runs on desktop.
- Why unhandled: the FR-14 output-latency constant is calibrated against "the Discord client". Mobile and cellular jitter buffers differ, so the ±250 ms claim holds only for the calibrated client type.
- Resolution: state which Discord client FR-14 is measured on, and say the latency term is per-platform or best-effort for other clients.

**EC-11 · FR-1 / FR-2 · low**
- Scenario: aria.fm is signed into Discord account X while the user sits in voice as account Y (an alt account).
- Why unhandled: the copy says "Join a voice channel…" while the user believes they're in one.
- Resolution: the no-Voice-Session copy shows the signed-in Discord identity (avatar and name).

**EC-12 · FR-2 / FR-16 · medium**
- Scenario: the user is in a Stage channel (audience), the guild AFK channel, or a channel at its user limit.
- Why unhandled: "bot not permitted" covers only missing Connect, Speak or View. A full channel blocks the bot unless it has Move Members. Stage channels need the bot to become a speaker. AFK channels suppress audio.
- Resolution: add "channel full" and "unsupported channel type" reasons to the not-permitted state, or exclude these channel types explicitly.

**EC-13 · FR-3 / FR-18 · critical**
- Scenario: the user leaves or is moved out of channel A while their change stream is open.
- Why unhandled: FR-18 authorizes clients "currently in" the channel, but it doesn't say whether that's checked per event or only at subscribe time. The FR-2 3 s window also implies A's entries and Requesters can keep flowing to a non-member.
- Resolution: the server re-checks voice membership on every published event and closes the stream on the voice-state change, before the next event. The NFR-6 isolation proof includes the "moved mid-stream" case.

**EC-14 · FR-19 · medium**
- Scenario: the idle-leave timer fires while the queue is non-empty but the channel holds only other bots, while a Requester is mid-picker, or while the bot is paused.
- Why unhandled: it isn't said whether "other members" excludes bots, whether a paused bot counts as idle, or whether the queue is discarded or kept when the bot leaves. Everyone leaving and coming back two minutes later is a common case.
- Resolution: "other members" means non-bot members. Paused counts as idle. State whether the queue is discarded on leave or retained for N minutes.

## B. Live Queue, Requesters and editing

**EC-15 · FR-16 / FR-17 · high**
- Scenario: any member runs `/leave` while others have queued tracks.
- Why unhandled: FR-17's control policy covers remove and skip, not `/leave`. One member can wipe everyone's queue and end every aria.fm user's Mirrored Playback.
- Resolution: `/leave` is mod-only, or a vote, or allowed only when the caller is the last non-bot member.

**EC-16 · FR-17 · medium**
- Scenario: a vote-skip in a channel with one or two non-bot members, with deafened or AFK members, with members leaving mid-vote, or with the track ending before the vote resolves.
- Why unhandled: "majority" doesn't say > 50% or ≥ 50%, which members count, or whether votes carry across a membership change or a track change.
- Resolution: define strict majority over current non-bot, non-deafened members. Votes are recomputed on membership change and reset on track change.

**EC-17 · FR-12 / FR-17 / FR-18 · medium**
- Scenario: a Requester leaves the channel or the server while their entries are still queued.
- Why unhandled: the entries' fate (stay, removed, skipped when reached) isn't specified. The Requester can no longer remove their own entries from aria.fm, because FR-18 sends no state to non-members. The skip-vote denominator also changes.
- Resolution: entries stay and play. Their Requester loses remove and reorder until they rejoin, and the PRD says this explicitly.

**EC-18 · FR-11 · medium**
- Scenario: a Requester deletes their Discord account, leaves the guild (no guild nickname or avatar), or has no avatar at all.
- Why unhandled: FR-11 gives a precedence chain but no terminal fallback. An entry may render with a broken avatar and an empty tooltip.
- Resolution: fall back to the default Discord avatar and "Former member", and keep the entry.

**EC-19 · FR-11 / NFR-3 · low**
- Scenario: a Requester changes nickname or avatar mid-session.
- Why unhandled: the PRD doesn't say whether names resolve live or at add time, or how stale the session cache may be.
- Resolution: resolve live from the bot's member cache, with a staleness bound such as 60 s.

**EC-20 · FR-11 / FR-12 / FR-22 · medium**
- Scenario: the same track is in the queue twice, from the same or different Requesters.
- Why unhandled: duplicates are neither allowed nor refused. If remove and reorder key on the track, removing one copy removes or moves the wrong one.
- Resolution: duplicates are allowed. Every Queue Entry has a server-issued entry ID, and all edits address entry IDs.

**EC-21 · FR-22 / D29 · critical**
- Scenario: a member reorders their own slots [2,5,6] while another member's add, remove or skip shifts positions concurrently. A Discord `/remove 5` issued from a stale `/queue` listing hits the same race.
- Why unhandled: the PRD doesn't say whether a reorder is expressed as indices or IDs, or what happens when the base state changed. Applying index-based moves to a shifted queue can displace other members' entries, which breaks the D29 "no one moves ahead" invariant, or removes the wrong track.
- Resolution: a reorder is a permutation of the member's own entry IDs against a queue version. The server re-applies it slot-preservingly to the current state or rejects it. The client snaps back with copy. `/remove` accepts entry references that survive shifts.

**EC-22 · FR-12 / FR-22 / FR-17 · high**
- Scenario: a mod is demoted, or a member is promoted, mid-session, including while dragging.
- Why unhandled: per-item capabilities (FR-21) have no propagation-latency requirement. The "existing embeddable tier" comes from permission bits read at OAuth time (`auth.go:501-521`), and live role-change events need the privileged GUILD_MEMBERS intent, which the addendum assumes the voice feature won't need. So FR-12's "never shown and then refused" can't hold.
- Resolution: the server re-evaluates tier at each edit (via REST, not intents). Capability updates are pushed within 2 s. A refused drop rolls back with a reason. Relax FR-12's wording to "not shown when known to fail".

**EC-23 · FR-12 / FR-22 · medium**
- Scenario: the user removes or reorders the Now Playing entry, a mod drags an entry above Now Playing, or an entry becomes Now Playing mid-drag.
- Why unhandled: it isn't said whether removing Now Playing equals skip (bypassing the vote for non-Requesters is fine, but the semantics aren't stated), or whether Now Playing is a reorderable slot ("anywhere" for mods).
- Resolution: Now Playing is pinned (not draggable, not a drop slot). Removing it is a skip under FR-17 rules. A drag on an entry that starts playing is cancelled.

**EC-24 · FR-22 · low**
- Scenario: a member presses Alt+Up/Down with only one own entry, or at their first or last own slot.
- Why unhandled: no feedback is defined for the no-op.
- Resolution: announce "no earlier position you can move to" via the live region and keep focus.

**EC-25 · FR-22 / rate limits · medium**
- Scenario: rapid Alt+Up presses or fast sequential drags, where each step is a server reorder request.
- Why unhandled: there's no debounce or batching, and per-user rate limits leave the UI showing an order the server never accepted.
- Resolution: coalesce keyboard steps into one reorder per 300 ms of idle. The UI reconciles to the server's order on refusal.

**EC-26 · FR-5 / FR-23 / SM-C2 · low**
- Scenario: one user drops 200 tracks in a row, or the queue grows without bound.
- Why unhandled: there's no per-user cap or maximum queue length, so SM-C2's domination concern has no guard.
- Resolution: set a per-Requester pending-entry cap and a queue maximum, each refused with copy.
- **Resolved by D56** (2026-10-11): 25 per add, 50 pending per Requester, 500 per Live Queue; partial adds say what was left out.

**EC-27 · FR-11 / FR-23 · low**
- Scenario: the tab count badge at 0, or above 99.
- Why unhandled: FR-23 has the label "carry a count" with no boundary rule.
- Resolution: hide the count at 0 and cap the display at "99+".

## C. Song Match

**EC-28 · FR-7 / FR-8 / FR-16 · high**
- Scenario: Discord `/play` with free search text, which has no artist field, no reference duration and no ISRC.
- Why unhandled: FR-8's strict test needs a title, primary artist and duration, and FR-9 ranks by "the duration aria.fm already knows". None exists for search text, so every search-text `/play` either always falls to candidates or silently bypasses FR-8, which contradicts FR-7.
- Resolution: define a search-text path. Resolve the text to catalog metadata first (via a YouTube Music song search), then apply FR-8, or always show candidates, and say which.

**EC-29 · FR-7 / FR-16 · high**
- Scenario: `/play` with a direct YouTube or YouTube Music URL, or with a Spotify or Apple Music album or playlist link.
- Why unhandled: FR-16 says "link" but FR-7 and FR-8 don't say whether an explicit YouTube URL is accepted as-is (it's already the source) or re-matched. Multi-track links aren't addressed on the Discord side (only aria.fm albums are out of scope).
- Resolution: a direct YouTube URL is a "chosen" match, not re-matched. Album and playlist links are refused in v1 with copy, or enqueued per track, and the PRD says which.

**EC-30 · FR-4 / FR-8 · medium**
- Scenario: Play in on a podcast episode, audiobook chapter or local file in aria.fm.
- Why unhandled: FR-4 says "every single-track action surface". Non-music items have no recording to match, and strict matching will always fail or find garbage candidates.
- Resolution: limit Play in to music tracks. On other items, show it disabled with the reason "Only songs can be played in a voice channel".

**EC-31 · FR-8 / FR-9 · high**
- Scenario: the best source is region-blocked for the bot host, age-restricted, members-only, a premiere, a livestream or a Short.
- Why unhandled: the matcher can confirm a source the bot can't stream. FR-8 has no playability check, so the failure surfaces only at play time (EC-32).
- Resolution: the matcher filters out unplayable sources (region from the bot host, age gate, live) before accept and before ranking candidates.

**EC-32 · FR-16 / FR-18 / NFR-2 · high**
- Scenario: a source is removed, made private or throttled after queueing, or yt-dlp extraction breaks when the entry reaches Now Playing. A run of such entries can cascade into rapid skips.
- Why unhandled: no FR covers play-time failure. It isn't said whether the entry is skipped, retried or re-matched, or how the Requester and the tab are told. A silent skip violates NFR-2.
- Resolution: on a play-time failure, try one re-match (confirmed only). Otherwise skip and publish a "couldn't play" event that the tab and the Discord channel show, naming the track and the Requester. Rate-limit cascades.

**EC-33 · FR-9 / NFR-2 · medium**
- Scenario: the matcher finds zero candidates (obscure track, regional catalog).
- Why unhandled: FR-9 assumes a ranked list exists. NFR-2 lists "no match" without defining the copy or the flow.
- Resolution: show "No playable version found for {track}" and add nothing. The Discord-side picker does the same.

**EC-34 · FR-9 / FR-23 / D28 · high**
- Scenario: in the D28 sequential-drag flow, three drops in a row where two need the candidate picker, possibly while the user has aria.fm minimized or is away.
- Why unhandled: it isn't said whether pickers stack, queue or replace each other. Nor is it said whether a pending track holds its queue position or appends when chosen (after later drops), or how "timing out… says so" reaches a user who isn't looking. The bot-idle summon may also join, then the picker times out, leaving the bot in an empty channel.
- Resolution: pickers queue one at a time. A chosen track appends when chosen, and the PRD says so. On timeout, post a persistent notification (not only a transient toast). Don't summon the bot until the first track is confirmed or chosen.

**EC-35 · FR-9 · medium**
- Scenario: a Discord-side picker for a Spotify link `/play`ed by a user who doesn't use aria.fm, or by an aria.fm user `/play`ing in Discord.
- Why unhandled: Discord ephemeral interaction tokens expire after 15 min and need the interaction response. The PRD doesn't say whether an aria.fm user who `/play`s from Discord sees the picker in Discord, in aria.fm or in both. The case where the Requester leaves the channel before choosing isn't covered either.
- Resolution: the picker appears only on the surface where the add originated. It's invalidated on the Requester leaving (EC-06). The 60 s timeout stays well under the token lifetime.

**EC-36 · FR-5 / FR-11 · medium**
- Scenario: the matcher takes longer than 2 s (ytmusicapi slow or erroring) for a track that ends up confirmed.
- Why unhandled: FR-5's 2 s target covers only confirmed matches. There's no "resolving" state in the tab or the toast, so the add looks dropped, and a second attempt makes a duplicate.
- Resolution: show a pending entry ("Finding the song…") at once. Time out the matcher at N s into candidates or an error.

**EC-37 · FR-11 / FR-13 / FR-14 · medium**
- Scenario: a chosen candidate's duration differs from the track metadata (for example, an 8 s intro), or a Discord-added entry has metadata only from YouTube.
- Why unhandled: the PRD doesn't say whether the slider, the entry's duration and the artwork come from the provider metadata or from the Song Match source. With the metadata duration, the slider finishes early or late. FR-11 also requires artwork and artist for every entry, which a search-text entry may not have.
- Resolution: the slider and the duration readout use the source duration. The publish state carries display metadata with a defined fallback (source title and channel thumbnail).

**EC-38 · FR-4 (Add to queue on Voice channel rows) · medium**
- Scenario: "Add to queue" (local) on a Voice channel row that a Discord-only member added, especially with search text or a YouTube URL, or while aria.fm is signed out of every streaming provider.
- Why unhandled: this needs a reverse match from the YouTube source to the user's streaming provider, and no FR defines it, nor the no-match or signed-out outcome.
- Resolution: reverse-match via ISRC or title+artist on the user's provider. If there's no match or no provider, show the action disabled with a reason.

## D. Mirrored Playback and sync

**EC-39 · FR-13 / FR-6 · medium**
- Scenario: the Now Playing entry ends while local playback is paused and the Live Queue becomes empty. A related case: the user selects the channel segment of the output switch while nothing is playing in the voice channel.
- Why unhandled: FR-13's condition ("Live Queue is playing") turns false, but the bar's content isn't defined. It could show the paused local track, an empty bar, or "Nothing playing in ✌️・ｖｉｂｉｎｇ". Selecting the channel segment pauses local playback and mirrors nothing.
- Resolution: define a "voice channel idle" bar state that keeps the channel segment selected with copy, and never falls silently back to the local track.

**EC-40 · FR-13 / FR-6 · medium**
- Scenario: the Voice Session ends (the user leaves, FR-19 idle leave, bot kicked) while the user is in Mirrored Playback.
- Why unhandled: FR-6 says local playback isn't resumed, but what the bar shows next isn't defined (the last mirrored track frozen, or the paused local track), and the disappearing output switch isn't explained.
- Resolution: the bar reverts to the paused local track (or empty), with a one-time toast saying "Left ✌️・ｖｉｂｉｎｇ".

**EC-41 · FR-13 · low**
- Scenario: the user chooses "this device" when nothing local exists to resume (UJ-2: aria.fm wasn't playing).
- Why unhandled: "resumes aria.fm's own playback" has no target.
- Resolution: select "this device", show an empty or idle bar, and leave playback stopped.

**EC-42 · FR-6 / FR-13 · medium**
- Scenario: the user deliberately chose "this device" (for example, they're deafened in Discord), then uses Play in for friends.
- Why unhandled: FR-6 pauses local playback on every add, overriding an explicit output choice the user just made.
- Resolution: pause on add only while the output is the channel, or only on the first add of a session. State which.

**EC-43 · FR-14 / FR-15 / FR-16 · medium**
- Scenario: the bot is paused, resumed or seeked.
- Why unhandled: FR-14 relies on "the bot pauses, resumes", but FR-16 defines no `/pause`, `/resume` or `/seek`, and FR-17 doesn't say who may use them. FR-13's mirroring condition ("Live Queue is playing") may drop out of Mirrored Playback whenever the bot pauses.
- Resolution: either add `/pause`, `/resume` and `/seek` to FR-16/FR-17 or state that they don't exist in v1. Keep mirroring active (slider frozen) while the bot is paused.
- **Resolved by D55** (2026-10-11): `/pause` and `/resume` added, usable by any member in the channel; `/seek` stays out.

**EC-44 · FR-14 / FR-10 / NFR-2 · high**
- Scenario: aria.fm's own network drops, the laptop sleeps and resumes, or the change stream dies silently.
- Why unhandled: FR-14 derives position locally from timestamps, so the slider keeps advancing and the tab shows a stale queue indefinitely. "Bot unreachable" in FR-10 covers the bot, not the client. After a resume, the clock offset is stale and the Voice Session may no longer exist.
- Resolution: use a heartbeat on the stream. On a miss, show a "reconnecting" state and freeze the slider. On reconnect or wake, re-estimate the clock offset, re-check the session and fetch a full snapshot.

**EC-45 · FR-14 · low**
- Scenario: the bot host's clock steps (NTP correction), the client's wall clock is changed, or the offset estimation has high RTT variance.
- Why unhandled: A5 sketches NTP-style offset estimation but sets no rule for clock jumps or a noisy estimate.
- Resolution: compute on monotonic clocks client-side. The server publishes against a monotonic epoch. Discard offset samples above an RTT bound.

**EC-46 · FR-13 · low**
- Scenario: the volume slider and Lyrics in the output group during Mirrored Playback.
- Why unhandled: volume sits beside the channel segment (D25 "where the sound goes beside how loud"), which implies it controls the voice channel. Its effect during mirroring isn't defined.
- Resolution: state that volume controls local output only and is dimmed, with a reason, while mirroring.

## E. Labels and rendering

**EC-47 · FR-4 / FR-13 / FR-23 toast · medium**
- Scenario: channel names that are very long, right-to-left (Arabic, Hebrew), zalgo (stacked combining marks), contain bidi overrides (U+202E) or are visually empty (only invisible characters). The same names also appear in the toast and the output switch at minimum width.
- Why unhandled: FR-4 specifies only ellipsis truncation. There's no bidi isolation (an RTL name can reorder "Play in"), no clamp for combining-mark height, no stripping of override or control characters (a label-spoofing risk) and no fallback for an empty name. FR-13's "40 px clear at every supported width" has no maximum segment width for long names.
- Resolution: wrap the name in a first-strong bidi isolate, strip bidi controls, clamp line height, use "voice channel" when the visible name is empty, and set a maximum width for the output segment, with the full name in a tooltip.

---

### Already handled, not reported
FR-1 revoked grant · FR-5 add from a user not in the channel · FR-5 named failure messages (bot offline, rate limited) · FR-23 drop with no Voice Session at drag start · FR-23 append-only for external drops · FR-15 not-allowed slider · FR-3 server-side enforcement (but see EC-13 for continuity) · OQ-9 voice states in unviewable channels · NFR-4 refusal past capacity (but see EC-01 for the missing "at capacity" sub-state in aria.fm).
