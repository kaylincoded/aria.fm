# Providers SDK — Epic Plan (aria.fm-kouk → aria.fm-lf48 → aria.fm-lghp)

Architecture: [ADR 0001](../adr/0001-providers-sdk.md). Grounded in repo state
at `898801f` (develop). Branch: `epic/providers-sdk`.

**Beads:** S1–S12 = aria.fm-kouk.1–.12 · M0a = lf48.1, M0b ratchet = lf48.12, M0c perf harness = lf48.13, M0d baselines = lf48.14, M0e cdylib spike = lf48.15, M1–M10 = lf48.2–.11, Q5 renames = lf48.16 · P1–P7 = aria.fm-lghp.1–.7 (label `providers-sdk`; `bd ready -l providers-sdk` shows what can start).

The ADR decides *what* the SDK is. This plan decides *how it gets built and
how aria.fm moves onto it*, in an order where every step can be proven and
listeners notice nothing until the Preferences work makes providers visible.

**Boundary rule (from the ADR, binding on every task below):** no
provider-specific logic in the SDK, the aria.fm core, or the aria.fm
frontend. Service-specific code lives in that provider's own repository. The
only provider work in these epics is *extracting* the Spotify integration
that already exists out of this repo. No new provider is built here.

---

## 1. Where aria.fm stands today

### 1.1 Seams that already exist (reuse, don't reinvent)

| Seam | Where | What it gives the migration |
|---|---|---|
| `spotifyAPI` interface (~46 methods, already grouped into catalogAPI / queueAPI / …) | `app/spotify_api.go` (109) | Starting point for the Catalog / Library / Discovery role interfaces. Every signature uses `pkg/types`, so the types have to go neutral first |
| `player` interface (16 methods over `librespot.Session`) | `app/player.go` (48) | Starting point for the Playback Controller contract |
| `authenticator` (4 methods) | `app/authenticator.go` (24) | Starting point for the Auth role |
| PCM callback | `internal/librespot/pcm.go:18` `PCMHandler func([]byte)`, wired at `app/app.go:464` into `audio.Write` | **This is already the controller → output boundary.** Decode happens on one side; EQ and the device backend (`internal/audio`, ALSA/oto) are on the other |
| EQ and device backends | `internal/audio`, `internal/audio/eq`, `app/eq.go` | Already provider-neutral, and they become the core Output |
| Keyring and loopback callback | `internal/auth/keyring_*.go`, `callback.go` | Become the core secret store and redirect handler that providers call into |
| Generic infrastructure | `internal/cache`, `wshub`, `updater`, `whatsnew`, `webui`, `preferences.go` | Unaffected |

### 1.2 Spotify coupling that has to come out

| Area | Files (non-test LOC) | Kind |
|---|---|---|
| OAuth PKCE, client id, scopes | `internal/auth` (~1050, partly) | Moves (flow), except keyring and callback, which stay as core |
| librespot credential blob | `app/credentials.go` (149) | Moves |
| Sign-in mechanics vs. session state machine | `app/session.go` (662) | **Split**: lifecycle stays, mechanics move |
| Web API client (~55 methods) | `internal/webapi` (1450 + lyrics 29, credits 86) | Moves |
| Monthly listeners and related artists (pathfinder scraping) | `app/overview.go` (213) | Moves (Discovery / Metadata) |
| Catalog and library endpoints | `app/catalog.go` (198), `app/library.go` (252) | **Split** |
| Radio (spclient, hermes, `spotify:` URIs) | `internal/radio` (252) | Moves |
| Radio, station and autoplay endpoints | `app/radio.go` (326), `app/autoplay.go` (230), `app/station_cache.go` (47) | **Split** (cache stays) |
| Playback endpoints with a Connect device id | `app/app.go` (1507, heavy), `app/queue.go` (367) | **Split** |
| Connect cloud-state model | `app/device.go` (190), `play_recovery.go` (237), `playback_poll.go` (128), `volume_pin.go` (87), `local_position.go` (134), `librespot_events.go` (126) | Mostly moves: the "cloud snapshot vs. local session" model belongs to Spotify Connect |
| librespot FFI and the embedded cdylib | `internal/librespot` (1348 + `.so`), `librespot-ffi.version` | Moves, along with the native-asset delivery problem (D6) |
| Sign-in proof tags | `internal/signinproof` (477) | **Split** |
| Wire types | `pkg/types/spotify.go` (384, ~33 structs) | Replaced by SDK types |
| SQLite cache | `internal/store` (280 + 3 migrations): bare Spotify IDs as primary keys, raw Web API JSON in `data` | Stays, but needs a schema change (D4) |
| Image proxy allowlist | `internal/imgproxy/imgproxy.go:43` (`.scdn.co`, `.spotifycdn.com`) | Stays, with the allowlist coming from manifests |
| MPRIS URI scheme | `internal/mpris/server.go:251`, `types.go:64` | Stays, with the scheme coming from the provider |
| librespot-specific settings | `internal/settings` (366) | **Split** into per-provider namespaces |
| Frontend types | `frontend/src/types/spotify.ts` (293, imported by 29 files) | Replaced by generated TypeScript bindings |
| Share URLs | `frontend/src/lib/spotifyURL.ts` (42), one `spotify:` URI in `backend.ts` | Become a provider-supplied share link |
| Probes | `cmd/{spclient,radio,keymaster*,credits,frost,librespot-smoke,webapi-smoke,ffi-smoke,autoplay-session}-probe…`, root `ffi-smoke/`, `credits-probe/` | Move |
| Scripts | `fetch-librespot-ffi.sh`, the ISA gate, `check-librespot-events.sh` | Move |

### 1.3 Constraints the migration has to respect

- **The /api surface is reflected, not declared.** Every exported method on
  `*app.App` becomes `POST /api/<Name>` (`cmd/aria-server/main.go`
  registerAPI). `TestAPISurfaceMatchesGolden` pins 87 endpoints. Moving,
  renaming or deleting a method changes the public surface with no compile
  error.
- **The frontend is a thin RPC client.** `frontend/src/lib/backend.ts` has 85
  wrappers, each one name-checked by `TestFrontendRPCNamesAreRegistered`.
- **Performance is a requirement, not a nicety.** Warm loads come from the
  SQLite cache, and any extra indirection has to stay off the hot path.
- **"Liked Songs" is aria.fm's own vocabulary** (the Like collection), not a
  Spotify leak. It stays in the UI and the boundary gate must not flag it.

---

## 2. Decisions

**D1 — Three repositories.**
- `aria.fm-sdk` → Go module `aria.fm/sdk`, plus an npm package of the
  generated TypeScript bindings and the renderer helpers.
- `aria.fm-provider-spotify` → Go module `aria.fm/provider/spotify` (plus
  an npm package only if it ever ships renderer code; Spotify needs none
  today).
- This repo: core plus UI only.
- Vanity imports are served from the aria.fm site (GitLab Pages,
  `go-import` meta). npm scope is open question Q1.

**D2 — Contract as schema; protobuf + buf is the default to beat.**
Epic 1 opens with a time-boxed spike. Criteria:
- Generated Go and TypeScript code a person would accept reading.
- A canonical JSON mapping, so sidecars can speak JSON-RPC.
- An extension/`Any`-style map for passthrough provider data.
- Event streams.
- **Breaking-change detection that can run as a CI gate.**

buf checks all five, and `buf breaking` turns "don't break providers" into a
gate. The spike may overturn the default only by showing a concrete failing
criterion.

**D3 — `App` stays a stable facade during migration.**
- Endpoint names don't change while areas move. `App` methods delegate to the
  provider host, so the golden diff for every migration step is **empty**.
  Any non-empty diff is a finding, not something to `-update` past.
- Neutral endpoint renames (for example `GetSavedTracks` → a Library-role
  name) are a separate, deliberate step at the end of epic 2 (M10). The
  frontend changes in the same commit.

**D4 — Provider-scoped identity everywhere in core.**
- Core holds `EntityRef{provider, kind, id, scope}` and never parses a
  provider's IDs or URIs.
- SQLite gets migration `004`: a `provider` column, composite keys, and
  normalized SDK JSON in `data`.
- **Existing cache rows are dropped, not converted.** It's a cache, and a
  converter would be Spotify-specific logic living in core. The proof is a
  cold load followed by a warm load matching the current warm-load timing.

**D5 — The Output takes a format descriptor; v0 implements one format.**
- `PCMHandler`'s fixed s16le/44.1 kHz/stereo becomes an explicit
  `AudioFormat{encoding, rate, channels, bitDepth}` that a controller
  declares, and the Output advertises the formats it accepts.
- v0's Output accepts s16le/44.1/stereo only and says so in its
  capabilities.
- Other rates, 24-bit, exclusive mode and bit-perfect output are a later
  core-audio epic. The contract is ready for them now, so that epic is
  additive.

**D6 — Native assets are delivered by the provider; the mechanism is decided in M0.**
- Today the librespot cdylib is `go:embed`'ed from a staged file that is not
  in git. A dependency module can't embed a file that isn't in its module
  zip, and Go modules don't carry LFS objects.
- The options to weigh in M0:
  - (a) Commit per-platform cdylibs to the provider repo at release tags.
  - (b) The provider declares an asset manifest (URL, sha256, platform) and
    aria.fm packaging fetches and verifies it, so the loader resolves from a
    host-supplied path.
  - (c) The provider ships as a prebuilt sidecar even though it's official.
- Constraint from the macOS plan (D1 there): a dylib written by our own
  process avoids Gatekeeper quarantine, so extraction-at-runtime semantics
  must survive.
- Leaning towards (b) with runtime extraction preserved. Decide with a
  spike, not on paper.

**D7 — Official providers are linked explicitly.**
`cmd/aria-server` registers official providers in one explicit list
(`providers.go`), not through blank-import `init()` side effects. Adding or
removing a provider is a one-line, greppable diff.

**D8 — Renderer code.**
- Official providers that need renderer code ship it as an npm package that
  the frontend bundles at build time.
- Community sidecars ship no renderer code in v0. A video surface for them
  is a later, sandboxed-webview item.
- Spotify needs none, but **the SDK still proves the hosted-controller and
  output-bridge contracts** in epic 1, with a mock hosted controller that
  plays a generated tone through the bridge.

**D9 — Settings namespaces.**
- `settings.json` gains `providers.<id>`.
- The librespot cache and volume-pin options move under the Spotify
  namespace via a one-time settings migration. Users keep their values.
- Core settings stay neutral.

**D10 — The boundary is a ratchet, not an honour system.**
- New `scripts/check-provider-boundary.sh` in aria.fm, modelled on
  `check-coverage.sh`.
- It counts provider identifiers (`spotify`, `librespot`, `spclient`,
  `scdn`, `open.spotify`, `spotify:`) in `app/ internal/ pkg/ cmd/
  frontend/src electron/`, excluding generated and vendored code and the
  aria.fm vocabulary allowlist ("Liked Songs").
- The count lives in `scripts/provider-boundary-floor.txt` and **may only go
  down**. Epic 2 closes when it is zero.
- The same gate, with a zero floor from day one, runs in the SDK repo.
- Demonstrate both failing before trusting them (AGENTS.md).

**D11 — Versioning and compatibility.**
- The SDK stays at `0.x` until epic 2 closes.
- Providers declare a supported SDK range in their manifest. The core refuses
  an incompatible provider with a plain, user-facing reason, never a silent
  skip.
- `buf breaking` against the last tag runs in SDK CI.

**D12 — Performance budget.**
- Every migration phase re-measures cold and warm library load, search
  latency, and time-to-first-audio on a real account, with the M0c harness
  (`scripts/perf-harness.sh`; `docs/performance-analysis.md` catalogs
  opportunities but has no measurement method).
- A regression over 10% blocks the phase.
- The gate is `scripts/perf-harness.sh --base <phase base>`. It builds the
  phase's base commit and its head side by side and samples them alternately
  in one session.
- It gates on **aria.fm's own time** wherever that can be split from the
  service's: the wall time of an `app.App` call minus the time any upstream
  request was in flight (`internal/upstream`, read in-process around each
  call since the native port, aria.fm-i24e.8; the server logged it per call
  with `ARIA_TIMING=1` before). The base must be a commit that has
  `internal/boot`: older ones measured the deleted HTTP server, and the
  script refuses them. The gated metrics are local time for cold and warm
  search, local time for the library calls made one at a time, and cold and
  warm first audio end to end (librespot's traffic isn't the Web API's).
- The budget is the one the listener feels: a gated metric may grow by at
  most 10% of the base's end-to-end median for that operation. It regresses
  only when it grows past that and a one-sided Mann-Whitney test confirms it
  after Holm's correction across the five gated metrics (family-wise 0.05).
  A growth past budget the test can't confirm is INCONCLUSIVE: the phase
  reruns with more samples, it doesn't pass. End-to-end times are
  diagnostics.
- Why not end-to-end: in M2a an unchanged search path failed twice on
  Spotify's latency alone, while aria.fm's own time was flat (11.2 vs
  11.5 ms) (aria.fm-lf48.17).
- Why not a stored baseline: Spotify's latency drifted 40% within an hour
  during M0c, and per-sample spread runs 20–100%, so comparing medians
  against earlier numbers failed an unchanged build (aria.fm-lf48.13).
- In-process providers must add no serialization on hot paths: the Go
  interfaces are called directly, and JSON only crosses process boundaries.

---

## 3. Epic 1 — Providers SDK v0 (aria.fm-kouk)

Everything happens in the new `aria.fm-sdk` repo. **This repo doesn't
change.**

| WS | Scope | Proof |
|---|---|---|
| S1 Repo bootstrap | Repo, license (MIT, Cmdly), CI, vanity `go-import` (served by the aria.fm-site repo), npm package skeleton, **zero-floor boundary grep** | `go get aria.fm/sdk` resolves from a scratch module; npm package installs; boundary grep shown failing then passing |
| S2 Schema spike → decision | Evaluate D2 criteria; record the choice as an ADR in the SDK repo | ADR merged; generated Go and TS for a sample message checked in |
| S3 Core data model | `EntityRef`, identity keys (ISRC/UPC/MBID), the entities and media kinds (track, album, artist, playlist, video, episode, show, station, mix), extension map, cursor pagination, image/artwork descriptor, share link | Round-trip tests Go↔JSON↔TS on every type |
| S4 Errors and reasons | Shared error vocabulary with stable codes, reason codes for capability denials, user-facing message keys | Every code has a message key; a test fails on an unmapped code |
| S5 Manifest and capabilities | Manifest schema; static / session / item capability levels; handshake and version negotiation | Handshake rejects an out-of-range provider with a reason |
| S6 Roles: data | Auth (method declaration, token hooks, entitlement), Catalog, Library (canonical actions **Like** and **Save to your library** per entity kind, the shared-operation declaration, Follow *reserved*), Discovery, Metadata, Identity, Normalizer, Reporting (including "my controller reports itself"), Remote Devices | Interfaces compile in Go and TS from the schema; the mock implements each |
| S7 Roles: playback | Controller contract and events (state, position, *format actually playing*, error, ended); Output contract (format descriptor, devices, exclusive and shared, gapless preload, EQ/normalisation with explicit bypass, feature-forfeit declaration); queue model (one provider per queue, structured so it can mix later); video-surface request | Mock controller drives a recording Output; forfeit declarations surface as capabilities |
| S8 Output bridge | Protocol that lets a renderer-hosted controller drive the core Output over the frontend↔Go channel; TS client and Go server halves | Mock hosted controller plays a generated tone end to end through the bridge in a headless test |
| S9 Go host runtime | Explicit registry (D7), in-process host, the core-implemented services providers call (secret store, redirect handler, logger, HTTP client with declared-domain enforcement) | Mock registered in-process; an undeclared domain is refused |
| S10 Sidecar protocol | JSON-RPC over stdio framing, lifecycle (spawn, handshake, health, shutdown, crash and restart with backoff), permissions manifest (network domains, video surface, storage), Go reference host | A sidecar crash leaves the host serving; a permission violation is refused and reported |
| S11 Conformance kit and mocks | Go harness for in-process providers, JSON-RPC runner for sidecars; mock provider in-process **and** as a non-Go sidecar (TS/Node), proving the protocol is language-agnostic | Both mocks pass; **a deliberately broken mock fails** (recorded before the passing run) |
| S12 Gates and docs | `buf breaking` in CI (the boundary grep lands in S1); provider-author guide, capability catalog, error catalog, versioning policy | Each gate demonstrated failing once; docs build |

**Epic 1 exit:** tagged `v0.1.0`. A third party could write a provider from
the docs alone, and the conformance kit tells them whether it works.

---

## 4. Epic 2 — Migrate aria.fm onto the SDK (aria.fm-lf48)

Area by area, on `epic/providers-sdk`. **Each phase merges to `develop` as
soon as it passes its gates** (rebased, unsquashed:
`wt merge develop --no-squash --no-remove`), so `develop` stays releasable
and the epic branch never drifts far. aria.fm builds against a local SDK
checkout and a local provider checkout via `go.work` until each repo tags a
release.

**Gate for every phase (M1–M9)**, recorded in `docs/verification/<bead-id>.md`
and spelled out as commands in each bead's acceptance:
- (1) `go test ./cmd/aria-server -run 'TestAPISurfaceMatchesGolden|TestFrontendRPCNamesAreRegistered'`
  passes with **no change** to `api-surface.txt` (D3).
- (2) `scripts/probe-surface.sh` matches the M0d baseline row for row.
- (3) `go test ./...`, `bun run typecheck && bun run test:unit`,
  `check-frontend-contract.sh` and `check-coverage.sh` pass. **A package
  moved out of this repo has its line removed from `coverage-floors.txt` in
  the same commit, with the reason**, or the coverage gate fails it as
  "stopped reporting".
- (4) Boundary ratchet strictly lower than the previous phase (D10).
- (5) `scripts/perf-harness.sh --base <phase base>` passes: no gated metric grew past its budget with Holm-corrected significance, and none inconclusive (D12).
- (6) A human verifies the touched area on a real account in the running app
  (AGENTS.md constraint 3: verification from outside).
- (7) The phase merges to `develop`.

`check-librespot-events.sh` hard-codes `internal/librespot/bindings.go` and
runs in CI, so it **leaves with the package in M6**, not M9.

| Phase | Scope | Notes |
|---|---|---|
| **M0 Groundwork** | M0a provider repo + `go.work`; M0b boundary ratchet (can start now); M0c repeatable perf harness (can start now); M0d baselines (needs M0b and M0c); M0e **native-asset delivery spike** (D6) on linux, windows and darwin, which gates M6 | Nothing moves yet. Baselines are the comparison point for every later phase |
| **M1 Host scaffolding** | Provider registry in core, core secret store and redirect handler exposed as SDK services, settings namespaces plus the one-time migration (D9), `App` delegates through the host (D3) | Still Spotify-only behind it; zero behaviour change |
| **M2 Neutral types** | `pkg/types/spotify.go` → SDK types; `frontend/src/types/spotify.ts` → generated TS (29 importers); `EntityRef` in core; share links from the provider (retire `spotifyURL.ts`); MPRIS scheme from the provider; imgproxy allowlist from manifest domains | The widest diff; split into one commit per consumer cluster |
| **M3 Auth / Identity** | Move the PKCE flow, client id and scopes, and the credential blob into the provider; `session.go` keeps the state machine and loses the mechanics; split `signinproof`; account profile and current user through Identity | Sign-in, sign-out and reconnect verified by a human; keyring entries must survive (no forced re-login) |
| **M4 Catalog / Library** | `internal/webapi` moves; `spotify_api.go` dissolves into role calls; canonical actions mapped (tracks → Like; albums, playlists → Save to your library; artists → Save to your library, which Spotify implements as follow, **declared as a shared operation**); store migration `004` (D4); `overview.go` into the provider as Discovery/Metadata | Cold-then-warm load proof for the cache drop |
| **M5 Discovery** | `internal/radio`, autoplay context and station logic move; station cache stays in core keyed by `EntityRef` | Radio from track, artist and playlist verified |
| **M6 Playback** | `internal/librespot` and the cdylib move; provider Controller emits PCM with a format descriptor into the core Output (D5); Connect cloud-state model (`device`, `play_recovery`, `playback_poll`, `volume_pin`, `local_position`, `librespot_events`) moves; queue ownership in core; Remote Devices role for Connect | Highest risk. Gapless, seek, EQ and normalisation each verified by ear; time-to-first-audio within budget |
| **M7 Metadata** | Lyrics and credits through Metadata roles; artwork through the descriptor | Synced lyrics and credits modal unchanged |
| **M8 Reporting** | Provider declares that its controller reports plays itself; core history (aria.fm-wl67 territory) reads controller events only | No core code path assumes Spotify reporting |
| **M9 Tooling move** | Probes in `cmd/*`, root `ffi-smoke/` and `credits-probe/`, `fetch-librespot-ffi.sh`, ISA gate, `check-librespot-events.sh` move to the provider repo; packaging (`package-electron.sh`, Taskfile, CI) consumes provider assets per D6; mac, windows and linux release dry runs | A packaged build on all three OSes plays audio |
| **M10 Close** | Boundary ratchet at **zero**; full real-account regression; merge to `develop`. Final merge to `develop`, epic worktree removed. Endpoint renames are a separate issue (Q5, lf48.16) and don't gate this | Epic proof: zero floor, golden unchanged since baseline, human sign-off |

---

## 5. Epic 3 — Providers in Preferences (aria.fm-lghp)

Starts after M1 (it needs the registry) but can't finish before epic 2
closes. Everything is driven by manifests and capabilities, with no
per-provider UI code.

| WS | Scope |
|---|---|
| P1 Providers tab | New Preferences tab listing installed providers from manifests: name, trust tier, version, status. Follows the design rules: no hover transforms, complete rows, no redundant labels |
| P2 Enable, disable, order | What ordering means in v1: default provider for search and new queues, with one provider per queue. Disabling a provider removes its surfaces cleanly |
| P3 Sign-in surfaces | One generic flow per declared auth method (system browser, hosted popup, device code with QR), core-owned keyring; folds in the existing signed-out stage work |
| P4 Capability notes | Plain-language limitation notes from reason codes (for example "Previews only on this account"), never silent omission |
| P5 Community providers | Install and remove a sidecar provider, a permission prompt listing declared network domains, a visible community label, crash and handshake-failure reporting in plain words |
| P6 Out-of-band updates | Provider versions independent of app releases: update check, compatibility check against the SDK range (D11), rollback |
| P7 No-provider state | A first run with no provider enabled lands somewhere useful (ties into onboarding) |

**Epic 3 exit:** with the mock and the Spotify provider both installed, the
tab renders both from manifests alone. A community mock installs, runs, can
be disabled, and is labelled. A provider that fails its handshake is
reported, not dropped.

---

## 6. Sequencing

```
kouk  S1─S2─┬─S3─S4─S5─┬─S6─┐
            │          ├─S7─┼─S8─┐
            │          │    └─S9─┼─S10─S11─S12 ─► v0.1.0
lf48  M0b ─┐
      M0c ─┴─► M0d ─► M1 (also needs S9) ─► M2 ─► M3 ─► M4 ─► M5 ─► M6 ─► M7 ─► M8 ─► M9 ─► M10
      M0a (after S1) ─► M0e spike ──────────────────────────────────────┘ (M6 needs M0e)
lghp  P1 (after M1) ─► P2, P3, P4, P7 … P5 (needs S11) ─► P6
```

The boundary ratchet (M0b) and the perf harness (M0c) don't depend on the
SDK and can start today. The native-asset spike (M0e) is the riskiest
unknown, so it starts as soon as the provider repo exists (M0a, after S1)
rather than waiting for SDK v0.

---

## 7. Risks

| Risk | Mitigation |
|---|---|
| Native asset delivery for an official provider (D6) has no clean Go answer | Spike in M0 on all three OSes before any code moves |
| Silent endpoint loss or rename during migration | Facade (D3) plus golden test plus probe parity at every phase |
| Speed regressions from indirection | D12 budget, direct interface calls in-process |
| Spotify-shaped assumptions survive as "neutral" contracts (cloud-state model, Liked-Songs-as-playlist) | Design reviews against the ADR's force table; the mock provider must implement each role *without* those assumptions |
| Keyring and settings migration forces re-login or loses preferences | M1 and M3 explicitly verify continuity on a real install |
| Schema tool lock-in | D2 spike criteria; generated code stays behind thin hand-written helpers |
| Three-repo coordination slows work | `go.work` during development; release tags only at phase boundaries |
| A long-lived epic branch drifts from `develop` | Each phase merges to `develop` once its gates pass (gate 7) |

---

## 8. Out of scope

- Building any provider other than extracting Spotify.
- The Follow action and a For You / Explore discovery surface (its own
  design discussion).
- Mixed-provider queues (the model allows them; v1 doesn't ship them).
- A DRM-capable Electron shell for providers that need it, and hi-res,
  bit-perfect or exclusive output in the core audio engine. Both are
  separate core epics; the contracts here are ready for them.
- A community provider registry and signing (open question Q4).

## 9. Open questions

- **Q1** npm scope and package names (`@aria.fm/sdk` vs. `@aria-fm/sdk`).
- **Q2** Schema tool, decided in S2.
- **Q3** Native-asset delivery, decided in M0.
- **Q4** Community provider distribution and verification (registry,
  signatures).
- **Q5** Whether M10's endpoint renames happen in epic 2 or are deferred.
