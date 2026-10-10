# Addendum — External Live Queues

Companion to `prd.md`. A1–A5 are survey findings and technical direction for architecture; nothing in them is decided unless the PRD says so. A6–A10 hold material moved out of the PRD body. Where the PRD points to A7, A8 or A10, that content is part of the requirement.

## A1. Existing track-matching code (embeddable.music)

Survey 2026-10-09.

**`api.embeddable.music/scripts/ytmusic_service.py:68` `search_track(artist, title, album)`** (Python, ytmusicapi; Go wrapper `internal/services/ytmusic.go:129,138`; results cached in SQLite):
1. **Album-first:** search `filter="albums"`, accept an album whose title contains or is contained by the source album, open it with `get_album`, and pick the track whose title equals or contains the source title. This lands on the album's audio track (YouTube Music "song"/Art Track), never a music video.
2. **Song search:** `filter="songs"` limit 20; require title equal/contained, album exact, and first artist contained.
3. **Fallback: `results[0]`**, unconditionally. This is a close-match path and contradicts "not a close match".

Other gaps:
- No ISRC check, although `search_tracks` (:237) already reads `videoDetails.isrc` via `get_song`. ISRC equality would be the strongest acceptance test.
- No duration tolerance check.
- Substring title match: "Song" matches "Song (Live)" and "Song - Remix".
- `internal/handlers/links.go:379` `findYouTubeMatch` uses plain `yt-dlp ytsearch1:` (general YouTube, so music videos are likely).
- **embeddable.bot's `internal/audio/resolver.go` `resolveSpotifyOrApple` doesn't call the matcher.** It searches yt-dlp for "Artist - Title", so today's bot would play music videos.

Implication: the matcher exists and its first two passes are the right idea. It needs hardening (ISRC, duration and version-suffix checks; no blind fallback) and must become the single resolution path for tracks queued from aria.fm and from Discord.

## A2. Matcher ranking inputs (from D8)

- Prefer YouTube Music "song" results; within those, prefer the auto-generated `"<Artist> - Topic"` channel upload (Art Track) over official music videos, lyric videos and user uploads.
- Duration delta: compare aria.fm's known duration (provider metadata) with the YouTube source's. It weights the ranking rather than acting alone as a hard filter. Tolerance TBD (architecture).
- ISRC equality, where `get_song` exposes it, is the strongest accept signal (A1).
- Below the accept threshold: return ranked candidates to the queuer; never auto-play.
- Playability filter before acceptance and ranking (PRD FR-8): drop sources the bot host can't stream (region-blocked for the host, age-restricted, members-only, premieres, livestreams, Shorts).
- Testable ordering (PRD FR-9): a Topic upload within tolerance always ranks above any music video.
- Search-text `/play` (PRD FR-7): resolve the text to catalog metadata first (a YouTube Music `filter="songs"` lookup supplies title, artist, duration and, via `get_song`, ISRC), then apply the strict test. No single clear result means candidates.
- Reverse resolution for Voice channel rows (PRD FR-26, D35): Queue Entry → the user's streaming provider, ISRC first, then title, primary artist and duration with the same strictness. This runs on the aria.fm side through the streaming provider (Identity role), not in the matcher service.

## A3. Third-party bots and Discord platform constraints (research 2026-10-09)

- **User-account automation is self-botting.** No public endpoint lets an OAuth user token create an interaction; the Discord client's own `POST /interactions` with a raw user token is undocumented and banned, and users risk account termination. Rejected (D1).
- **Jockie Music / Lara✨ (bot id 944016826751389717):** no public API, websocket or remote-control dashboard found. Jockie's dashboard is configuration only. Bots can't invoke other bots' slash commands. Rejected (D2).
- **Local Discord RPC** (`rpc.voice.read`, `GET_SELECTED_VOICE_CHANNEL`): limited to 50 allowlisted testers without Discord approval, and approvals are effectively not granted. Not shippable.
- **Gateway intents:** `GUILD_VOICE_STATES` isn't privileged; `MESSAGE_CONTENT` is. Since 2026-06-10, review is required once an app is visible to more than 10,000 unique users (previously 100 servers). The voice feature needs voice states, not message content, so it shouldn't raise the privileged-intent bar. embeddable.bot already requests MESSAGE_CONTENT for its share feature.
- **Discord Activities** run inside Discord, not aria.fm, and can't control other bots. Not a fit.

Alternatives considered before the user chose "own bot" (D2→D3): a companion bot that scrapes a third-party bot's embeds (fragile, view-only); a personal-use RPC prototype; an SDK role only.

## A4. embeddable.bot starting point

- arikawa v3.1.0; intents Guilds, GuildMessages, MESSAGE_CONTENT, GuildVoiceStates (`internal/adapters/discord/session.go:28-35`).
- Registered commands today: `/share`, `/config`, `/unsend` (`cmd/bot/main.go:86-164`).
- **Unwired:** `voice_commands.go`, `queue_commands.go`, `admin_commands.go`, `internal/audio/*` (yt-dlp + ffmpeg/DCA Opus encoder, queue, player with `TrackInfo.RequestedBy` at `player.go:22`). `main.go` never calls `InitVoiceCommands`, `InitQueueCommands` or `InitAdminCommands`. Wiring them is step one; their tests (`queue_test.go`, `resolver_test.go`, `permissions_test.go`) exist.
- Voice state lookup: `StateStore().VoiceState(guild, user)` (`voice_commands.go:64,141`).
- `onMessageCreate` ignores bot authors (`message.go:160-165`); keep that.

## A5. Technical direction (for architecture, not decided)

- **Identity:** Discord OAuth2 authorization code + PKCE from aria.fm (public client; no secret). Scope `identify` is enough to know *who*; voice presence comes from the Session Bot's gateway, not the user token. embeddable.music's current login is a confidential client without PKCE and, on the login flow, without `state` (a CSRF gap worth fixing independently).
- **Identity scopes for D30/D31:** `identify` can't tell aria.fm whether the user has Manage Server anywhere, which FR-2's **Add embeddable.music to a server** button needs. Direction: also request `guilds`, and have the Discord provider derive the role's may-install flag from the returned permission bits. Fallback if `guilds` is unwanted: offer Add to everyone and let Discord's add-app picker filter. Architecture picks one.
- **Backend (PRD FR-24):** api.embeddable.music exposes the Live Queue to authenticated Discord users: Voice Session lookup, snapshot, change stream (WebSocket/SSE), add, remove, move, candidate choice. The lookup returns the user's voice channel in *any* server the bot is a member of, with the Voice Session sub-state (connected / idle / not permitted / busy elsewhere / at capacity) and the bot's View Channel/Connect/Speak permissions there, so aria.fm can show FR-2's sub-states (OQ-9 caveat: unviewable channels may be invisible). Authorization means "the requesting Discord user is currently in that voice channel", from the bot's voice-state cache, re-checked per published event (FR-3, FR-18). Adds carry the channel ID; reorders carry entry IDs and the Live Queue version (FR-5, FR-22). Mod tier is evaluated per edit by REST, not via the privileged GUILD_MEMBERS intent (FR-17).
- **Reusable from api.embeddable.music:** refresh-token rotation, proactive refresh and retry-once (`internal/handlers/auth.go:838-1003`); guild tiering by permission bits (`auth.go:501-521`); member display name/avatar resolution and cache (`internal/handlers/memberinfo.go`).
- **Position sync (FR-14):** the bot publishes `{entry, started_at (server wall clock), paused_at?, offset}`. The client estimates the server clock offset (NTP-style ping exchange) and derives position locally, adding a constant output-latency term (Discord voice jitter buffer, roughly tens to low hundreds of ms) that is calibrated on one session and validated on another (NFR-6, A10). The stream carries a heartbeat; a missed heartbeat freezes the slider (FR-14). Use monotonic clocks client-side.
- **Restart persistence (FR-25, D42):** the Live Queue, Now Playing entry and its position must be stored outside the bot process so a restart or redeploy can rejoin and resume. Architecture picks the store and sets the rejoin bound N (PRD assumes 2 minutes; OQ-12).
- **aria.fm side:** the Discord provider lives in its own repository (ADR 0001 §1) and implements the new Live Queue role, which requires an SDK ADR in `aria.fm-sdk/docs/adr/`. The core's `Track` gains no Discord fields; Requester is a provider-neutral ref (precedent: `PlaylistTrack.AddedBy`, `pkg/types/spotify.go:101`).
- **Matcher:** consolidate `ytmusic_service.py` and the bot's `resolver.go` into one service (A1, A2) and remove the `results[0]` fallback. Freeze the 50-track test set and its independent labels before changing it, and show the gate failing on the current fallback first (NFR-6, A10).
- **yt-dlp (D33, FR-25):** auto-update with a pinned fallback, gated by an extraction self-check; an operator kill switch disables voice playback everywhere.

## A6. ADR 0001 amendments (Live Queue SDK ADR, PRD §6.3)

The PRD doesn't redesign the SDK; it records what the Live Queue SDK ADR in `aria.fm-sdk/docs/adr/` must decide. *(Moved from PRD §6.3.)*

1. **Provider-parameterized reason codes:** provider-supplied agent, platform, place and container names, plus help and install URLs (and the may-install / may-fix flags), interpolated into aria.fm-owned templates, so FR-20's no-provider-strings rule holds.
2. **A manifest identity mark** (monochrome mark, optional tint), distinct from action glyphs, used wherever the UI identifies which provider something belongs to. `aria.fm-lghp` needs it too.
3. **Canonical actions** Play in (send to live session), Remove from, and Reorder (move within live session), each with per-item capability.
4. **Live Queue as a provider-owned remote collection** mirrored by the core, outside ADR 0001 §8's core-owned queue and its invariants.
5. **Whether mirrored plays enter local listening history** (ADR 0001 §11). FR-13 records nothing until the ADR decides.

Survey of `docs/adr/0001-providers-sdk.md` against the PRD (`reconcile-adr-mock.md` §1):

| ADR 0001 section | Conflict | Amendment needed |
|---|---|---|
| §1 Boundary rule | Copy must name embeddable.music, Discord, the channel and Discord's fix steps (FR-2, FR-4, FR-10, FR-15). | Provider-specific nouns, help content and install URLs arrive as provider data (item 1). |
| §3 Roles | The output switch resembles Remote Devices. | Record why Live Queue is a new role (A9). |
| §4 Manifest ("no vocabulary or glyph fields") | FR-4, FR-10, FR-23 need the provider's mark. | Add an identity mark distinct from action glyphs (item 2). |
| §5 Capabilities shown, not hidden | Per-row × and drag handles are hidden (D37). | None if the D37 reading holds (the row menu shows the action disabled with its reason); state it in the new ADR. |
| §6 Canonical actions and glyphs | Play in, Remove from and Reorder aren't listed. | Add them, with per-item capability (item 3). |
| §8 Queue (core-owned, one provider per queue) | The Live Queue is ordered and edited remotely, with entries from more than one origin. | Live Queue is a provider-owned remote collection outside §8 (item 4). FR-26 keeps the local queue single-provider. |
| §10 Reason codes ("message key owned by aria.fm", fixed vocabulary) | FR-21 needs new codes and parameters. | Extend the vocabulary with typed provider parameters (item 1); see A7. |
| §11 Listening history from controller events | Mirrored Playback has no controller. | Decide whether mirrored plays enter local history (item 5). |
| §12 Trust tiers and runtime | Unstated for the Discord provider. | No amendment; the PRD states official tier, in-process, declared domains (§6.3). |

## A7. Copy catalog

All copy is rendered (PRD §0 copy convention). Provider-supplied parameters: `{agent}`, `{platform}`, `{channel}`, `{track}`, `{Requester}`, `{streaming provider}`. Code names are provisional until the Live Queue SDK ADR. *(Moved from PRD FR-2, FR-9, FR-10 and FR-21.)*

### A7.1 Voice channel tab states (FR-10)

| State | Copy | Code |
|---|---|---|
| Signed out | tab hidden | — |
| No Voice Session (includes servers without embeddable.music) | "No voice channel with embeddable.music" / "Join a voice channel in a server that has embeddable.music, and its queue shows up here." plus the invite block (A7.3) | `session.none` |
| Idle | "Nothing playing in {channel}" / "Play something and embeddable.music will join the channel." | `session.agent_idle` |
| Not permitted | "embeddable.music can't join {channel}" / "It doesn't have permission to connect to this channel. A server admin needs to allow embeddable.music to Connect and Speak here." Users who can manage the channel get the provider's fix instead (FR-2). | `session.agent_not_permitted` |
| Busy elsewhere | "embeddable.music is playing in another voice channel in this server." | `session.agent_busy` |
| At capacity | "embeddable.music is at capacity right now. Try again in a few minutes." | `session.agent_capacity` |
| Connected, empty Live Queue | "Nothing queued in {channel}" / "Play something to start the queue." | — |
| Connected, populated | the Live Queue (FR-11) | — |
| Bot unreachable | "Can't reach embeddable.music right now." | `provider_down` |
| Reconnecting (stale stream) | contents marked stale, "Reconnecting to {channel}…" (FR-14) | `stream.stale` |
| Playback source unavailable | "Playback in voice channels is unavailable right now." (FR-25) | `source.unavailable` |

### A7.2 Reason codes (FR-21)

| Code | Rendered copy |
|---|---|
| `session.none` | "Join a voice channel in a server that has embeddable.music." |
| `session.agent_not_permitted` | "embeddable.music doesn't have permission to join this channel. A server admin needs to allow it." (may-fix-channel: the provider's fix instead) |
| `session.agent_busy` | "embeddable.music is playing in another voice channel in this server." |
| `session.agent_capacity` | "embeddable.music is at capacity right now. Try again in a few minutes." |
| `session.agent_moved` | "embeddable.music moved to {channel}." (FR-19, D41) |
| `session.rejoin_failed` | Failure to rejoin after a restart (FR-25, D42). Copy to be set in `bmad-ux`. |
| `session.not_member` | "You're no longer in {channel}." / channel changed: "You're now in {channel}. Play it there?" |
| `item.not_owner` | "Only the person who added it or a mod can remove it." (move: "…can move it.") |
| `control.external` | "Voice channel playback is controlled in Discord." |
| `match.none` | "No playable version found for {track}." |
| `match.cancelled` | "Nothing was queued." |
| `match.timed_out` | "No version of {track} was picked in time. Nothing was queued." |
| `play.failed` | "Couldn't play {track} added by {Requester}." |
| `source.unavailable` | "Playback in voice channels is unavailable right now." |
| `stream.stale` | "Reconnecting to {channel}…" |
| `resolve.no_match` | "Not found on {streaming provider}." (FR-26) |
| `rate_limited`, `provider_down` | existing ADR 0001 §10 codes |

`session.agent_moved` and `session.rejoin_failed` were added for D41 and D42.

### A7.3 Invite block (FR-2, D30–D32)

- May-install users: **Add embeddable.music to a server** (primary) and **Copy invite link** (secondary). Helper text above the buttons: "You can add it to any server where you're an owner or admin." Discord's own add-app picker lists only those servers.
- Everyone else: **Copy invite link**.
- The block shows the signed-in Discord avatar and name.

### A7.4 Match Candidates picker (FR-9)

- Title: "Which "{title}" should play in {channel}?"
- Known-duration line: "From your library · {album}", "Length 4:00".
- Per candidate: title, kind label (**Album audio**, **Music video**, **Live**), channel, duration and duration difference. A difference within tolerance is shown distinctly from one outside it.
- Primary action: "Play in {channel}".
- Leaving or moving: "You left {channel}; nothing was added".

### A7.5 Toasts and inline marks

- Single add: "“{track}” added to {channel}", with **View** when the Voice channel tab isn't showing (FR-23).
- Coalesced adds: "3 tracks added to ✌️・ｖｉｂｉｎｇ" (FR-23).
- Source-row mark: "Sent to {channel}" (FR-23).
- Summon: "embeddable.music joined {channel} and is playing “{track}”", with **View** (FR-16).
- Session ended while mirroring: "Left {channel}" (FR-13).
- Removal with **Undo**, about 5 s (FR-12, D40). Copy to be set in `bmad-ux`.

## A8. UI specification from the v19 mock

Layout and interaction detail behind the PRD's behavioral requirements. Source: `mockups/voice-channel-mockups.html` (v19). *(Moved from PRD FR-4, FR-9, FR-13, FR-22 and FR-23.)*

### A8.1 Menus per surface (FR-4)

| Surface | Items |
|---|---|
| Track rows (library, search, album, artist, playlist) and the now-playing bar during local playback | Play · Add to queue · Play in {channel} · — · Save to Liked Songs · Go to album · Copy link |
| "Up next" rows | Play · Play in {channel} · Remove from queue · — · Save to Liked Songs · Go to album · Copy link |
| Voice channel rows | Add to queue · Remove from {channel} · — · Save to Liked Songs · Go to album · Copy link |
| Voice channel Now Playing row, and the now-playing bar in Mirrored Playback | Add to queue · — · Save to Liked Songs · Go to album · Copy link |

### A8.2 Channel-name rendering (FR-4, FR-13)

The name sits in a bidi isolate; bidi control characters are stripped; combining-mark height is clamped; a name with no visible characters falls back to "voice channel". It truncates with an ellipsis, never wraps.

### A8.3 Output switch (FR-13, D18, D22–D25)

- Placement: the now-playing bar's right-hand cluster gains an **output group** (output switch + volume) after Lyrics and Queue, behind a thin divider. The group keeps at least 40 px clear of the progress bar's duration readout at every supported width.
- Segments: **this device** (monitor icon) | **{channel name}** (voice-channel speaker icon + name). The current segment is filled; the speaker turns rose in Mirrored Playback.
- The channel segment has a maximum width, truncates per A8.2, and shows the full name in a tooltip.
- Accessibility: a two-option radio group with accessible names "This device (local playback)" and "{channel name}"; after switching, focus moves to the other segment.
- Absent in the idle, not-permitted, busy-elsewhere and at-capacity sub-states.
- Built only from existing tokens (border, accent, muted-fg, primary).

### A8.4 Keyboard reordering (FR-22)

- With a drag handle focused, Alt+Up and Alt+Down move the row one place. In the Voice channel tab, a member's Alt+Up and Alt+Down step to their previous or next own position.
- At the first or last position the user can reach, the key press announces that no move is possible and keeps focus.
- Consecutive keyboard steps are sent as one reorder after about 300 ms without a key press.

### A8.5 In-place acknowledgement of an add (FR-23, D28)

- The Voice channel tab pulses once and its count badge goes up.
- The source row shows a small provider mark, titled "Sent to {channel}", for about 4 s. This applies to every source list and to sends from the menu.
- Adds within about 4 s of each other, by drop or by menu, collapse into one toast per channel.

## A9. Rationale

*(Moved from the PRD body.)*

- **Stable FR IDs (PRD §0).** Features are ordered to read logically, not by number. FR-22/FR-23 were added in §4.4 (D27), FR-26 sits in §4.4 beside the rows it acts on (D35), and FR-24/FR-25 sit in §4.6.
- **Remove and reorder in v1 (PRD §6.1, D19, D27, D29).** A Voice channel tab you can see but not tidy sends users back to the Discord side chat, which is the round trip this feature exists to remove. Vote-skip from aria.fm stays in v2.
- **Live Queue is a new role (PRD §4.7, ADR 0001 §3).** It isn't an extension of Remote Devices because a Live Queue has many Requesters, attribution, per-item policy and no transport control.

## A10. Proof procedures (PRD NFR-6, NFR-8)

These procedures are part of NFR-6 and NFR-8. *(Moved from the PRD body.)*

### A10.1 Permissions and isolation (NFR-6)

From a real second account, send raw API requests that bypass aria.fm's UI:
- remove another member's entry;
- move an entry across another member's slot;
- read another channel's Live Queue;
- keep a change stream open after being moved out of the channel.

Each is refused. Repeat the remove and move probes with `/remove` and `/move` in Discord. Each probe is first shown failing against a build with its guard removed.

### A10.2 Sync (NFR-6, FR-14)

- Calibrate the output-latency term on one session and validate it on a separate session.
- Capture Discord audio through a null sink that is self-tested, with a known tone at both ends of the run.
- Read the slider's position from screen pixels or an external recording, never from app logs.
- Report p95 over at least 20 tracks, including pause, resume, skip and a reconnect.
- Run on real hardware for each shipped desktop OS; the macOS and Windows runs are human-owned.

### A10.3 Match quality (NFR-6, FR-8)

- Freeze and commit the 50-track test set and its labels before any matcher change.
- Labels come from a judge independent of the matcher: a human listening, or a source the matcher doesn't use.
- Report confirmed-match, wrong-version and candidate-prompt rates.
- First show the gate failing on today's `results[0]` fallback (A1).

### A10.4 Proof discipline across repositories (NFR-8)

The feature spans aria.fm, the Discord provider's repository and embeddable.music, and the AGENTS proof rules apply in all three:
- each FR whose proof needs a real server, account, hardware or human stays open behind a `bd gate` naming the exact test until it has been run;
- closes carry `Proof:`, `Verified:` or `WAIVED:`;
- longer records live in `docs/verification/<bead-id>.md` in the repository that owns the FR; recordings stay outside git, referenced by path and sha256;
- every new package gets a coverage floor in that repository's ratchet (aria.fm: `scripts/coverage-floors.txt`);
- human-owned steps are named in the gate: OAuth consent, macOS/Windows hardware, and a real phone for the Discord-side Match Candidates picker and channel-name rendering (FR-4, FR-9).
