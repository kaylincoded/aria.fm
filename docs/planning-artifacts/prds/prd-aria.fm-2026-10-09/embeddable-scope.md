# embeddable.music engineering scope — External Live Queues

> **Update 2026-10-10 (D45):** heavy lifting moves to a dedicated, higher-resource host. New task `emb-h1` (embeddable.music-ref-2d1.1.5) gates the yt-dlp spike, capacity, soak and matcher-worker tasks; Fly-specific wording below is superseded. `emb-sec1` (g1m) is fixed, deployed and closed.


Companion to `prd.md` (final, 2026-10-10), `addendum.md` and `.decision-log.md` (D1–D44 binding). Covers only the embeddable.music side: **embeddable.bot** (`gitlab.com/cmdly/embeddable.bot`, the Session Bot) and **api.embeddable.music** (`gitlab.com/cmdly/api.embeddable.music`). The Discord provider and aria.fm work are out of scope here, apart from the dependency notes in §3.

Survey date 2026-10-09, read-only. Checkouts: `~/Projects/embeddable.music-ref/embeddable.bot` @ `5e020b5`, `~/Projects/embeddable.music-ref/api.embeddable.music` @ `6c9de7b`. File:line references are to those commits.

**Headline:** the PRD and A4 say "most code exists unwired". The code does exist, but it isn't a dormant feature waiting for a wiring commit. Its voice transport can't connect to Discord today (§1.1.3, R1). The playback path has bugs that would cut off the first track and skip two tracks per `/skip` (§1.1.4). The queue model has no entry IDs, no version and no Requester ID (§1.1.5). The Live Queue backend, its API surface, persistence and publishing don't exist yet. Separately, the existing login flow has an **account-takeover** hole that is worse than the CSRF gap A5 describes (§1.2.1, `emb-sec1`).

---

## 1. Current state vs. what the PRD needs

### 1.1 embeddable.bot

#### 1.1.1 Process, deploy, config

| Fact | Ref | PRD impact |
|---|---|---|
| `main.go` wires only `InitHandlers` + `InitInteractions`; slash commands registered: `/share`, `/config`, `/unsend` | `cmd/bot/main.go:63-64`, `:86-164` | FR-16: nothing voice-related is live. Confirms A4. |
| `InitVoiceCommands`, `InitQueueCommands`, `InitAdminCommands`, `InitResolver` are defined and never called | `internal/handlers/voice_commands.go:23,28`, `queue_commands.go:20`, `admin_commands.go:17` | As A4. |
| Intents: Guilds, GuildMessages, MESSAGE_CONTENT (`1<<15`), GuildVoiceStates. No GuildMembers | `internal/adapters/discord/session.go:28-35` | Good for §6.4 / A3: voice needs no new privileged intent. |
| `mustParseSnowflake` returns `0` on a parse error instead of failing | `session.go:334-340` | A bad ID becomes snowflake 0 silently (constraint 5). |
| Dockerfile: alpine + `ffmpeg` only. **No yt-dlp, no `dca`, no JS runtime** | `Dockerfile` | `IsYtDlpAvailable()` is false in prod; every resolve fails. FR-25's yt-dlp update path has nothing to update. |
| fly.toml: `shared-cpu-1x`, **256 MB**, no `[http_service]`, `restart=always`, one machine | `fly.toml` | NFR-4/5: this sizing can't carry voice plus ffmpeg (R6). The bot has no listener, so nothing can call it (FR-18/24 need one). |
| No `.gitlab-ci.yml`, no coverage floors; `Taskfile.yml` runs `go test ./... -short` | repo root | NFR-8 / A10.4: no CI gate exists to ratchet. |
| Shares Postgres with the API (`BOT_DATABASE_URL` → `embeddable_music_api`) | `fly.toml` comments; API `panelstore.go:13-15` | A shared store is available for FR-25 persistence. |

#### 1.1.2 Commands and dispatch

- Every handler group calls `s.AddHandler` with its own `switch ci.Name` (`voice_commands.go:32-54`, `queue_commands.go:23-45`, `admin_commands.go:20-32`, `interactions.go:24-47`). Unknown names are ignored, so wiring more groups won't double-respond to *commands*.
- **But** `handleMessageComponentInteraction` acks **every** button with `DeferredMessageUpdate` before routing (`interactions.go:49-56`). A new Undo button (FR-16, D40) or a Match Candidates picker (FR-9) added as a separate handler would be acked twice, and the second response fails. Component routing has to be centralized first.
- `/play` joins voice (10 s timeout) **before** deferring the interaction (`voice_commands.go:140-154` vs `:157`). Discord's 3 s ack deadline will be missed on a slow join, and the user sees "The application did not respond" (constraint 5).
- `/play` with `sourceResolver == nil` puts the **raw user query** into `TrackInfo.URL` (`voice_commands.go:173-182`), which flows to ffmpeg/`sh -c` (§1.1.3).
- Present but not in the PRD: `/join`, `/stop`, `/pause`, `/resume`, `/nowplaying`, `/previous`, `/clear`, `/shuffle`, `/loop`, `/dj`, `/blacklist`. `/leave` has no mod check (`voice_commands.go:97-123`, contradicts D36). `/remove` takes a position (`queue_commands.go:271-303`), and `/move` and vote-skip don't exist.
- Requester is captured as `i.Member.User.Username` (`voice_commands.go:179,203`), not the user ID that FR-16 requires.

#### 1.1.3 Audio transport and encoding

- **The vendored arikawa v3.1.0 voice package negotiates only `xsalsa20_poly1305`** (`vendor/github.com/diamondburned/arikawa/v3/voice/session.go:24`) on voice gateway **v4** (`voice/voicegateway/gateway.go:25`). Discord retired the non-AEAD voice encryption modes in Nov 2024 and has announced mandatory DAVE end-to-end encryption for voice (verify the current enforcement status). As vendored, `JoinChannel` should fail with close 4016 "unknown encryption mode" (`voicegateway/gateway.go:70`). **R1: this is a transport replacement, not a wiring task.**
- `NewDCAEncoder` falls back to `ffmpeg -f opus` when `dca` is absent (`internal/audio/encoder.go:124-127,158-174`). That writes an **Ogg** container, but `ReadFrame` expects DCA0 length-prefixed frames (`:198-214`). Without `dca` (the Dockerfile has none), every frame read is garbage or "invalid DCA frame length".
- With `dca` present, the command runs through `sh -c` with the URL interpolated via Go `%q` (`encoder.go:131-133`). Go quoting isn't shell quoting, so `$(…)` inside double quotes is expanded: **shell injection**, reachable from `/play <url>` for any `SourceDirectURL` (`resolver.go:213-218`) and from the raw-query fallback above. ffmpeg also fetches arbitrary user URLs (SSRF).
- ffmpeg's stderr is piped but never drained (`encoder.go:140-143,181-184`). A long run of reconnect warnings can fill the pipe and stall the encoder (NFR-5).
- **Double pacing:** `Streamer.Start` ticks every 20 ms (`stream.go:118`) and arikawa's UDP `Write` also blocks on its own 20 ms ticker (`voice/udp/connection.go:136,207-226`). The two tickers beat against each other, which causes late frames and audible stutter (NFR-5). There's also no read-ahead buffer between ffmpeg and the sender.
- Position = frames sent × 20 ms (`stream.go:239-243`). That isn't wall-clock and doesn't publish timestamps (FR-14 needs `started_at`/`paused_at` against the server clock, A5).
- The stream URL is extracted at **add** time (`voice_commands.go:194-204`, `resolver.go:238-253`). Googlevideo URLs expire after a few hours, so long queues and restart resumes will hit expired URLs. The persisted entry must store the video ID and extract at play time.

#### 1.1.4 Player and queue lifecycle bugs (all in code that "has tests")

- **The first track of every idle start dies at once.** `PlayOrEnqueue` creates `ctx, cancel := context.WithTimeout(…30s)` with `defer cancel()` (`queue_commands.go:325-326`). `Player.Play` derives `playCtx` from it (`player.go:136`), so the stream is cancelled when `PlayOrEnqueue` returns.
- **`/skip` advances twice.** It calls `queue.Next()` and then `player.Play(next)` (`queue_commands.go:161-170`). `Play` calls `Stop()` (`player.go:115`), and the old goroutine then runs `onTrackEnd` unconditionally, including on cancel (`player.go:193-196`), which calls `Next()` again. The result is a race over which track plays.
- `SetupQueueAutoAdvance` is re-registered on every `/play` (`queue_commands.go:313`). It's harmless because it overwrites, but it shows ownership of the advance is unclear.
- `/queue` numbers upcoming entries relative to `position+1` (`queue_commands.go:103-110`), but `/remove N` removes `tracks[N-1]` as an absolute index that includes history and the current track (`:288-296`, `queue.go:445-465`). **`/remove 1` removes the wrong entry.**
- `audio.Queue` keeps history in the same slice as upcoming entries, keyed per guild (`queue.go:410-435,702-727`). It has no entry ID, version or Requester ID; `Move` is absolute-index (`:667-693`); loop and shuffle modes would break slot preservation (D29).
- Test coverage: `queue_test.go`, `resolver_test.go`, `permissions_test.go` and `audio_test.go` cover pure data structures and string tables only (`grep func Test internal/audio/*_test.go`). Nothing tests the player, streamer, voice manager or any voice/queue handler. The bugs above live exactly where coverage is missing, which is the audit's finding again (AGENTS standing constraints, preamble).

#### 1.1.5 Voice connection management

- `VoiceManager.Join` holds the **global** `vm.mu` across the network `JoinChannel` call (`voice.go:82-130`), so one slow join blocks every guild's `IsConnected`/`GetConnection` (NFR-4 under load).
- `Join` to a different channel in the same guild **silently moves** the bot (`voice.go:95-104`). FR-16 requires a busy-elsewhere refusal. `/play` from channel B while the bot is in A doesn't check at all; it enqueues into A.
- Nothing handles `VoiceStateUpdateEvent` for the bot itself (`grep` finds none). A mod moving or disconnecting the bot (FR-19, D41) leaves `connections` stale; there's no idle auto-leave, no empty-channel detection and no per-guild summon serialization (FR-16).
- `DisconnectAll` and `StopAll` exist (`voice.go:174-188`, `player.go:371-379`) but `main` never calls them on SIGTERM (`main.go:80-83`).

#### 1.1.6 Permissions

- `checkAdmin` means owner, or a role with ADMINISTRATOR **or** MANAGE_GUILD (`admin_commands.go:37-60`). It ignores @everyone and has no "mod" level. The API's tier says MANAGE_MESSAGES = mod (`api/internal/handlers/auth.go:505-521`). The PRD's "Mod tier = embeddable.music's existing mod/admin tier" (§3) therefore has **two disagreeing definitions** today.
- The DJ-mode/blacklist model (`permissions.go:156-196`) is in-memory only (lost on restart), is never consulted (`CheckUserPermission` has no callers), and matches the Requester by username (`admin_commands.go:85`). It isn't the FR-17 policy.

### 1.2 api.embeddable.music

#### 1.2.1 Auth

- Discord is a **confidential** client with scopes `identify guilds` (`internal/handlers/auth.go:105-111`). There's no PKCE anywhere.
- `HandleLogin` sends **no `state`** (`auth.go:261-297`); this is the CSRF gap A5 names.
- **Worse:** `HandleLink` sets `state = "link:{userID}"` with no signature or nonce (`auth.go:315-336`), and `HandleCallback` trusts any `state` starting with `link:` **without checking a session** (`auth.go:382-428`). It then binds the code's Discord account to that user ID, and `takeOverAccount` moves an account already bound elsewhere (`:151-189`). An attacker who knows or obtains a user ID can graft their own Discord account onto the victim's user, then sign in with Discord as the victim. In the other direction, a crafted authorize link can capture a victim's Discord grant (`guilds` scope) into the attacker's user. Treat this as **account takeover**, not hygiene. → `emb-sec1`.
- Sessions are HS256 JWTs (7 days) in a `SameSite=None` cookie (`auth.go:1445-1483`). `validateSession` reads **only the cookie** (`:1497-1520`). There's no bearer path for a desktop client (FR-24, OQ-2). CORS allows credentials for configured origins (`cmd/server/main.go:151-171`).
- Reusable: Discord refresh rotation (`auth.go:841`), multi-row guild resolution with a 60 s cache and re-consent causes (`:894-1002`), and the machine-readable failure causes (`:529-560`) fit FR-21's reason codes.
- `guildTier` doesn't check ADMINISTRATOR (0x8) (`auth.go:510-521`). It depends on whatever bits `/users/@me/guilds` returns.

#### 1.2.2 Guild data and the legacy queue route

- `GET /v1/guilds/{id}/queue` exists and is readable by **any member** of the guild (`internal/handlers/guilds.go:181-207`, `routes_v1.go:116`). It reads `bot_playback_queue` through the vendored `db.embeddable.music/guilds` store, keyed by **guild** (`vendor/…/guilds/playback.go:26-40`). `panelstore.go:13-17` itself calls that schema "aspirational". If anyone points the Live Queue at this table, FR-3 isolation is broken at once (any member, any channel). → `emb-a7` retires it.
- `memberinfo.go:73-129` resolves nick > global_name > username and guild avatar > user avatar > default, which is exactly FR-11's precedence. But it uses `http.DefaultClient` (no timeout) and negative-caches **every** failure the same way. A 404 (FR-11's "Former member") can't be told apart from a 429 or 5xx.
- `PanelStore.BotPresent` infers bot presence from rows in `bot_guild_settings` / `bot_user_messages` (`panelstore.go:219-227`), not membership. That's fine for the panel, but the wrong source for FR-2. Voice Session lookup must come from the bot's gateway cache (A5).
- The API uses the **same bot token** (`DISCORD_BOT_TOKEN`) for member lookups and the bot's guild list (`memberinfo.go:74`, `auth.go:582-590`). It shares the bot's REST rate-limit buckets (R9).

#### 1.2.3 Matcher

- `scripts/ytmusic_service.py:68-152` `search_track`: album-first, then song search, then **`results[0]` fallback** (`:143-150`), as A1 says. More defects than A1 lists:
  - Pass 2 compares `result_album == album_lower or album_lower == result_album`, the same test twice (`:133`).
  - Title acceptance is substring in both passes (`:99`, `:124`). "Song" accepts "Song (Live)".
  - The cache key is the free-text query and stores whatever was returned, including fallback picks (`:54-66`, `:75-77`). **Every wrong pick made so far is cached.** The cache file is `../ytmusic_cache.db` relative to the script (`:15`), so `/root/ytmusic_cache.db`, not the `/data` volume. It resets on deploy, but also can't be audited.
  - `search_tracks` already fetches ISRC via `get_song` (`:267-278`), but one REST call per result makes it slow.
- `internal/services/ytmusic.go:92-126` spawns `uv run python …` **per call**, bounded by a semaphore of **2** (`:17-20`) after a 256 MB OOM on 2026-07-12. A cold ytmusicapi import plus up to 3 retries (`:52-89`) can't meet FR-5's 2 s, and two concurrent lookups across all servers is a capacity ceiling.
- `internal/handlers/links.go:379-400` `findYouTubeMatch` uses `yt-dlp ytsearch1:`, but the API image installs only python3 + uv (`Dockerfile`). **yt-dlp isn't in the API image**, so this path already fails in prod (whether silently is unverified).
- The bot's `resolveSpotifyOrApple` (`embeddable.bot/internal/audio/resolver.go:258-292`) bypasses the matcher with `ytsearch1:"Artist - Title"`. On a metadata failure it searches YouTube for the **Spotify URL text** (`:271`). It reads `artwork_url`, but the spec field is `artwork_urls[]` (`resolver.go:347` vs `openapi.yaml:1296`), so artwork is always empty.

#### 1.2.4 Platform

- An SSE pattern exists: `GET /v1/search/stream` (`internal/handlers/search.go:122-228`). That's precedent for the FR-18 change stream.
- `RateLimiter` (DB-backed token bucket, `internal/middleware/ratelimit.go:54-142`) **is never constructed** in `cmd/server/main.go` (`grep NewRateLimiter`), so FR-24's per-user rate limits start from unwired code.
- API development is spec-first. CI runs build, vet, `go test ./internal/server/` (route table ⇄ `openapi.yaml`) and Redocly lint (`.gitlab-ci.yml`). Every Live Queue route must land in `openapi.yaml` too, which is good for the aria.fm Discord provider. CI has no coverage measurement.
- OTel tracing and metrics exist in the API (`internal/telemetry/telemetry.go`). The bot has only slog (`internal/logging`).
- fly.toml: one 512 MB shared machine with a `/data` volume.

### 1.3 How the bot and API talk today

1. **Shared Postgres.** The bot writes `bot_guild_settings`, `bot_user_messages` and other tables; the API reads and writes the same rows through `PanelStore` (`panelstore.go:13-17,64-227`).
2. **Bot → API over public HTTPS, unauthenticated GETs** to `/v1/tracks/{provider}/{id}` (`resolver.go:335`), `/v1/embeds/tracks/{p}/{id}/preview` (`message.go:691-696`) and `/v1/{type}s/{p}/{id}` (`pkg/embeds/music_embed.go:55`). That was the last commit, `5e020b5`.
3. **The API acts as the bot** over Discord REST with the shared bot token (§1.2.2).
4. **API → bot: no channel.** The bot exposes no port, and no queue, pub/sub or LISTEN/NOTIFY is in use.

### 1.4 Gap summary (PRD → status)

| PRD | Needs | Today |
|---|---|---|
| FR-16 commands | `/play` `/queue` `/skip`(vote) `/remove`(+Undo) `/move` `/leave`(mod) | Unwired, buggy, no `/move`, no vote, no Undo, wrong remove index |
| FR-16/19 lifecycle | One connection per server, busy refusal, summon serialization, idle leave, mod move/disconnect | Silent channel switch, global lock, no voice-state handling |
| FR-25 persistence | Survive restart; rejoin ≤ N; resume near position | In-memory only; no SIGTERM handling |
| FR-7–9 matcher | One strict matcher, playability filter, candidates, Discord picker | Two divergent unfiltered paths plus a lenient matcher with `results[0]` |
| FR-11/16 Requester | User ID at add time, server display name and avatar | Username string |
| FR-18 publishing | Per-channel state, version, timestamps, heartbeat, per-recipient capabilities | Nothing |
| FR-24 API | PKCE, state, bearer, voice-membership authz, reason codes, rate limits | Cookie-only confidential flow; limiter unwired |
| FR-25 source | yt-dlp auto-update + pinned fallback, kill switch | No yt-dlp in either image |
| NFR-4/5 | Ceiling, refusal, zero underruns | 256 MB shared-cpu; double pacing; no instrumentation |
| NFR-8 | Gates, coverage floors, CI in each repo | Bot has no CI; API has no coverage |

---

## 2. Work breakdown

Conventions:
- Keys are `emb-*`. Sizes: S ≤ 2 days, M ≤ 1 week, L > 1 week. Priority: 1 = launch-blocking or critical path, 2 = launch-required, 3 = launch-nice or hygiene.
- **Proof is outside the producing system** (constraint 3): an external client, a second Discord account, an external recording, or a human.
- **Every gate is shown failing before passing** (A10). Each acceptance names both runs.
- Proof that needs a real server, account, hardware or a human stays open behind `bd gate` (constraint 2, A10.4). Close tokens are `Proof:`, `Verified:` or `WAIVED:`. Records go in `docs/verification/<bead-id>.md` **in the embeddable repo that owns the FR**.
- "Test server" means a real Discord server with the staging bot, plus two real human accounts (A and B) and one mod account. "Probe" means a script outside both repos (e.g. `curl`/`websocat` or a small Go client in a separate dir) that talks to the deployed API.

### Recommended shape (input to Winston; architecture decides)

The tasks below assume this shape. Each piece is labelled as a recommendation so `bmad-create-architecture` can overrule it.

- **The Session Bot is the source of truth** for voice state, the Live Queue and capabilities. Its gateway cache is the only voice-presence source (A5, FR-2), so it should also **filter subscribers** (FR-3, FR-18). Putting the filter in the API would mean mirroring voice state into a second process and re-checking it there.
- **The bot exposes an internal-only service** on Fly's private network (`embeddable-music-bot.internal`, 6PN): mutations plus an event hub. It's authenticated by a shared secret or mTLS, and never public.
- **api.embeddable.music is the public front door.** It does OAuth/PKCE and sessions, attaches the authenticated Discord user ID, applies rate limits, and relays SSE to clients. The bot never trusts a client-supplied user ID.
- **Postgres (the existing shared cluster) holds the Live Queue write-through** (FR-25). In-memory stays authoritative while the bot is up.
- **Matcher:** strict matching and candidate generation are consolidated into a single long-lived worker in the API (ytmusicapi). The **playability probe runs on the bot host**, because "can the Session Bot stream it from its host" (FR-8) depends on the bot's egress IP and region.

### Epic emb-E0 — Foundation spikes and decisions

**emb-s1 · Prove a Discord voice transport that connects today** · bot · FR-16, NFR-5, NFR-1 · L · deps none
- Upgrade or replace the voice stack. Vendored arikawa v3.1.0 negotiates only `xsalsa20_poly1305` / voice gateway v4 (`vendor/…/voice/session.go:24`), which Discord has retired. Confirm the current DAVE (E2EE) requirement for bot voice.
- Options to evaluate, each with a spike branch:
  - (a) a newer arikawa v3.x with AEAD modes, plus a DAVE solution;
  - (b) disgo plus its DAVE support (libdave via cgo, which affects the `CGO_ENABLED=0` Dockerfile);
  - (c) a sidecar voice node. Lavalink is ruled out because the PRD fixes yt-dlp (§6.3), unless Kaylin revises that.
- Output: a decision record in `docs/adr/` of embeddable.bot.
- **Acceptance:**
  - On the test server, the current vendored build's join fails, recorded with the close code. That's the failing run.
  - The chosen stack's spike plays a 1 kHz tone file for 60 s. A second account's Discord desktop client hears it, captured through a self-tested null sink. The recording sha256 goes in `docs/verification/`.

**emb-s2 · Spike OQ-9: voice-state visibility for channels the bot can't view** · bot · FR-2, OQ-9, NFR-6 · S · deps none
- Run on the test server. Deny the bot View Channel on voice channel X; account A joins X. Log whether `VOICE_STATE_UPDATE` arrives and whether `StateStore().VoiceState(g, A)` returns X. Repeat with View allowed but Connect or Speak denied.
- This **resolves the `bd gate` on FR-2's not-permitted consequence** in aria.fm.
- **Acceptance:** a matrix of View/Connect/Speak × event received / state cached, observed by a second process (the gateway log is the system under test, so cross-check with A's Discord client screenshot and timestamps). If the event isn't delivered, file the copy change in FR-2 ("…or embeddable.music can't see this channel") as an aria.fm bead.

**emb-s3 · Spike yt-dlp extraction from the Fly bot host** · bot · FR-8, FR-25, D33, §6.4 · M · deps none
- Build a bot image with yt-dlp, its required JS runtime (current yt-dlp YouTube extraction needs one, e.g. Deno), ffmpeg, and **no** `dca`.
- From a Fly machine in `sjc`, extract 50 known video IDs (the emb-m0 set). Record the success rate, "confirm you're not a bot" walls, PO-token needs and extraction latency.
- This sets whether FR-8's playability filter and FR-25 are achievable from datacenter IPs.
- **Acceptance:** the extraction report is run from the Fly machine, not a dev laptop. A cross-check pulls one extracted stream to a laptop with `ffprobe` (outside the bot) to confirm it's audio. Failing run: today's image reports yt-dlp missing.

**emb-s4 · Decide bot↔API transport and the aria.fm auth model (OQ-2)** · both · FR-18, FR-24, OQ-2, A5 · M · deps none
- Decide:
  - the internal transport (6PN HTTP/WS vs Postgres LISTEN/NOTIFY);
  - who filters subscribers;
  - the service auth;
  - whether aria.fm presents a Discord token or an api.embeddable.music session token (OQ-2: one keyring secret or two).
- Verify in Discord's developer portal:
  - PKCE plus the "Public Client" toggle (can the token exchange skip the secret);
  - loopback redirect rules (exact match? any port?), which constrain aria.fm's system-browser flow (FR-1);
  - whether toggling Public Client on the existing embeddable.music application affects the web dashboard's confidential flow, or whether aria.fm needs its own Discord application (the bot's application ID matters for the invite URL).
- **Acceptance:**
  - An ADR in api.embeddable.music `docs/`.
  - A throwaway PKCE login from a CLI (no secret) against a staging Discord app returns tokens. Shown failing first without `code_verifier`.

### Epic emb-E1 — Security fixes (pre-existing, independent of the feature)

**emb-sec1 · Close OAuth CSRF and link-state account takeover** · api · FR-24, A5 · M · deps none · **priority 1, separate fix, ship first**
- Login and link both get a random, single-use, short-TTL `state`, bound to a pre-auth cookie or server nonce, and verified in `HandleCallback` (`auth.go:261-428`).
- Link flow: never derive the target user from `state`. Require a valid session in the callback and use `claims.UserID`. Reconsider `takeOverAccount`'s silent move (`:151-189`).
- **Acceptance:** an external probe script shows both runs:
  - (1) on the current build, `GET /v1/auth/discord/callback?code=<probe's own code>&state=link:<victim user id>` links the probe's Discord account to the victim (failing run, staging only);
  - (2) after the fix it's refused, and so is a login callback with a missing or mismatched `state`.
- Record in `docs/verification/<id>.md`. **Verified:** by a human reviewer.

**emb-sec2 · Remove the shell-injection and SSRF paths in the bot audio pipeline** · bot · NFR-1, NFR-2 · S · deps none
- Delete the `sh -c` construction (`encoder.go:131-133`) and use exec argv only. Drop `SourceDirectURL` playback (`resolver.go:87-92,169-175,213-218`) and the raw-query fallback (`voice_commands.go:173-182`).
- ffmpeg input only ever comes from yt-dlp extraction of an allow-listed YouTube video ID. Add `--` before positional args to yt-dlp.
- **Must land before emb-v1 exposes `/play`.**
- **Acceptance:** a unit test feeds `http://x/$(touch /tmp/pwn).mp3` through `ParseQuery`→`Resolve`→encoder construction. On the current code with `dca` on PATH, it creates the file (failing run, in a container). After the fix it's refused before any exec. Checked by `ls` from the test harness, not by the bot's log.

### Epic emb-E2 — Voice playback core

**emb-v1 · Wire voice and queue commands behind a flag, with a central dispatcher** · bot · FR-16, A4 · M · deps emb-sec2
- Construct `VoiceManager`, `PlayerManager`, `QueueManager` and `Resolver` in `main.go`. Register the PRD command set (§FR-16) via `BulkOverwriteCommands`, behind `BOT_VOICE_ENABLED`; that flag is also the kill switch's first half (emb-f3).
- Replace the per-group `AddHandler` switches and the blanket button ack (`interactions.go:49-56`) with one dispatcher that routes commands, buttons and select menus by name or custom-ID prefix.
- Defer **before** any join or resolve (`voice_commands.go:140-157`).
- Add SIGTERM handling that persists and leaves cleanly (hook for emb-v6).
- **Acceptance:**
  - A dispatcher table test shows a planted duplicate ack failing first.
  - On the test server: `/play` with a 5 s artificial join delay still gets a deferred "thinking…" response (screenshot from account A's client). The current build shows "did not respond" in the same setup (failing run).

**emb-v2 · Rebuild the encode → send pipeline** · bot · NFR-5, FR-14, FR-25 · M · deps emb-s1, emb-s3
- Use one pacing source: whichever the chosen transport (emb-s1) owns, removing `stream.go:118`'s second ticker.
- ffmpeg emits Ogg/Opus, demuxed in-process (or uses the transport's native path). Delete the DCA0 assumption (`encoder.go:156-214`).
- Drain stderr into structured logs. Add a bounded read-ahead buffer (≥ 1 s).
- Extract the stream URL **at play time** from the stored video ID. Support a start offset (`-ss`) for resume (FR-25).
- Count late and missed frames (feeds emb-c2). Record `started_at`/`paused_at` on the server wall clock plus a monotonic clock (FR-14).
- **Acceptance:**
  - On the test server, a 10-minute track plays end to end. An external recording of account B's client is compared against the source with an offset and correlation check outside the bot.
  - Failing run: the current pipeline without `dca` produces silence or a frame-length error.
  - The underrun counter is shown non-zero under a synthetic CPU-starve test before it's trusted at zero.

**emb-v3 · Fix player and queue lifecycle bugs** · bot · FR-16, FR-17 · M · deps none
- Decouple the playback context from request contexts (`queue_commands.go:325-326`, `player.go:136`).
- A single owner advances the queue: `onTrackEnd` fires only on natural end or error, never on an explicit Stop/skip (`player.go:193-196`, `queue_commands.go:161-170`). One auto-advance registration per player.
- Add a unit-test seam: fake connection and fake encoder.
- **Acceptance:**
  - New tests (each first committed red against the current code): (1) `PlayOrEnqueue` on an idle player is still streaming 100 ms after return; (2) one `/skip` advances exactly one entry under `-race` across 200 iterations.
  - Then on the test server, `/skip` × 3 on a 5-entry queue lands on entry 4, observed from account B's client.

**emb-v4 · Voice connection lifecycle: one per server, busy refusal, serialized summons** · bot · FR-16, FR-2, §3, NFR-4 · L · deps emb-v1, emb-v2, emb-q1
- Per-guild locks instead of the global `vm.mu` held across `JoinChannel` (`voice.go:82-130`).
- Remove the silent channel switch (`voice.go:95-104`). An add or `/play` from another channel of the same server is refused with `session.agent_busy`. Summons are serialized per server: the first wins, and the loser gets busy and has its picker closed (FR-16).
- Pre-join permission check (View/Connect/Speak → `session.agent_not_permitted`). Capacity gate (→ `session.agent_capacity`, emb-c1).
- Expose the sub-state computation for emb-a2.
- **Acceptance:**
  - Test server: with the bot in A, account B `/play`s from channel C and gets the busy refusal. The current build moves the bot (failing run, recorded).
  - Two accounts issue `/play` within 100 ms (scripted via two clients or the API once available): exactly one join; the other is refused.
  - Verified from both clients' screenshots.

**emb-v5 · Idle auto-leave, mod-only `/leave`, moderator move and disconnect** · bot · FR-19, FR-16, D36, D41 · M · deps emb-v4, emb-q2
- Handle the bot's own `VoiceStateUpdateEvent`:
  - **moved by a mod:** the Live Queue follows; publish `session.agent_moved` once to the old channel's subscribers (FR-3 exception, D44);
  - **disconnected by a mod:** treat as `/leave` and discard.
- Idle leave after 5 min (assumption) when the channel has no non-bot members, or the Live Queue is empty or paused.
- `/leave` requires mod tier (emb-q2). A restart isn't a leave.
- **Acceptance:**
  - Test server, with a mod account: drag the bot from A to C; account A (left in A) receives the moved notice and nothing after it (probe on A's stream); account B in C receives the queue.
  - A mod right-click disconnect discards the queue.
  - A member's `/leave` is refused with a reason.
  - An empty channel leaves after T (shortened via config for the test).
  - Each run first fails on the emb-v4 build.

**emb-v6 · Persist the Live Queue across restart and redeploy; rejoin and resume** · bot · FR-25, D42, OQ-12, NFR-2 · L · deps emb-q1, emb-v2, emb-v4
- Postgres write-through (new tables, e.g. `bot_live_queues` and `bot_live_queue_entries`, with entry UUID, version, Requester ID, origin, match kind, video ID, now-playing `started_at` and offset) via a bot `migrations/` file.
- On SIGTERM: persist and stop. Set the fly `kill_timeout` to cover it.
- On Ready: rejoin each persisted channel within N (2 min, assumed), and resume Now Playing at the persisted offset.
- If the rejoin fails within N: announce in Discord, publish `session.rejoin_failed`, and discard (D44).
- **Acceptance:**
  - Test server: during playback at ~1:30, run `fly deploy`. Within N the bot is back and audio resumes within ±5 s of the pre-deploy position, measured on an external recording of account B's client.
  - Failing run: the same deploy on the emb-v4 build loses the queue.
  - Second run: revoke the bot's Connect permission during the deploy; the announcement appears in the text channel.

### Epic emb-E3 — Live Queue model and Discord commands

**emb-q1 · Live Queue domain model: entry IDs, version, slot-preserving reorder** · bot · FR-11, FR-12, FR-16, FR-18, FR-22, D29, D40 · M · deps none
- A pure Go package replacing `audio.Queue` (`queue.go`). Contents:
  - **Now Playing** held separately from **upcoming** (no history-in-slice);
  - a stable entry ID (UUID) per entry; a monotonic `version`;
  - Requester user ID, origin (`aria.fm` | `discord`), match kind (`confirmed` | `chosen`), video ID and source duration;
  - `Remove(id) → tombstone{slot}` with `Undo(tombstone)` restoring the slot within ~5 s;
  - `Reorder(actor, permutation []entryID, seenVersion, isMod)`: members permute only their own IDs within their own slots, and others never move. On a stale version, re-apply slot-preservingly or reject with a reason; mods move freely;
  - `MoveToPosition(id, pos)` for `/move`, under the same rule.
- No loop or shuffle (see emb-q6).
- **Acceptance:**
  - Property tests (`testing/quick` or rapid): for any member permutation, non-owned entries keep their indices. D29's mock example (own slots [2,5,6], [Pale, Sleeptalk, Crawl] → [Crawl, Pale, Sleeptalk]) is a table case.
  - Each property is first shown failing against a naive `Move` (today's `queue.go:667`).
  - A coverage floor is set for the package (emb-r2).

**emb-q2 · Mod tier and control policy, evaluated per edit** · both · FR-17, FR-10, D9, D37 · M · deps none
- One shared tier function: owner; ADMINISTRATOR or MANAGE_GUILD = admin; MANAGE_MESSAGES = mod. Reconcile `checkAdmin` (`admin_commands.go:37-60`) with `guildTier` (`auth.go:510-521`, which also lacks 0x8).
- Compute from guild roles plus the member's roles **at each edit**: the interaction payload for Discord commands, a REST member fetch (cached ≤ 2 s) for API edits. Policy: remove own or any-as-mod; move per emb-q1; skip own or mod = immediate, others' = vote.
- Decide the fate of DJ mode and blacklist (`permissions.go`). Recommendation: drop for v1; server-configurable policy is v2 (§6.2).
- **Acceptance:**
  - Test server: B (member) removes and moves A's entry by `/remove` and `/move` and is refused. The mod account succeeds.
  - Promote B to mod mid-session; B's next edit succeeds within 2 s with no re-sign-in.
  - Failing run: the same probes against a build with the policy check stubbed to allow.

**emb-q3 · `/play` (link or search text) through the matcher, summoning when idle** · bot · FR-5, FR-7, FR-9, FR-16, D16 · M · deps emb-v4, emb-m2, emb-q2, emb-q7
- `/play` requires the member to be in a voice channel. Its add carries that channel ID.
- When idle and permitted: run the matcher **before** joining (FR-16, FR-9 last bullet). The first confirmed or chosen track becomes Now Playing.
- Spotify and Apple album or playlist links add their tracks within the D56 caps (25 per add, 50 pending per Requester, 500 per Live Queue); a partial add says what was left out and why. Record the Requester ID and origin=`discord`. Apply the kill switch (emb-f3).
- **Acceptance:**
  - Test server, from account B: a Spotify link to a track with a known music video plays the album-audio source from the emb-m0 labels (check the played video ID from B's client "Now Playing" plus the Live Queue snapshot taken by an external probe).
  - Album link with 40 tracks → 25 added and the over-cap copy (D56).
  - Not in voice → refusal.
  - Failing run: the current resolver plays the MV for the same link.

**emb-q4 · `/queue` with entry references, `/remove` + Undo, `/move`** · bot · FR-16, FR-12, FR-22, D34, D40 · M · deps emb-q1, emb-q2, emb-v1
- `/queue` shows Now Playing plus upcoming with Requester display names and a **stable short reference** per entry (derived from the entry ID, so it survives position shifts).
- `/remove <ref>` removes immediately; the reply carries an **Undo** button (~5 s) that restores the slot. `/move <ref> <position>` follows emb-q1's rule; refusals say why.
- Autocomplete on `<ref>` is recommended.
- **Acceptance:**
  - Test server: A queues 3 entries, B queues 2 interleaved. A `/remove`s ref r2 and then presses Undo, and the entry is back in its slot. A `/move`s across B's slot and is refused. After another removal shifts positions, `/remove` with an old ref still hits the same entry.
  - Failing run: today's index-based `/remove 1` removes the wrong entry (`queue_commands.go:288-296`).

**emb-q5 · `/skip` with vote** · bot · FR-17, FR-16 · M · deps emb-q1, emb-q2, emb-v3
- The Requester or a mod skips immediately. Otherwise a vote passes at a strict majority of the non-bot members currently in the channel. Recompute on join and leave (voice-state events); reset on track change.
- Show the vote tally in the reply.
- **Acceptance:**
  - Test server with 3 human accounts (one can be a third test account): a non-requester vote doesn't skip at 1/3; the second vote skips; a member leaving mid-vote recomputes the threshold (watched on clients).
  - Failing run: today's `/skip` skips unconditionally.

**emb-q6 · Retire or hide non-PRD music commands** · bot · FR-16, FR-15, EC-43, §8.1 · S · deps emb-v1
- `/join`, `/stop`, `/previous`, `/clear`, `/shuffle`, `/loop`, `/dj`, `/blacklist` and `/nowplaying` aren't in FR-16. `/pause` and `/resume` are kept (D55; see emb-q8).
- `/loop` and `/shuffle` break slot preservation (D29); `/previous` conflicts with a history-free model. `/seek` stays out (D55).
- Recommendation: don't register them in v1. Kaylin decides on `/nowplaying` (harmless).
- **Acceptance:** the registered command list, fetched from Discord's API by an external `curl` with the bot token, equals the PRD set. Shown failing first on a build that registers everything.

**emb-q8 · `/pause`, `/resume` and the now-playing message** · bot · FR-16, FR-17, D55, D57 · S · deps emb-q1, emb-q7, emb-p1
- `/pause` and `/resume` for any member in the bot's voice channel (D55). The snapshot's `now_playing.paused_at` carries the state, and a delta publishes on each change so clients freeze progress.
- On each track start, post a now-playing message to the voice channel's text chat: title, artists, Requester display name (emb-q7), and the rendered image once embeddable.music-ref-s57.6 lands (D57).
- **Acceptance:**
  - Test server, account B (not the Requester): `/pause` pauses for everyone in the channel, and the external stream probe sees `paused_at` set; `/resume` clears it.
  - Each of three queued tracks produces exactly one now-playing message, naming its Requester.
  - Failing run: today's build posts no message on track start.

**emb-q7 · Requester identity: server display name and avatar, "Former member"** · both · FR-11, FR-13, NFR-3 · S · deps none
- Port `memberinfo.go`'s precedence (`:109-127`) to a shared resolver used by the bot (Discord replies) and the published state.
- Add a timeout client. Distinguish 404 ("Former member", default avatar) from 429 or 5xx (retry, don't negative-cache).
- Cache in memory only (NFR-3).
- **Acceptance:**
  - Unit test with a fake Discord server: 404 → Former member; 429 → retried, not cached as former. The current `fetchGuildMember` is shown conflating them (failing run).
  - Test server: account B with a server nickname and server avatar shows both in `/queue`.

### Epic emb-E4 — Song Match

**emb-m0 · Freeze the 50-track match set with independent labels; harness red on today's matcher** · both · FR-8, NFR-6, A10.3, OQ-3 · M · deps none · **human-owned curation (OQ-3)**
- Commit `testdata/match-set-v1.json` in api.embeddable.music. Per track: catalog IDs, ISRC, duration, and a **labelled correct YouTube video ID or "none"**.
- Hard cases: live albums, remasters, K-pop with separate MV uploads, regional variants, tracks with only an MV, sped-up trends, covers with the same title.
- Labels come from a human listening or a source the matcher doesn't use. The harness reports confirmed rate, wrong-version rate and candidate rate.
- **Acceptance:**
  - The set is frozen (sha256 in the commit message) **before** emb-m1 starts.
  - The harness runs against today's `search_track` and shows a wrong-version rate > 0 (failing run; the `results[0]` fallback should produce some). Its output goes in `docs/verification/`.
  - The labeller's identity is recorded. **Verified:** by a human.

**emb-m1 · Harden the matcher: strict acceptance, ranking, candidates** · api · FR-8, FR-9, A1, A2, D5, D8 · L · deps emb-m0
- Rewrite `search_track` (`ytmusic_service.py:68-152`):
  - **ISRC equality accepts** (`get_song`);
  - otherwise normalized-title equality where version qualifiers (Live, Remix, Acoustic, Sped Up, Instrumental, Remaster-year policy set in architecture) **must match**, plus primary-artist equality and a duration tolerance (e.g. ±3 s);
  - album-first lookup;
  - Topic/Art Track preference;
  - **delete the `results[0]` fallback**; fix the duplicated album compare (`:133`).
- Output: `{confirmed: {...} | null, candidates: [{video_id, kind: album_audio|music_video|live|other, channel, duration_s, delta_s, within_tolerance}]}`, ranked so a Topic upload within tolerance is always above any music video.
- Version the cache key (or drop the cache) so pre-hardening picks are never served.
- **Acceptance:**
  - Harness on the frozen set: wrong-version rate among confirmed = **0**. Report the confirmed and candidate rates too.
  - Ranking invariant test (Topic-within-tolerance > any MV) is shown failing on a deliberately mis-weighted ranker first.
  - **Verified:** the harness output is reviewed by the emb-m0 labeller, not the implementer.

**emb-m2 · One resolution path for every add; catalog lookup for search text** · both · FR-7, FR-8, OQ-10, A1, A5 · M · deps emb-m1, emb-m4, emb-s4
- An internal match endpoint (not public; bot-authenticated) takes `{catalog_ref | metadata | search_text}`.
- Search text → YouTube Music `filter="songs"` catalog lookup (title, artist, duration, ISRC). No single clear result means candidates.
- Delete the bot's `resolveSpotifyOrApple` / `resolveSearch` yt-dlp search (`resolver.go:258-311`) and the API's `findYouTubeMatch` (`links.go:379`).
- Decide OQ-10 (direct YouTube URL = chosen after playability, or re-match) and implement it. Fix the `artwork_url` vs `artwork_urls` mismatch (`resolver.go:347`).
- **Acceptance:**
  - Grep gate in both repos' CI: no `ytsearch` string outside the matcher service. Shown failing first on the current tree.
  - Test server: the same Spotify track via Discord `/play` and via an external API probe add (emb-a4) resolves to the same video ID.

**emb-m3 · Playability filter on the bot host** · bot · FR-8, FR-25, A2 · M · deps emb-s3, emb-m2
- Before acceptance and ranking, probe each candidate from the **bot's** host (yt-dlp metadata, no download). Drop region-blocked, age-restricted, members-only, premieres, livestreams and Shorts.
- Return reasons for metrics. Cache short-TTL per video ID.
- **Acceptance:** the emb-m0 set is extended with ≥ 6 labelled unplayable IDs (one per class, chosen by a human). The filter drops all of them on the Fly host. Failing run: the current path queues them (or fails at play time).

**emb-m4 · Long-lived matcher worker** · api · FR-5, NFR-4 · M · deps none
- Replace the `uv run python` per-call spawn (`ytmusic.go:92-126`, semaphore 2) with a persistent worker: stdio JSON-RPC or a small loopback HTTP service in the same machine. Keep the retry policy.
- Budget: p95 match ≤ 1.5 s, so FR-5's 2 s holds before "Finding the song…".
- Keep it within the API's 512 MB, or resize.
- **Acceptance:** an external load probe (separate process) runs 20 concurrent matches from the frozen set: p95 latency and peak RSS from `fly machine status`/metrics, not the worker's own log. Failing run: the same probe against the spawn implementation.

**emb-m5 · Discord-side Match Candidates picker** · bot · FR-9, FR-16, D39 · M · deps emb-m2, emb-v1, emb-q3
- An ephemeral message to the Requester only, with a select menu or buttons, top candidate pre-selected. It shows kind, channel, duration and delta.
- Timeout (60 s assumed) well inside the 15-min interaction token lifetime. Serialized per user. Closes with "nothing was added" if the Requester leaves or moves.
- Zero candidates → `match.none`. Cancel → `match.cancelled`.
- **Acceptance:**
  - Test server: account B `/play`s an MV-only track and the picker appears to B only; account A's client shows nothing.
  - Choosing queues a `chosen` entry (external snapshot probe shows `match_kind=chosen`).
  - B leaving the channel mid-pick closes it.
  - **Human-owned gate:** the same flow on a real phone's Discord app (A10.4).

### Epic emb-E5 — Live Queue state and API for aria.fm

**emb-p1 · Live Queue event hub in the bot: per-channel, versioned, timestamped, filtered** · bot · FR-18, FR-3, FR-14, FR-21, FR-25 · L · deps emb-q1, emb-s4, emb-v4
- An internal endpoint (6PN only, service-authenticated) that streams events for one `(guild, channel)` to one **asserted Discord user ID** per subscription.
- Events:
  - `snapshot{version, now_playing{entry, started_at_server, paused_at?, offset_ms, source_duration_ms}, upcoming[...]}`;
  - deltas with version;
  - per-recipient `may_remove` / `may_move` flags;
  - `heartbeat` (≤ 1 s cadence; aria.fm's stale window is 5 s);
  - `vote.tally{entry, votes, needed}` while a skip vote is open (emb-q5), so the embeddable.music Activity can show it;
  - a delta when `paused_at` changes (D55);
  - `play.failed`, `source.unavailable`, `session.agent_moved`, `session.rejoin_failed`.
- **Membership is re-checked before every event**, and the subscription closes on that user's voice-state change before the next event (FR-18). Capability changes (mod tier) push within 2 s.
- **Acceptance:** an external probe holds a stream as account A. A mod moves A to another channel; the probe receives no event published after the move (diff of server publish log vs probe receive log, with timestamps). Failing run: a build with the per-event check removed delivers post-move events. These are the A10.1 probes 4 and 3 at the bot layer.

**emb-p2 · Server clock endpoint for offset estimation** · api (proxy) + bot · FR-14, A5 · S · deps emb-s4
- Low-latency `GET /v1/live/clock` → server wall time (from the bot host's clock, the same one that stamps `started_at`). This supports aria.fm's NTP-style exchange.
- Document the clock source (chrony/NTP on Fly).
- **Acceptance:** an external probe does 100 exchanges and reports RTT and offset spread. Compared against an independent NTP reference on the probe host, |offset error| p95 < 20 ms. Failing run: an endpoint that stamps the API host's clock while the bot stamps its own, with a synthetic skew injected.

**emb-a1 · aria.fm sign-in: authorization code + PKCE, `state`, bearer sessions** · api · FR-24, FR-1, OQ-2, A5 · M · deps emb-s4, emb-sec1
- A public-client endpoint set for aria.fm per the emb-s4 decision. PKCE S256 is required; `state` is required and verified.
- Issue a bearer access token plus a refresh token (or accept a Discord token directly), and teach `validateSession` a bearer path (`auth.go:1497`).
- Scope `identify` (+ `guilds` if A5's may-install direction is chosen). An expired or revoked grant returns reason code `auth.reauth_required`, which maps to FR-1's re-sign-in prompt. No secret ships in aria.fm.
- **Acceptance:**
  - External probe: a callback without `state`, with a mismatched `state`, or without a `code_verifier` is refused with a reason code. All three are first shown accepted on a build with the checks stubbed.
  - **Human-owned gate:** real Discord consent in a system browser.

**emb-a2 · Voice Session lookup, sub-states, invite and permission signals** · both · FR-2, FR-10, FR-20, FR-24, D30–D32, A5 · M · deps emb-v4, emb-s2, emb-a1
- `GET /v1/live/session` returns the caller's voice channel in **any** server with the bot, or `session.none`. Fields:
  - sub-state (connected / idle / not_permitted / busy_elsewhere / at_capacity) and source_unavailable;
  - channel and server names (provider data);
  - bot View/Connect/Speak;
  - `viewer_can_install` (Manage Server in ≥ 1 guild, from `guilds`-scope permission bits);
  - `viewer_can_manage_channel` (from the bot's view of the member's channel permissions);
  - the invite URL (application ID + required permissions: Connect, Speak, View Channel, plus what share needs).
- Busy elsewhere **never** returns the other channel's name.
- **Acceptance:**
  - External probe as account B in channel C while the bot is in A: the response says busy_elsewhere and contains no string from A's name or entries (assert on raw bytes).
  - A user with Manage Server gets `viewer_can_install=true`; account B without it gets false.
  - Failing run: a build returning the bot's channel name.

**emb-a3 · Snapshot and change stream (SSE) for authorized clients** · api · FR-18, FR-24, FR-3, FR-14 · M · deps emb-p1, emb-a1, emb-a2
- `GET /v1/live/channels/{guild}/{channel}/snapshot` and `/events` (SSE, following the `search/stream` precedent). The API authenticates, asserts the Discord user ID to the bot hub, and relays.
- No caching of other users' views. Every refusal is a reason-code envelope (`session.not_member`, `rate_limited`, `provider_down`, …), never a bare status. Specified in `openapi.yaml`.
- **Acceptance:** A10.1 probe 3 from a real second account: request another channel's snapshot or events → `session.not_member`. Shown succeeding first against a build with the membership check removed. Probe 4 (stream after a move) is repeated through the public API.

**emb-a4 · Mutations: add, remove (+undo), move, candidate choice** · both · FR-5, FR-9, FR-12, FR-22, FR-24, D40 · M · deps emb-a3, emb-q4, emb-m2
- `POST add {channel_id, track_ref|metadata, idempotency_key}`: refused with `session.not_member` (channel changed) or `session.agent_busy` / `agent_capacity` / `source.unavailable`. Returns a pending ID when matching takes > 2 s, and candidates when not confirmed (`POST choose {pending_id, video_id}` within the timeout).
- `DELETE entry/{id}` returns an undo token; `POST undo`.
- `POST reorder {permutation:[entry_ids], seen_version}` returns the accepted order or `item.not_owner` / `queue.stale`.
- The bot enforces everything; the API only relays.
- **Acceptance:**
  - A10.1 probes 1 and 2 from a real second account, by raw HTTP: remove another member's entry → `item.not_owner`; a reorder that crosses another member's slot → refused.
  - Each is first shown succeeding against a guard-removed build. Repeat via `/remove` and `/move` in Discord (emb-q4).
  - **Verified:** by a second operator.

**emb-a5 · Per-user rate limits with `rate_limited`** · api · FR-24, NFR-2 · S · deps emb-a3
- Wire the existing `RateLimiter` (`middleware/ratelimit.go:54`, currently unconstructed), keyed by Discord user ID for `/v1/live/*`. Limits are set in architecture.
- Respond with the reason-code envelope plus `Retry-After`. Never drop.
- **Acceptance:** an external probe bursts 2× the limit; every request over the limit gets `rate_limited` and none are silently dropped (count sent = count answered). Failing run: today, no limiter answers at all.

**emb-a6 · OpenAPI spec and reason-code vocabulary for the Live Queue surface** · api · FR-20, FR-21, FR-24, A6, A7.2 · S · deps emb-s4
- Write the `/v1/live/*` paths, schemas and the reason-code enum (A7.2 names, provisional) into `openapi.yaml` **first**, so the aria.fm Discord provider and mock can build against it before the bot works. Existing CI keeps router and spec in sync.
- **Acceptance:** Redocly lint plus `go test ./internal/server/` pass with stub handlers. A planted route missing from the spec fails CI first. The aria.fm SDK ADR author confirms the reason-code list covers A7.2 (**Verified:**).

**emb-a7 · Retire the guild-scoped legacy queue route** · api · FR-3, NFR-3 · S · deps none
- Remove `GET /v1/guilds/{id}/queue` (`guilds.go:181-207`, `routes_v1.go:116`) and the vendored `bot_playback_queue` dependency. They expose a guild-wide queue to any member, which is incompatible with FR-3. Alternatively, return `410` with a pointer to `/v1/live/*`.
- **Acceptance:** route table and spec tests updated. An external probe as a guild member gets 410 or 404. The current build returns 200 (failing run).

### Epic emb-E6 — Play-time failure and source availability

**emb-f1 · Play-time failure: one strict re-match, visible skip, halt after three** · bot · FR-25, NFR-2, D33 · M · deps emb-v2, emb-m2, emb-p1
- On an extraction or stream failure at Now Playing, run one re-match (confirmed only).
- If that also fails: skip, publish `play.failed{track, requester}`, and post "Couldn't play {track} added by {Requester}" to the voice channel's text chat.
- After three consecutive failures: stop advancing and publish `source.unavailable`.
- **Acceptance:**
  - Test server: queue 4 entries whose video IDs a fake extractor (test build) is forced to fail. Account B's client shows three "Couldn't play" messages, then the halt; the external stream probe receives matching events.
  - Failing run: today's player logs and moves on (`player.go:169-180`, then `onTrackEnd`).

**emb-f2 · yt-dlp auto-update with self-check and pinned fallback** · bot · FR-25, D33 · M · deps emb-s3
- Ship a pinned yt-dlp in the image plus an updatable copy on a volume or in tmp.
- On a schedule (and on extraction-failure bursts), update and then run a self-check: extract N canary IDs from the frozen set. Promote on pass; roll back to the pinned version on fail.
- Publish the active version as a metric.
- **Acceptance:** in a staging machine, an update to a deliberately broken build (a fake binary that fails extraction) is rolled back, and the canary still passes, observed by an external probe playing a track afterwards. The rollback path is shown taken in that run.

**emb-f3 · Operator kill switch for voice playback** · both · FR-25, D33, NFR-2 · S · deps emb-v1, emb-a2
- One flag (DB row or Fly secret plus reload) checked per add, per play and per summon.
- While on: every Voice Session reports `source.unavailable`; Discord commands reply with that copy; the API refuses adds with it.
- **Acceptance:** flip it on staging. An external probe sees `source.unavailable` in the session lookup within the propagation bound, and `/play` on the test server replies with the copy. Shown not taking effect on a build without the per-play check (failing run).

### Epic emb-E7 — Capacity, audio quality, platform readiness

**emb-c1 · Measure the voice capacity ceiling on Fly and enforce at-capacity** · bot · NFR-4, OQ-4, FR-2, D11 · M · deps emb-v2
- Measure per-stream CPU, RSS and egress on candidate VM sizes (today `shared-cpu-1x`/256 MB, which is almost certainly insufficient). Shared CPU throttling must be part of the measurement.
- Set a ceiling with headroom and enforce it as `session.agent_capacity` (emb-v4). Recommend the VM size.
- Answer OQ-4's single-account vs sharding question for v1 scale.
- **Acceptance:** a load run with K synthetic voice sessions on staging (several test guilds, or one guild per stream). The ceiling is the highest K with zero late frames for 10 min, measured by the frame counter and cross-checked by an external recording of one stream. A K+1 join is refused with the reason.

**emb-c2 · 60-minute soak at the ceiling: zero underruns (NFR-5)** · bot · NFR-5 · M · deps emb-c1
- The instrument is the sender's late or missed frame counter (emb-v2) plus an external recording analyzed for gaps.
- **Acceptance:** at ceiling K for 60 min, counter = 0 and the external recording shows no gaps > 20 ms. Both instruments are first shown detecting an injected 200 ms stall (failing run). Recording sha256 in `docs/verification/`.

**emb-r1 · Privileged-intent review readiness** · bot · §6.3, §6.4, A3, NFR-1 · S · deps emb-v1 · **human-owned submission**
- Document the intent use (MESSAGE_CONTENT for share; GUILD_VOICE_STATES not privileged; no GUILD_MEMBERS, since mod tier comes from interaction payloads or REST).
- Update the privacy policy for the new data: Requester user IDs persisted in the Live Queue (FR-25) and their retention.
- Track the 10,000-user visibility threshold.
- **Acceptance:** the review answers are drafted in `docs/`. The current registered intents are read from the gateway Identify by an external capture and match the doc. **Verified:** by Kaylin.

### Epic emb-E8 — Observability

**emb-o1 · Metrics for SM-1, SM-2, SM-4, SM-C1, SM-C2 and operations** · both · §7, OQ-14, NFR-2 · M · deps emb-a4, emb-q3
- Counters:
  - adds by origin (SM-1);
  - match outcome: confirmed / candidates / none / cancelled / timed out (SM-2, SM-C1);
  - servers with ≥ 1 aria.fm add (SM-4);
  - entry share by Requester per session (SM-C2);
  - match latency; play failures; rejoin outcomes; active voice sessions vs ceiling; yt-dlp version.
- The API already has OTel. Add OTel or a Prometheus endpoint to the bot (6PN). No user IDs in metric labels (NFR-3).
- **Acceptance:** run a scripted session on staging: 3 aria.fm-origin adds, 2 Discord adds, 1 candidate pick. Queried from the metrics backend (outside both processes), the counts equal that. Failing run: before instrumentation the query returns nothing.

**emb-o2 · Monthly 50-match audit tooling** · api · SM-2, A10.3 · S · deps emb-o1, emb-m1
- Sample 50 confirmed production matches (video ID plus catalog ref, no user data) into a review sheet for an independent judge, and compute the wrong-version rate.
- **Acceptance:** the first audit is run by a human judge who isn't the implementer; the rate is recorded in `docs/verification/`. **Verified:** by the judge.

### Epic emb-E9 — Verification and proof discipline

**emb-r2 · CI, coverage ratchet and proof gates in both repos** · both · NFR-8, A10.4 · M · deps none
- Bot: add `.gitlab-ci.yml` (`go build`, `go vet`, `go test -race ./...`) and a coverage floors file plus a check script modeled on aria.fm's `scripts/check-coverage.sh`. Floors for the new packages (Live Queue model, policy, matcher client, hub).
- API: add coverage measurement and floors for the new `live` handlers. Adopt `docs/verification/<bead-id>.md` and close tokens.
- **Acceptance:** each repo's CI is shown red on a planted floor violation and on a planted failing test, then green. Records in each repo.

**emb-x1 · A10.1 permission and isolation probe suite (real server, second account)** · both · NFR-6, FR-3, FR-12, FR-17, FR-22, A10.1 · M · deps emb-a4, emb-q4, emb-p1
- One probe script outside both repos runs the four A10.1 probes by raw API calls as account B, and the remove and move probes again via Discord commands.
- **Each probe is first run against a staging build with its guard removed and must succeed there** (it must be able to fail). Then it runs against the release candidate.
- **Acceptance:** all 4 + 2 probes are refused on the RC, and all were demonstrated passing on the guard-removed build. Output, build SHAs and timestamps in `docs/verification/`. **Verified:** by a second operator. A `bd gate` names this run until it's done.

**emb-x2 · Final match-quality gate on the frozen set** · api · FR-8, NFR-6, A10.3 · S · deps emb-m1, emb-m2, emb-m3
- **Acceptance:** run the emb-m0 harness end to end through the production resolution path (bot → internal match → playability on the Fly host), not the Python function directly (constraint 3). Wrong-version rate = 0 among confirmed; confirmed and candidate rates reported. **Verified:** by the labeller.

**emb-x3 · Restart and rejoin proof** · bot · FR-25, D42 · S · deps emb-v6, emb-p1
- **Acceptance:** this is emb-v6's acceptance run as a release gate on the RC build, with the external stream probe connected through the deploy. The probe sees stale → reconnect → snapshot (FR-14), and the resume offset is within ±5 s on the external recording.

**emb-x4 · Server-side timestamp fidelity (the bot's half of FR-14)** · bot · FR-14, NFR-6, A10.2 · M · deps emb-v2, emb-p1, emb-p2
- Show that the published `started_at` and offset match when audio actually leaves the bot. The aria.fm side runs the full A10.2 procedure. A drift here would be inherited and undiagnosable there.
- **Acceptance:** play a track with click markers at known offsets. Capture account B's Discord output through a self-tested null sink with a reference tone at both ends. Compute the audible click time minus the time implied by the published timestamps (via emb-p2's clock): p95 and bias over ≥ 20 tracks. Failing run: a deliberately mis-stamped build shows the error.

**emb-x5 · Human-owned Discord mobile checks** · bot · FR-4, FR-9, NFR-6, A10.4 · S · deps emb-m5, emb-q4 · **human-owned**
- On a real phone: the Match Candidates picker, the `/remove` Undo button, and the rendering of a channel name with emoji and full-width characters (✌️・ｖｉｂｉｎｇ) in bot replies.
- **Acceptance:** screenshots from the phone, with the device model recorded. A `bd gate` stays open until done. Device emulation doesn't count (constraint 6).

---

## 3. Sequencing

### 3.1 Critical path

```
emb-s1 (voice transport) ─► emb-v2 (pipeline) ─► emb-v4 (lifecycle) ─► emb-p1 (event hub) ─► emb-a3 (snapshot/stream) ─► emb-a4 (mutations) ─► emb-x1 (probes)
          emb-sec2 ─► emb-v1 ─┘            emb-q1 ─┘   emb-s4 ─┘                  emb-a1, emb-a2 ─┘       emb-q4 ─┘
```

**Critical path keys:** `emb-s1 → emb-v2 → emb-v4 → emb-p1 → emb-a3 → emb-a4 → emb-x1`.

The near-critical parallel chain is **match**: `emb-m0 → emb-m1 → emb-m2 → emb-q3` (+ `emb-m3`, `emb-m5`). emb-m0 is human curation (OQ-3); if it slips, this chain becomes critical, because FR-5 adds and `/play` can't ship with today's matcher.

### 3.2 Start immediately, in parallel (no deps)

- **emb-sec1** (security; ship on its own, before any aria.fm sign-in work lands on this API).
- **emb-sec2**, **emb-s1**, **emb-s2**, **emb-s3**, **emb-s4** (all spikes in parallel).
- **emb-q1**, **emb-q2**, **emb-q7**, **emb-v3** (pure code with unit-test seams; no voice needed).
- **emb-m0** (human), then **emb-m1**; **emb-m4** in parallel.
- **emb-a7**, **emb-r2**.

### 3.3 What unblocks aria.fm-side work

| embeddable task | Unblocks on the aria.fm side |
|---|---|
| **emb-a6** (spec + reason codes) | Live Queue SDK ADR (A6), mock provider, conformance kit, Discord provider skeleton. Needs no working bot, so do it early (after emb-s4). |
| **emb-s4** + **emb-a1** | FR-1 Discord sign-in in the provider (PKCE, keyring, re-sign-in). OQ-2 answer. |
| **emb-s2** | Resolves the `bd gate` on FR-2's not-permitted consequence and its copy. |
| **emb-a2** | FR-2 / FR-10 tab states, the invite block (FR-2, A7.3), and the Play-in enablement rules (FR-4). |
| **emb-a3** + **emb-p2** | FR-11 tab contents, FR-13/14 Mirrored Playback and sync, FR-14 stale state, and the aria.fm-owned A10.2 sync proof. |
| **emb-a4** | FR-5 add, FR-9 aria.fm picker, FR-12 remove + Undo, FR-22 reorder, FR-23 drag-to-tab. |
| **emb-f3**, **emb-f1** | `source.unavailable` and `play.failed` states (A7.1). |
| **emb-x1**, **emb-x2** | NFR-6 closure for FR-3/12/17/22 and FR-8; aria.fm's own probes reuse emb-x1's script. |

The aria.fm side can build the whole Voice channel tab against the emb-a6 mock long before emb-s1 resolves. The real-server proof (NFR-6) can't close until the critical path does.

---

## 4. Risks and unknowns the PRD doesn't know about

1. **R1 — The voice stack can't connect as vendored.** arikawa v3.1.0 offers only `xsalsa20_poly1305` on voice gateway v4 (`vendor/…/voice/session.go:24`, `voicegateway/gateway.go:25`). Discord has retired those modes, and DAVE E2EE has been announced as mandatory for voice. A4's "most code exists unwired" understates this: the transport needs replacing, and Go DAVE support may need cgo (libdave), which changes the static Dockerfile. *Spike emb-s1; on the critical path.*
2. **R2 — Account takeover via the unsigned link `state`** (`auth.go:315-336,382-428`). This is more than A5's "CSRF gap", and it exists in production now, independent of this feature. *emb-sec1, priority 1.*
3. **R3 — Shell injection and SSRF in the unwired audio path** (`encoder.go:131-133`, `resolver.go:213-218`, `voice_commands.go:173-182`). Wiring the commands as-is (A4's "step one") would ship a remote command execution reachable by any server member. *emb-sec2 must land before emb-v1.*
4. **R4 — The existing "tested" playback code has show-stopping bugs.** The first track is cancelled immediately (`queue_commands.go:325-326`), `/skip` double-advances (`player.go:193-196`), `/remove` hits the wrong index (`queue_commands.go:288-296`), the Ogg-vs-DCA0 mismatch breaks the no-`dca` encoder (`encoder.go:158-214`), and two 20 ms tickers beat against each other (`stream.go:118` + `udp/connection.go:136`). The tests cover only data structures, so none of this shows up in CI.
5. **R5 — YouTube extraction from a datacenter IP.** Neither image contains yt-dlp today. Current yt-dlp needs a JS runtime for YouTube, and Fly egress IPs are prone to bot-check walls or PO-token requirements. FR-8's "drop sources the bot can't stream from its host" and FR-25's availability depend on this, and there may be no cheap fix (proxies cost money and add terms exposure). *emb-s3.*
6. **R6 — Host sizing.** Bot: `shared-cpu-1x`/256 MB. API: 512 MB shared, with a python-spawn semaphore of 2 added after an OOM (`ytmusic.go:17-20`). NFR-4's "existing infrastructure" (D11) almost certainly means a resized VM, and shared CPU throttling threatens NFR-5's zero-underrun target. *emb-c1, emb-c2, emb-m4.*
7. **R7 — Two definitions of "mod tier".** The bot uses Admin | ManageGuild (`admin_commands.go:37-60`); the API uses MANAGE_MESSAGES = mod and ignores ADMINISTRATOR (`auth.go:510-521`). The PRD assumes one existing tier. There's also an in-memory DJ/blacklist model that conflicts with FR-17. *emb-q2.*
8. **R8 — The matcher cache is poisoned and unauditable.** Every pick made so far, including `results[0]` fallbacks, is cached under free-text keys at `/root/ytmusic_cache.db`, outside the `/data` volume (`ytmusic_service.py:15,54-77`). Hardening without cache versioning would keep serving wrong songs. `findYouTubeMatch` already fails in prod because the API image lacks yt-dlp. *emb-m1, emb-m2.*
9. **R9 — Shared bot-token REST budget.** The API calls Discord REST as the bot (member lookups, bot guild list). Per-edit mod-tier checks (FR-17), Requester resolution (FR-11) and 2 s capability pushes (FR-18) all draw on the same rate-limit buckets as the bot's own traffic, and `memberinfo.go` has no timeout or 429 handling.
10. **R10 — There's no API→bot channel at all**, and the bot has no listener (`fly.toml`). FR-18/24 need one. Its design (6PN service, auth, who filters) is OQ-2 territory but wasn't named as missing infrastructure. *emb-s4, emb-p1.*
11. **R11 — The legacy `/v1/guilds/{id}/queue` route is guild-scoped and readable by any member** (`guilds.go:181-207`). If it's reused for the Live Queue, FR-3 breaks silently. *emb-a7.*
12. **R12 — Discord OAuth details for a desktop public client** are unverified: PKCE without a secret on the existing confidential app, exact-match redirect URIs vs ephemeral loopback ports, and whether aria.fm needs its own Discord application (affecting the "same app as the bot" assumption and the invite URL). *emb-s4.*
13. **R13 — Stream URLs are resolved at add time** (`voice_commands.go:194-204`). They expire, and they can't be persisted for FR-25 resume. The persisted unit has to be the video ID, with extraction at play time. That adds play-time latency at every track boundary unless it's prefetched.
14. **R14 — No CI or coverage in embeddable.bot.** NFR-8's "coverage floors in each repo's ratchet" assumes a ratchet exists. *emb-r2.*
15. **R15 — Unregistered extra commands** (`/loop`, `/shuffle`, `/previous`, `/pause`, …) exist in code. Registering them by accident during wiring would contradict D29's slot preservation and EC-43's deferral. *emb-q6.*

---

## 5. Bead manifest

```json
[
  {"key":"emb-E0","title":"Foundation spikes and decisions","type":"epic","parent_key":null,"repo":"both","priority":1,"size":"L","prd_refs":["OQ-2","OQ-4","OQ-9","D33","NFR-1"],"description":"Spikes that de-risk the critical path before build work: a voice transport that connects to Discord today, voice-state visibility for unviewable channels (OQ-9), yt-dlp extraction from the Fly host, and the bot-API transport plus aria.fm auth model (OQ-2).","acceptance":"All four spike beads closed with Proof: or WAIVED:, each with a decision record in the owning repo's docs/.","deps":[]},
  {"key":"emb-s1","title":"Prove a Discord voice transport that connects today","type":"task","parent_key":"emb-E0","repo":"embeddable.bot","priority":1,"size":"L","prd_refs":["FR-16","NFR-5","NFR-1"],"description":"Vendored arikawa v3.1.0 voice negotiates only xsalsa20_poly1305 on voice gateway v4 (vendor/.../voice/session.go:24), which Discord retired; confirm the DAVE E2EE requirement. Evaluate (a) newer arikawa + DAVE, (b) disgo + libdave (cgo; affects the CGO_ENABLED=0 Dockerfile), (c) a sidecar voice node (Lavalink excluded unless the yt-dlp requirement is revised). Write an ADR in embeddable.bot docs/adr/.","acceptance":"Failing run: the current build's JoinChannel on the test server fails, close code recorded. Pass: the chosen stack plays a 1 kHz tone for 60 s, heard on a second account's Discord desktop client and captured via a self-tested null sink; recording sha256 in docs/verification/.","deps":[]},
  {"key":"emb-s2","title":"Spike OQ-9: voice-state visibility for channels the bot cannot view","type":"task","parent_key":"emb-E0","repo":"embeddable.bot","priority":1,"size":"S","prd_refs":["FR-2","OQ-9","NFR-6"],"description":"On a real server, deny the bot View Channel on voice channel X; account A joins X. Record whether VOICE_STATE_UPDATE arrives and whether StateStore().VoiceState returns X. Repeat with Connect or Speak denied and View allowed. Resolves the bd gate on FR-2's not-permitted consequence in aria.fm.","acceptance":"A View/Connect/Speak x event/cache matrix, cross-checked against account A's client timestamps (not only the bot log). If events are not delivered, file the FR-2 copy change in aria.fm.","deps":[]},
  {"key":"emb-s3","title":"Spike yt-dlp extraction from the Fly bot host","type":"task","parent_key":"emb-E0","repo":"embeddable.bot","priority":1,"size":"M","prd_refs":["FR-8","FR-25","D33"],"description":"Build a bot image with pinned yt-dlp, the JS runtime current yt-dlp needs for YouTube, and ffmpeg (no dca). From a Fly sjc machine, extract the emb-m0 video IDs; report the success rate, bot-check walls, PO-token needs and latency. Decides whether FR-8's host playability filter and FR-25 are achievable from datacenter IPs.","acceptance":"Report produced on the Fly machine, not a laptop; one stream is pulled to a laptop and verified with ffprobe outside the bot. Failing run: today's image reports yt-dlp missing.","deps":[]},
  {"key":"emb-s4","title":"Decide bot-API transport and aria.fm auth model (OQ-2)","type":"task","parent_key":"emb-E0","repo":"both","priority":1,"size":"M","prd_refs":["FR-18","FR-24","OQ-2","FR-1"],"description":"Decide the internal transport (Fly 6PN HTTP/WS vs Postgres LISTEN/NOTIFY), who filters subscribers (recommended: the bot), service auth, and whether aria.fm holds a Discord token or an API session token. Verify Discord PKCE with the Public Client toggle, loopback redirect matching rules, and whether aria.fm needs its own Discord application. Write an ADR in api.embeddable.music docs/.","acceptance":"ADR committed. A throwaway CLI PKCE login with no client secret obtains tokens from a staging Discord app; the same exchange without code_verifier is shown refused first.","deps":[]},

  {"key":"emb-E1","title":"Security fixes in existing code","type":"epic","parent_key":null,"repo":"both","priority":1,"size":"M","prd_refs":["FR-24","NFR-1","A5"],"description":"Pre-existing vulnerabilities found during the survey: an unsigned OAuth link state enabling account takeover, no state on login, and shell injection/SSRF in the unwired bot audio pipeline. Ship independently of the feature.","acceptance":"Both child beads closed with Proof: showing the exploit working before the fix and refused after, in staging.","deps":[]},
  {"key":"emb-sec1","title":"Close OAuth CSRF and link-state account takeover","type":"task","parent_key":"emb-E1","repo":"api.embeddable.music","priority":1,"size":"M","prd_refs":["FR-24","A5"],"description":"HandleLogin sends no state (auth.go:261-297). HandleLink uses state=link:{userID}, unsigned (auth.go:315-336), and HandleCallback trusts it without a session (auth.go:382-428), so an attacker can bind their Discord account to any user ID. Add a random single-use short-TTL state bound to a pre-auth cookie; take the link target only from the validated session; review takeOverAccount.","acceptance":"External probe on staging. Failing run: a callback with the probe's own code and state=link:<victim id> links the account. After the fix it is refused, as are login callbacks with missing or mismatched state. Record in docs/verification/; Verified: by a human reviewer.","deps":[]},
  {"key":"emb-sec2","title":"Remove shell-injection and SSRF paths in bot audio","type":"task","parent_key":"emb-E1","repo":"embeddable.bot","priority":1,"size":"S","prd_refs":["NFR-1","NFR-2"],"description":"encoder.go:131-133 runs ffmpeg|dca through sh -c with a Go %q-quoted URL, so $() expands. /play direct URLs (resolver.go:213-218) and the raw-query fallback (voice_commands.go:173-182) reach it, and ffmpeg fetches arbitrary URLs. Use exec argv only, drop direct-URL playback, and only feed ffmpeg yt-dlp output for allow-listed YouTube IDs. Must land before emb-v1.","acceptance":"A test feeding http://x/$(touch /tmp/pwn).mp3 creates the file on the current code with dca on PATH (failing run, in a container), checked by ls from the harness. After the fix it is refused before any exec.","deps":[]},

  {"key":"emb-E2","title":"Voice playback core","type":"epic","parent_key":null,"repo":"embeddable.bot","priority":1,"size":"L","prd_refs":["FR-16","FR-19","FR-25","NFR-5"],"description":"Wire commands, rebuild the encode/send pipeline, fix player bugs, and implement the voice connection lifecycle (one per server, busy refusal, idle leave, mod move/disconnect) and restart persistence with rejoin.","acceptance":"All child beads closed with Proof: from the real test server, observed on a second account's client or an external recording.","deps":[]},
  {"key":"emb-v1","title":"Wire voice and queue commands behind a flag with a central dispatcher","type":"task","parent_key":"emb-E2","repo":"embeddable.bot","priority":1,"size":"M","prd_refs":["FR-16","A4"],"description":"Construct VoiceManager, PlayerManager, QueueManager and Resolver in main.go and register the PRD command set behind BOT_VOICE_ENABLED. Replace the per-group AddHandler switches and the blanket button ack (interactions.go:49-56) with one dispatcher for commands, buttons and selects. Defer before join/resolve (voice_commands.go:140-157). Add SIGTERM hooks.","acceptance":"A dispatcher test shows a planted double-ack failing first. Test server: /play with a 5 s injected join delay gets a deferred response (screenshot from account A); the current build shows 'did not respond' in the same setup.","deps":["emb-sec2"]},
  {"key":"emb-v2","title":"Rebuild the encode-to-send pipeline","type":"task","parent_key":"emb-E2","repo":"embeddable.bot","priority":1,"size":"M","prd_refs":["NFR-5","FR-14","FR-25"],"description":"Use one pacing source (remove stream.go:118's ticker that beats against udp/connection.go:136). Demux ffmpeg Ogg/Opus (the -f opus fallback is Ogg; ReadFrame expects DCA0). Drain stderr; add >=1 s read-ahead. Extract the stream URL at play time from the stored video ID; support a -ss resume offset. Count late frames; stamp started_at/paused_at on server wall plus monotonic clocks.","acceptance":"Test server: a 10-minute track plays fully, compared against the source by an external recording correlation. Failing run: the current no-dca pipeline is silent or errors. The late-frame counter is shown non-zero under an injected CPU starve before it is trusted at zero.","deps":["emb-s1","emb-s3"]},
  {"key":"emb-v3","title":"Fix player and queue lifecycle bugs","type":"task","parent_key":"emb-E2","repo":"embeddable.bot","priority":1,"size":"M","prd_refs":["FR-16","FR-17"],"description":"PlayOrEnqueue's deferred cancel kills the first track (queue_commands.go:325-326, player.go:136). /skip double-advances because onTrackEnd fires on Stop (player.go:193-196, queue_commands.go:161-170). Give the queue a single advance owner, register auto-advance once per player, and add a fake-connection/fake-encoder seam.","acceptance":"New tests first committed red on the current code: an idle-start track is still streaming 100 ms after return; one skip advances exactly one entry under -race over 200 runs. Test server: 3 skips on 5 entries land on entry 4, seen from account B.","deps":[]},
  {"key":"emb-v4","title":"Voice connection lifecycle: one per server, busy refusal, serialized summons","type":"task","parent_key":"emb-E2","repo":"embeddable.bot","priority":1,"size":"L","prd_refs":["FR-16","FR-2","NFR-4"],"description":"Use per-guild locks instead of the global vm.mu held across JoinChannel (voice.go:82-130). Remove the silent channel switch (voice.go:95-104): an add from another channel is refused with session.agent_busy. Serialize summons per server (first wins; the loser's picker closes). Add pre-join View/Connect/Speak checks and the capacity gate. Expose sub-state computation for emb-a2.","acceptance":"Test server: bot in A, account B /plays from C and is refused; the current build moves the bot (failing run). Two near-simultaneous summons produce exactly one join. Verified from both clients.","deps":["emb-v1","emb-v2","emb-q1"]},
  {"key":"emb-v5","title":"Idle auto-leave, mod-only /leave, moderator move and disconnect","type":"task","parent_key":"emb-E2","repo":"embeddable.bot","priority":2,"size":"M","prd_refs":["FR-19","FR-16","D36","D41","D44"],"description":"Handle the bot's own VoiceStateUpdate. Moved by a mod: the queue follows and session.agent_moved is sent once to the old channel's subscribers. Disconnected by a mod: equivalent to /leave, queue discarded. Leave after 5 min when the channel is empty, or the queue is empty or paused. /leave requires mod tier. A restart is not a leave.","acceptance":"Test server with a mod account: drag the bot A to C; a probe as account A receives the moved notice and nothing after; B in C receives the queue. Mod disconnect discards it; a member's /leave is refused; an empty channel leaves after a shortened T. Each fails first on the emb-v4 build.","deps":["emb-v4","emb-q2"]},
  {"key":"emb-v6","title":"Persist the Live Queue across restart; rejoin and resume","type":"task","parent_key":"emb-E2","repo":"embeddable.bot","priority":1,"size":"L","prd_refs":["FR-25","D42","D44","OQ-12"],"description":"Postgres write-through tables for the Live Queue (entry UUID, version, requester ID, origin, match kind, video ID, now-playing started_at/offset) via a bot migration. On SIGTERM persist, with fly kill_timeout covering it. On Ready rejoin within N (2 min) and resume at the offset. On rejoin failure, announce in Discord, publish session.rejoin_failed, and discard.","acceptance":"Test server: fly deploy during playback at ~1:30; within N, audio resumes within +-5 s of the prior position on an external recording. Failing run: the same deploy on the emb-v4 build loses the queue. Revoking Connect during the deploy produces the announcement.","deps":["emb-q1","emb-v2","emb-v4"]},

  {"key":"emb-E3","title":"Live Queue model and Discord commands","type":"epic","parent_key":null,"repo":"embeddable.bot","priority":1,"size":"L","prd_refs":["FR-11","FR-12","FR-16","FR-17","FR-22"],"description":"Replace the index-based guild queue with an ID-and-version Live Queue, one shared mod-tier policy, and the PRD commands /play /queue /skip(vote) /remove(+Undo) /move, with Requester identity.","acceptance":"All child beads closed with Proof: from real-server runs with two member accounts and a mod account.","deps":[]},
  {"key":"emb-q1","title":"Live Queue domain model with entry IDs, version and slot-preserving reorder","type":"task","parent_key":"emb-E3","repo":"embeddable.bot","priority":1,"size":"M","prd_refs":["FR-11","FR-12","FR-16","FR-18","FR-22","D29","D40"],"description":"A pure package replacing audio.Queue: Now Playing separate from upcoming; per-entry UUID; monotonic version; requester ID, origin, match kind, video ID, source duration; Remove returns a tombstone with slot-restoring Undo; Reorder(actor, permutation, seenVersion, isMod) where members permute only their own slots; MoveToPosition with the same rule. No loop or shuffle.","acceptance":"Property tests: for any member permutation, non-owned entries keep their indices; D29's [2,5,6] example is a table case. Each property is shown failing against a naive Move (queue.go:667) first. A coverage floor is set for the package.","deps":[]},
  {"key":"emb-q2","title":"Shared mod tier and control policy evaluated per edit","type":"task","parent_key":"emb-E3","repo":"both","priority":1,"size":"M","prd_refs":["FR-17","FR-10","D9","D37"],"description":"One tier function (owner; ADMINISTRATOR or MANAGE_GUILD = admin; MANAGE_MESSAGES = mod) replacing the bot's checkAdmin (admin_commands.go:37-60) and the API's guildTier (auth.go:510-521, which misses 0x8). Evaluate at each edit from the interaction payload or a REST member fetch cached <=2 s. Policy: remove own or as mod; move per emb-q1; skip own/mod immediate, else vote. Drop the DJ/blacklist model for v1.","acceptance":"Test server: member B's /remove and /move of A's entry are refused; the mod's succeed. Promote B mid-session and the next edit succeeds within 2 s. Failing run: the same probes on a build with the policy stubbed to allow.","deps":[]},
  {"key":"emb-q3","title":"/play via the shared matcher, summoning when idle","type":"task","parent_key":"emb-E3","repo":"embeddable.bot","priority":1,"size":"M","prd_refs":["FR-5","FR-7","FR-9","FR-16"],"description":"/play requires the member to be in voice, and the add carries the channel ID. When idle, the matcher runs before joining; the first confirmed or chosen track starts. Spotify/Apple album and playlist links are refused with single-track copy. Record requester ID and origin=discord. Honour the kill switch.","acceptance":"Test server: a Spotify link for a track with a known MV plays the emb-m0-labelled album audio (video ID from an external snapshot probe). An album link is refused; not-in-voice is refused. Failing run: the current resolver plays the MV.","deps":["emb-v4","emb-m2","emb-q2","emb-q7"]},
  {"key":"emb-q4","title":"/queue with entry references, /remove with Undo, /move","type":"task","parent_key":"emb-E3","repo":"embeddable.bot","priority":1,"size":"M","prd_refs":["FR-16","FR-12","FR-22","D34","D40"],"description":"/queue lists Now Playing and upcoming entries with display names and a stable short reference derived from the entry ID. /remove <ref> removes immediately, with an Undo button (~5 s) that restores the slot. /move <ref> <pos> follows emb-q1's rule; refusals give a reason. Autocomplete on ref.","acceptance":"Test server: A queues 3 and B queues 2, interleaved. A removes and undoes (slot restored); A's move across B's slot is refused; an old ref still targets the same entry after shifts. Failing run: today's /remove 1 removes the wrong entry.","deps":["emb-q1","emb-q2","emb-v1"]},
  {"key":"emb-q5","title":"/skip with vote","type":"task","parent_key":"emb-E3","repo":"embeddable.bot","priority":2,"size":"M","prd_refs":["FR-17","FR-16"],"description":"The requester or a mod skips immediately. Otherwise a vote passes at a strict majority of non-bot members in the channel, recomputed on joins and leaves and reset on track change. The reply shows the tally.","acceptance":"Test server with 3 human accounts: 1 of 3 votes does not skip, the second does, and a member leaving mid-vote recomputes the threshold, all seen on clients. Failing run: today's /skip skips unconditionally.","deps":["emb-q1","emb-q2","emb-v3"]},
  {"key":"emb-q6","title":"Retire or hide non-PRD music commands","type":"task","parent_key":"emb-E3","repo":"embeddable.bot","priority":3,"size":"S","prd_refs":["FR-16","EC-43","D29"],"description":"Do not register /join /stop /pause /resume /previous /clear /shuffle /loop /dj /blacklist in v1: loop and shuffle break slot preservation, previous conflicts with a history-free model, and pause/resume are deferred to EC-43. Kaylin decides on /nowplaying.","acceptance":"The command list fetched by an external curl to Discord's API with the bot token equals the PRD set. Failing run: a build that registers everything.","deps":["emb-v1"]},
  {"key":"emb-q7","title":"Requester identity: server display name and avatar, Former member","type":"task","parent_key":"emb-E3","repo":"both","priority":2,"size":"S","prd_refs":["FR-11","FR-13","NFR-3"],"description":"Port memberinfo.go's nick > global_name > username and guild > user > default avatar precedence (memberinfo.go:109-127) to a resolver shared by bot replies and published state. Use a timeout client. A 404 means Former member; 429 and 5xx are retried, not negative-cached. In-memory cache only.","acceptance":"Fake-Discord unit test: 404 gives Former member; 429 retries. The current fetchGuildMember is shown conflating them (failing run). Test server: account B's server nickname and avatar appear in /queue.","deps":[]},

  {"key":"emb-E4","title":"Song Match","type":"epic","parent_key":null,"repo":"both","priority":1,"size":"L","prd_refs":["FR-7","FR-8","FR-9","A1","A2","NFR-6"],"description":"Freeze the 50-track set, harden and consolidate the matcher into one path with strict acceptance, Topic preference, playability filtering, no results[0], and candidates in aria.fm and Discord.","acceptance":"emb-x2 passes: zero wrong-version confirmed matches on the frozen set through the production path, Verified: by the labeller.","deps":[]},
  {"key":"emb-m0","title":"Freeze the 50-track match set with independent labels; harness red on today's matcher","type":"task","parent_key":"emb-E4","repo":"api.embeddable.music","priority":1,"size":"M","prd_refs":["FR-8","NFR-6","A10.3","OQ-3"],"description":"Commit testdata/match-set-v1.json: catalog IDs, ISRC, duration and a human-labelled correct YouTube video ID or none. Hard cases: live albums, remasters, K-pop with separate MVs, regional variants, MV-only tracks, sped-up versions, same-title covers. The harness reports confirmed, wrong-version and candidate rates. Curation is human-owned (OQ-3).","acceptance":"Frozen (sha256 in the commit) before emb-m1 starts. The harness on today's search_track shows a wrong-version rate > 0 (failing run), output in docs/verification/. The labeller's identity is recorded; Verified: by a human.","deps":[]},
  {"key":"emb-m1","title":"Harden the matcher: strict acceptance, ranking, candidates","type":"task","parent_key":"emb-E4","repo":"api.embeddable.music","priority":1,"size":"L","prd_refs":["FR-8","FR-9","A1","A2","D5","D8"],"description":"Rewrite search_track (ytmusic_service.py:68-152). ISRC equality accepts; otherwise require normalized-title equality with matching version qualifiers, primary-artist equality and a duration tolerance. Album-first, Topic preference, delete the results[0] fallback (:143-150), fix the duplicated album compare (:133). Return confirmed or ranked candidates with kind, channel and delta. Version the cache key.","acceptance":"Harness on the frozen set: wrong-version rate among confirmed = 0, with confirmed and candidate rates reported. A ranking test (Topic within tolerance above any MV) is shown failing on a mis-weighted ranker first. Verified: by the emb-m0 labeller.","deps":["emb-m0"]},
  {"key":"emb-m2","title":"One resolution path for every add; catalog lookup for search text","type":"task","parent_key":"emb-E4","repo":"both","priority":1,"size":"M","prd_refs":["FR-7","FR-8","OQ-10","A5"],"description":"An internal bot-authenticated match endpoint taking a catalog ref, metadata or search text. Search text goes through a ytmusic songs lookup first; no single clear result means candidates. Delete the bot's ytsearch resolution (resolver.go:258-311) and the API's findYouTubeMatch (links.go:379). Implement the OQ-10 decision. Fix artwork_url vs artwork_urls (resolver.go:347).","acceptance":"A CI grep gate in both repos forbids ytsearch outside the matcher, shown failing on the current tree. Test server: the same Spotify track via /play and via an external API add resolves to the same video ID.","deps":["emb-m1","emb-m4","emb-s4"]},
  {"key":"emb-m3","title":"Playability filter on the bot host","type":"task","parent_key":"emb-E4","repo":"embeddable.bot","priority":2,"size":"M","prd_refs":["FR-8","FR-25","A2"],"description":"Before acceptance and ranking, probe each candidate from the bot's host with yt-dlp metadata (no download). Drop region-blocked, age-restricted, members-only, premieres, livestreams and Shorts. Return reasons for metrics; short-TTL cache per video ID.","acceptance":"The frozen set is extended with >=6 human-chosen unplayable IDs, one per class. The filter on the Fly host drops all of them. Failing run: the current path queues them.","deps":["emb-s3","emb-m2"]},
  {"key":"emb-m4","title":"Long-lived matcher worker","type":"task","parent_key":"emb-E4","repo":"api.embeddable.music","priority":2,"size":"M","prd_refs":["FR-5","NFR-4"],"description":"Replace the per-call uv run python spawn (ytmusic.go:92-126, semaphore 2 after a 256 MB OOM) with a persistent worker (stdio JSON-RPC or a loopback HTTP service). Target p95 match <=1.5 s so FR-5's 2 s holds. Stay within the API VM or resize.","acceptance":"An external load probe runs 20 concurrent matches from the frozen set; p95 latency and peak RSS come from Fly metrics, not the worker log. Failing run: the same probe against the spawn implementation.","deps":[]},
  {"key":"emb-m5","title":"Discord-side Match Candidates picker","type":"task","parent_key":"emb-E4","repo":"embeddable.bot","priority":2,"size":"M","prd_refs":["FR-9","FR-16","D39"],"description":"An ephemeral, Requester-only select or buttons, with the top candidate pre-selected, showing kind, channel, duration and delta. 60 s timeout, well inside the token lifetime. Serialized per user; closes with 'nothing was added' on leave or move. Zero candidates gives match.none; cancel gives match.cancelled.","acceptance":"Test server: B's /play of an MV-only track shows the picker to B only, nothing on A's client. Choosing queues match_kind=chosen (external snapshot probe). Leaving mid-pick closes it. Human-owned gate: the same flow on a real phone.","deps":["emb-m2","emb-v1","emb-q3"]},

  {"key":"emb-E5","title":"Live Queue state and API for aria.fm","type":"epic","parent_key":null,"repo":"both","priority":1,"size":"L","prd_refs":["FR-18","FR-24","FR-3","FR-14","FR-21"],"description":"Bot-side event hub with per-subscriber voice-membership filtering, a clock endpoint, the PKCE public-client sign-in, Voice Session lookup, snapshot/SSE stream, mutations, rate limits, the OpenAPI spec with reason codes, and retirement of the guild-scoped legacy queue route.","acceptance":"emb-x1 probes all refused on the RC and demonstrated passing on guard-removed builds; Verified: by a second operator.","deps":[]},
  {"key":"emb-p1","title":"Live Queue event hub in the bot: per-channel, versioned, timestamped, filtered","type":"task","parent_key":"emb-E5","repo":"embeddable.bot","priority":1,"size":"L","prd_refs":["FR-18","FR-3","FR-14","FR-21","FR-25"],"description":"An internal 6PN service-authenticated stream per (guild, channel) for one asserted Discord user. Events: snapshot{version, now_playing{entry, started_at, paused_at, offset, source_duration}, upcoming}, versioned deltas, per-recipient may_remove/may_move, a <=1 s heartbeat, and play.failed, source.unavailable, agent_moved, rejoin_failed. Membership is re-checked before every event; the stream closes on that user's voice-state change; capability changes push within 2 s.","acceptance":"An external probe streams as account A; a mod moves A out; a diff of the publish log against the probe's receive log shows no post-move event. Failing run: a build without the per-event check delivers post-move events.","deps":["emb-q1","emb-s4","emb-v4"]},
  {"key":"emb-p2","title":"Server clock endpoint for offset estimation","type":"task","parent_key":"emb-E5","repo":"both","priority":2,"size":"S","prd_refs":["FR-14","A5"],"description":"A low-latency GET /v1/live/clock returning the bot host's wall time (the clock that stamps started_at), for aria.fm's NTP-style exchange. Document the clock source on Fly.","acceptance":"An external probe runs 100 exchanges; offset error p95 < 20 ms against an independent NTP reference on the probe host. Failing run: a synthetic skew between the API and bot clocks is detected.","deps":["emb-s4"]},
  {"key":"emb-a1","title":"aria.fm sign-in: authorization code + PKCE, state, bearer sessions","type":"task","parent_key":"emb-E5","repo":"api.embeddable.music","priority":1,"size":"M","prd_refs":["FR-24","FR-1","OQ-2","A5"],"description":"Public-client endpoints per emb-s4: PKCE S256 required, state required and verified. Issue bearer access and refresh tokens (or accept a Discord token), and add a bearer path to validateSession (auth.go:1497). Scope identify (+guilds if chosen). An expired grant returns auth.reauth_required. No secret ships in aria.fm.","acceptance":"External probe: callbacks missing state, with a mismatched state, or missing code_verifier are refused with reason codes, each first shown accepted on a stubbed build. Human-owned gate: real consent in a system browser.","deps":["emb-s4","emb-sec1"]},
  {"key":"emb-a2","title":"Voice Session lookup, sub-states, invite and permission signals","type":"task","parent_key":"emb-E5","repo":"both","priority":1,"size":"M","prd_refs":["FR-2","FR-10","FR-20","FR-24","D30","D31","D32"],"description":"GET /v1/live/session returns the caller's voice channel in any server with the bot, or session.none, plus: sub-state (connected/idle/not_permitted/busy_elsewhere/at_capacity/source_unavailable), channel and server names, bot View/Connect/Speak, viewer_can_install (Manage Server from guilds-scope bits), viewer_can_manage_channel, and the invite URL. Busy elsewhere never returns the other channel's name.","acceptance":"External probe as B in C while the bot is in A: busy_elsewhere, with raw bytes containing nothing from A. A Manage Server user gets can_install=true and B gets false. Failing run: a build leaking the bot's channel name.","deps":["emb-v4","emb-s2","emb-a1"]},
  {"key":"emb-a3","title":"Snapshot and SSE change stream for authorized clients","type":"task","parent_key":"emb-E5","repo":"api.embeddable.music","priority":1,"size":"M","prd_refs":["FR-18","FR-24","FR-3","FR-14"],"description":"GET /v1/live/channels/{guild}/{channel}/snapshot and /events (SSE, following search/stream). The API authenticates, asserts the Discord user ID to the bot hub, and relays without caching other users' views. Every refusal is a reason-code envelope (session.not_member, rate_limited, provider_down), never a bare status. Specified in openapi.yaml.","acceptance":"A10.1 probe 3 from a real second account: reading another channel's snapshot or events gives session.not_member, first shown succeeding on a guard-removed build. Probe 4 (stream after a move) is repeated through the public API.","deps":["emb-p1","emb-a1","emb-a2"]},
  {"key":"emb-a4","title":"Mutations: add, remove with undo, move, candidate choice","type":"task","parent_key":"emb-E5","repo":"both","priority":1,"size":"M","prd_refs":["FR-5","FR-9","FR-12","FR-22","FR-24","D40"],"description":"POST add{channel_id, track ref or metadata, idempotency_key}: refused with not_member, agent_busy, agent_capacity or source.unavailable; returns a pending ID after 2 s and candidates when unconfirmed; POST choose. DELETE entry returns an undo token; POST undo. POST reorder{permutation of entry IDs, seen_version} returns the accepted order or item.not_owner/queue.stale. The bot enforces; the API relays.","acceptance":"A10.1 probes 1-2 by raw HTTP as a real second account: removing another's entry gives item.not_owner; crossing another's slot is refused. Each is first shown succeeding on a guard-removed build. Repeated via /remove and /move. Verified: by a second operator.","deps":["emb-a3","emb-q4","emb-m2"]},
  {"key":"emb-a5","title":"Per-user rate limits returning rate_limited","type":"task","parent_key":"emb-E5","repo":"api.embeddable.music","priority":2,"size":"S","prd_refs":["FR-24","NFR-2"],"description":"Wire the existing, never-constructed RateLimiter (middleware/ratelimit.go:54), keyed by Discord user ID for /v1/live/*, with limits from architecture. Respond with the reason-code envelope plus Retry-After; never drop silently.","acceptance":"An external probe bursts 2x the limit: every excess request gets rate_limited, and requests sent equal responses received. Failing run: today no limiter responds.","deps":["emb-a3"]},
  {"key":"emb-a6","title":"OpenAPI spec and reason-code vocabulary for the Live Queue surface","type":"task","parent_key":"emb-E5","repo":"api.embeddable.music","priority":1,"size":"S","prd_refs":["FR-20","FR-21","FR-24","A6","A7.2"],"description":"Write the /v1/live/* paths, schemas and reason-code enum (A7.2 names, provisional) into openapi.yaml first, with stub handlers, so the aria.fm SDK ADR, mock provider and Discord provider can build before the bot works. Existing CI keeps routes and spec in sync.","acceptance":"Redocly lint and go test ./internal/server/ pass with stubs; a planted route missing from the spec fails CI first. The aria.fm SDK ADR author confirms coverage of A7.2 (Verified:).","deps":["emb-s4"]},
  {"key":"emb-a7","title":"Retire the guild-scoped legacy queue route","type":"task","parent_key":"emb-E5","repo":"api.embeddable.music","priority":2,"size":"S","prd_refs":["FR-3","NFR-3"],"description":"GET /v1/guilds/{id}/queue (guilds.go:181-207) exposes a guild-wide bot_playback_queue to any member, which is incompatible with FR-3 if reused. Remove it and the vendored dependency, or return 410 pointing at /v1/live/*.","acceptance":"Route and spec tests are updated. An external probe as a guild member gets 410 or 404; the current build returns 200 (failing run).","deps":[]},

  {"key":"emb-E6","title":"Play-time failure and source availability","type":"epic","parent_key":null,"repo":"both","priority":1,"size":"M","prd_refs":["FR-25","D33","NFR-2"],"description":"Strict re-match then a visible skip on play failure, halt after three failures, yt-dlp auto-update with self-check and pinned rollback, and an operator kill switch.","acceptance":"All child beads closed with Proof: from staging or the test server, observed by an external probe and client.","deps":[]},
  {"key":"emb-f1","title":"Play-time failure: one strict re-match, visible skip, halt after three","type":"task","parent_key":"emb-E6","repo":"embeddable.bot","priority":1,"size":"M","prd_refs":["FR-25","NFR-2"],"description":"On an extraction or stream failure at Now Playing, run one confirmed-only re-match. If that fails, skip, publish play.failed{track, requester}, and post 'Couldn't play {track} added by {Requester}' to the voice channel's text chat. After three consecutive failures, stop advancing and publish source.unavailable.","acceptance":"Test server with a forced-failing extractor: B's client shows 3 failure messages then the halt, and the external probe gets matching events. Failing run: today's player logs and advances (player.go:169-196).","deps":["emb-v2","emb-m2","emb-p1"]},
  {"key":"emb-f2","title":"yt-dlp auto-update with self-check and pinned fallback","type":"task","parent_key":"emb-E6","repo":"embeddable.bot","priority":2,"size":"M","prd_refs":["FR-25","D33"],"description":"A pinned yt-dlp in the image plus an updatable copy. On a schedule and on failure bursts, update, then self-check by extracting canary IDs from the frozen set. Promote on pass; roll back to the pinned version on fail. Export the active version as a metric.","acceptance":"Staging: an update to a deliberately broken fake binary is rolled back; an external probe then plays a track successfully. The rollback path is shown taken in that run.","deps":["emb-s3"]},
  {"key":"emb-f3","title":"Operator kill switch for voice playback","type":"task","parent_key":"emb-E6","repo":"both","priority":2,"size":"S","prd_refs":["FR-25","D33","NFR-2"],"description":"One flag (DB row or secret plus reload) checked per add, play and summon. While on: every Voice Session reports source.unavailable, Discord commands reply with that copy, and the API refuses adds with it.","acceptance":"Flip it in staging: an external probe sees source.unavailable within the propagation bound, and /play on the test server replies with the copy. Failing run: a build without the per-play check keeps playing.","deps":["emb-v1","emb-a2"]},

  {"key":"emb-E7","title":"Capacity, audio quality, platform readiness","type":"epic","parent_key":null,"repo":"embeddable.bot","priority":2,"size":"M","prd_refs":["NFR-4","NFR-5","OQ-4","A3"],"description":"Measure and enforce the voice ceiling on Fly (today shared-cpu-1x/256 MB), a 60-minute zero-underrun soak, and privileged-intent review readiness.","acceptance":"All child beads closed with Proof: using external recordings and platform metrics, not bot logs alone.","deps":[]},
  {"key":"emb-c1","title":"Measure the voice capacity ceiling on Fly and enforce at-capacity","type":"task","parent_key":"emb-E7","repo":"embeddable.bot","priority":2,"size":"M","prd_refs":["NFR-4","OQ-4","FR-2","D11"],"description":"Measure per-stream CPU, RSS and egress on candidate VM sizes, including shared-CPU throttling. Set a ceiling with headroom, enforce it as session.agent_capacity, and recommend a VM size. Answer OQ-4 (single account vs sharding) for v1 scale.","acceptance":"Load run with K synthetic sessions: the ceiling is the highest K with zero late frames for 10 min, cross-checked by an external recording of one stream. Joining at K+1 is refused with the reason.","deps":["emb-v2"]},
  {"key":"emb-c2","title":"60-minute soak at the ceiling with zero underruns","type":"task","parent_key":"emb-E7","repo":"embeddable.bot","priority":2,"size":"M","prd_refs":["NFR-5"],"description":"The instrument is the sender's late/missed-frame counter plus an external recording analysed for gaps. Run 60 minutes at ceiling K.","acceptance":"Counter = 0 and no gap > 20 ms in the external recording. Both instruments are first shown detecting an injected 200 ms stall. Recording sha256 in docs/verification/.","deps":["emb-c1"]},
  {"key":"emb-r1","title":"Privileged-intent review readiness","type":"task","parent_key":"emb-E7","repo":"embeddable.bot","priority":3,"size":"S","prd_refs":["A3","NFR-1"],"description":"Document intent use: MESSAGE_CONTENT for share; GUILD_VOICE_STATES is not privileged; no GUILD_MEMBERS because mod tier comes from interaction payloads or REST. Update the privacy policy for persisted requester IDs and their retention. Track the 10k-user threshold. The submission is human-owned.","acceptance":"Answers drafted in docs/. Intents read from the gateway Identify by an external capture match the doc. Verified: by Kaylin.","deps":["emb-v1"]},

  {"key":"emb-E8","title":"Observability for success metrics","type":"epic","parent_key":null,"repo":"both","priority":2,"size":"M","prd_refs":["SM-1","SM-2","SM-4","SM-C1","SM-C2","OQ-14"],"description":"Metrics for success and counter-metrics plus operations, and the monthly independent match audit.","acceptance":"Child beads closed; metric counts reconciled against a scripted session from outside both processes.","deps":[]},
  {"key":"emb-o1","title":"Metrics for SM-1, SM-2, SM-4, SM-C1, SM-C2 and operations","type":"task","parent_key":"emb-E8","repo":"both","priority":2,"size":"M","prd_refs":["SM-1","SM-2","SM-4","SM-C1","SM-C2","NFR-3"],"description":"Count adds by origin; match outcome (confirmed, candidates, none, cancelled, timed out); servers with an aria.fm add; Requester share per session; match latency; play failures; rejoin outcomes; active voice sessions vs ceiling; yt-dlp version. The API has OTel; add OTel or Prometheus to the bot over 6PN. No user IDs in labels.","acceptance":"A scripted staging session (3 aria.fm adds, 2 Discord adds, 1 pick) appears with exactly those counts when queried from the metrics backend. Failing run: before instrumentation the query returns nothing.","deps":["emb-a4","emb-q3"]},
  {"key":"emb-o2","title":"Monthly 50-match audit tooling","type":"task","parent_key":"emb-E8","repo":"api.embeddable.music","priority":3,"size":"S","prd_refs":["SM-2","A10.3"],"description":"Sample 50 confirmed production matches (video ID and catalog ref only, no user data) into a review sheet for an independent judge, and compute the wrong-version rate.","acceptance":"The first audit is run by a human judge who is not the implementer; the rate is recorded in docs/verification/. Verified: by the judge.","deps":["emb-o1","emb-m1"]},

  {"key":"emb-E9","title":"Verification and proof discipline","type":"epic","parent_key":null,"repo":"both","priority":1,"size":"M","prd_refs":["NFR-6","NFR-8","A10"],"description":"CI and coverage ratchets in both embeddable repos, and the real-server, second-account and human-owned proofs NFR-6 requires.","acceptance":"Every child closed with Proof:, Verified: or WAIVED:, with records in the owning repo's docs/verification/.","deps":[]},
  {"key":"emb-r2","title":"CI, coverage ratchet and proof gates in both repos","type":"task","parent_key":"emb-E9","repo":"both","priority":1,"size":"M","prd_refs":["NFR-8","A10.4"],"description":"Bot: add .gitlab-ci.yml (build, vet, go test -race) and a coverage-floors file plus check script modelled on aria.fm's, with floors for the new Live Queue, policy, matcher-client and hub packages. API: add coverage and floors for the live handlers. Adopt docs/verification/<bead>.md and close tokens.","acceptance":"Each repo's CI is shown red on a planted floor violation and on a planted failing test, then green. Records in each repo.","deps":[]},
  {"key":"emb-x1","title":"A10.1 permission and isolation probe suite","type":"task","parent_key":"emb-E9","repo":"both","priority":1,"size":"M","prd_refs":["NFR-6","FR-3","FR-12","FR-17","FR-22","A10.1"],"description":"One probe script outside both repos runs the four A10.1 probes by raw API as real second account B (remove another's entry, move across another's slot, read another channel, stream after a move), plus the remove and move probes via Discord. Each probe is first run against a guard-removed staging build, where it must succeed.","acceptance":"All 4+2 probes are refused on the RC and were shown succeeding on guard-removed builds. Output, build SHAs and timestamps in docs/verification/. Verified: by a second operator; bd gate until run.","deps":["emb-a4","emb-q4","emb-p1"]},
  {"key":"emb-x2","title":"Final match-quality gate on the frozen set","type":"task","parent_key":"emb-E9","repo":"api.embeddable.music","priority":1,"size":"S","prd_refs":["FR-8","NFR-6","A10.3"],"description":"Run the emb-m0 harness through the production resolution path (bot to internal match to host playability), not the Python function directly.","acceptance":"Wrong-version rate = 0 among confirmed; confirmed and candidate rates reported. Verified: by the labeller.","deps":["emb-m1","emb-m2","emb-m3"]},
  {"key":"emb-x3","title":"Restart and rejoin release proof","type":"task","parent_key":"emb-E9","repo":"embeddable.bot","priority":1,"size":"S","prd_refs":["FR-25","D42","FR-14"],"description":"Run emb-v6's acceptance as a release gate on the RC build, with the external stream probe connected through the deploy.","acceptance":"The probe sees stale, then reconnect, then snapshot; the resume offset is within +-5 s on the external recording. The failing run is carried from emb-v6.","deps":["emb-v6","emb-p1"]},
  {"key":"emb-x4","title":"Server-side timestamp fidelity, the bot's half of FR-14","type":"task","parent_key":"emb-E9","repo":"embeddable.bot","priority":2,"size":"M","prd_refs":["FR-14","NFR-6","A10.2"],"description":"Prove the published started_at and offset match when audio leaves the bot, so aria.fm's A10.2 sync proof does not inherit an undiagnosable drift. Play tracks with click markers at known offsets.","acceptance":"Account B's Discord output is captured via a self-tested null sink with a reference tone at both ends. The difference between audible click times and published-timestamp times (via emb-p2) is reported as p95 and bias over >=20 tracks. Failing run: a mis-stamped build shows the error.","deps":["emb-v2","emb-p1","emb-p2"]},
  {"key":"emb-x5","title":"Human-owned Discord mobile checks","type":"task","parent_key":"emb-E9","repo":"embeddable.bot","priority":2,"size":"S","prd_refs":["FR-4","FR-9","NFR-6","A10.4"],"description":"On a real phone: the Match Candidates picker, the /remove Undo button, and rendering of a channel name with emoji and full-width characters in bot replies. Device emulation does not count.","acceptance":"Phone screenshots with the device model recorded; bd gate until done.","deps":["emb-m5","emb-q4"]}
]
```
