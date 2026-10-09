# ADR 0001 — Providers SDK

- **Status:** Accepted
- **Date:** 2026-10-01
- **Epics:** aria.fm-kouk (SDK v0) → aria.fm-lf48 (migration) → aria.fm-lghp (Preferences)

## Context

aria.fm is a Spotify client today, and Spotify is wired straight through it:
librespot via librespot-ffi, `internal/webapi`, `pkg/types/spotify.go`, and
Spotify vocabulary in the frontend. The goal is to support more streaming
services: some official, some built by the community.

The SDK is designed from the listener's experience backwards. Plans for
several services were sketched only to find out what the SDK must be able to
express; none of them is being built here. What those plans showed:

| Force | What it requires of the SDK |
|---|---|
| Some services allow playback only through their own player, which runs in Chromium; others hand over a decodable stream; one service's official player can drive an audio output the host app provides | Playback split into a **controller** and an **output**, either of which can live in Go or in the renderer |
| Subscription tiers, preview-only accounts, region locks, per-track quality | Capabilities at three levels (static, per session, per item), each "no" carrying a reason |
| Services name their save/keep actions differently | aria.fm-owned **canonical actions**; a provider maps its operations onto them and never sets a glyph or wording |
| A library item and a catalog item can have different IDs; playlists may eventually span services | Neutral entities holding many provider refs, with ISRC / UPC / MBID as shared identity |
| Video-first catalogs with messy titles | `video` as a first-class media kind, a UI surface a controller can claim, and a provider-supplied metadata normalizer |
| Some players report plays upstream on their own; others need the host to | A reporting role that declares who reports |
| Lyrics, credits and bios are unavailable on some services | Metadata roles that work independently of streaming |
| Community providers have to work on every platform aria.fm ships | No Go `plugin.Open` (no Windows support); an out-of-process runtime instead |

The provider model in `embeddable.music-ref/api.embeddable.music/pkg/provider`
(small base interface, `Capabilities()`, optional interfaces found by type
assertion, `ErrNotImplemented`, models carrying ISRC/UPC) is the starting
point for the interface style. Its plugin loader, registry plugin plumbing
and cross-platform resolver are not carried over.

## Decision

### 1. The boundary rule

**The Providers SDK contains no provider-specific logic, and neither does
aria.fm.** No service names, URL formats, endpoints, auth quirks, ID
schemes, vocabulary, or "if provider == X" branches in the SDK, in the
aria.fm core, or in the aria.fm frontend. Everything specific to a service
lives in that provider's own repository and reaches aria.fm only through the
contract below. This applies to official providers as much as community ones:
the Spotify integration that exists today is extracted into its own provider
repository as part of the migration (see Delivery).

A change that needs the SDK to know about a particular service is a change to
the contract, so it has to be generalized before it is accepted.

### 2. Packaging

- **The SDK is its own repository**, versioned with semver and kept at `0.x`
  until the migration has run on it for a while.
- **Go module path `aria.fm/sdk`**, served through a `go-import` meta tag
  on the aria.fm site, so the import path doesn't depend on where the repo is
  hosted.
- **The contract is defined once as a schema**, and Go and TypeScript
  bindings are generated from it. The TypeScript bindings ship as an npm
  package, because controllers and output bridges can live in the renderer.
- The repo also ships a **conformance kit** (contract tests every provider
  must pass) and a **mock provider**.
- During the migration, aria.fm builds against a local SDK checkout via
  `go.work` / `replace`, so contract changes don't wait on a release.

### 3. A provider is a bundle of roles

A provider implements only the roles it needs. Each role is optional, and
which roles exist is decided by the manifest and capabilities, never by who
the provider is.

| Role | Responsibility |
|---|---|
| Auth | Sign-in method, token lifecycle hooks, entitlement check |
| Catalog | Look up entities, search, browse; standard cursor pagination; batch lookup |
| Library | Canonical actions (below), collections, playlist CRUD, folders, incremental sync |
| Discovery | Shelves (home/feeds), radio/stations seeded from an entity |
| Playback Controller | Decide what to play, handle DRM, drive an output, emit events |
| Remote Devices | List and control playback on other devices |
| Metadata | Lyrics (synced and unsynced), credits, bios, artwork. A provider can offer metadata only, with no streaming. |
| Reporting | Upstream play reporting, or a declaration that its controller reports on its own |
| Identity | Look up an entity by ISRC / UPC / MBID |
| Normalizer | Clean up the provider's own raw metadata before the core sees it |

### 4. Manifest

Every provider ships a manifest: id, display name, **trust tier**
(`official` / `community`), provider version, supported SDK version range,
roles, capabilities per role, sign-in methods, entitlement tiers, quality
ladder, media kinds, declared network domains, and supported platforms.
The core and UI read the manifest. They never branch on a provider's id.

The manifest has **no vocabulary or glyph fields.** See canonical actions.

### 5. Capabilities

Capabilities exist at three levels:

1. **Static:** declared in the manifest.
2. **Session:** what this signed-in account is entitled to (for example,
   preview-only, or a top quality tier that isn't available).
3. **Item:** availability, region, playable quality, and preview vs. full
   for one specific entity.

Every negative answer carries a **reason code** from the shared error
vocabulary, so the UI can say why a control is unavailable instead of
hiding it silently (AGENTS.md standing constraint 5).

### 6. Canonical actions

aria.fm owns the actions, their names, and their glyphs. Providers only map
their own operations onto them.

| Action | Applies to | UI |
|---|---|---|
| **Like / Unlike** | Tracks | Heart; "Save to Liked Songs" / "Remove from Liked Songs" |
| **Save / Remove (library)** | Albums, playlists, artists | "Save to your library" / "Remove from your library" |
| **Follow** | Reserved | Not in v0. Waits on a discovery surface (For You / Explore), which is its own design discussion |

Each action is declared per entity kind, so a provider can support Save for
albums but not artists. A provider may declare that two canonical actions
**share one underlying operation** (on some services, an artist in the
library *is* a followed artist). When that happens, the UI must not show the
two as independent toggles. This is recorded now so the Follow discussion
starts from it.

### 7. Entity model

Entities are provider-neutral. Each one holds a list of **provider refs**
`{provider, id, kind, scope}`, where `scope` separates library IDs from
catalog IDs, plus shared identity keys: **ISRC** (track), **UPC** (album)
and **MBID** where known. Media kinds are track, album, artist, playlist,
video, episode, show, station and mix. Entities carry an extension map for
provider data the core passes through but never interprets.

### 8. Playback: controller and output

- **Controller contract:** load, preload, play, pause, seek, quality
  preference. Events: state, position, *format actually playing*, error,
  ended.
- **Output contract (owned by the core):** aria.fm's Go audio engine.
  It handles formats, sample rates, device enumeration, exclusive mode,
  gapless preload, and the EQ / normalisation chain with an explicit
  bit-perfect bypass. Device errors map to the shared error vocabulary.
- **Where each one runs:**
  - Go controllers use the output directly.
  - Renderer-hosted controllers reach it through an **output bridge the SDK
    provides** over the existing frontend↔Go channel. Any adapter needed to
    present that bridge in the form a service's own player expects belongs
    to the provider, not the SDK.
  - A controller may instead **bring its own output** (Chromium media). It
    then declares which core features it gives up (EQ, normalisation,
    cache, bit-perfect output), and the UI explains this per track.
- **Video:** a controller may request a video surface; the UI decides where
  it renders.
- **Queue:** owned by the core. **v1 is one provider per queue.** The
  queue model is still designed so items from different providers can sit
  in one queue later. Gapless playback is promised only within a single
  output.

### 9. Auth

The provider declares the method: system-browser OAuth (PKCE), device code,
hosted web popup (renderer), browser session, or API key. **The core owns**
token storage (OS keyring), refresh scheduling, re-sign-in prompts, and the
entitlement check that feeds session capabilities. Providers never touch
the keyring directly.

### 10. Errors

One shared vocabulary covers: auth expired, not entitled, region locked,
rate limited, not found, unavailable, provider down, and the device errors
(device lost, exclusive mode refused, format unsupported, device locked).
Each code has a stable, user-facing message key owned by aria.fm.

### 11. History and reporting

**Listening history belongs to the core.** It is always recorded locally
from controller events and keyed by neutral identity, so stats
(aria.fm-wl67) never depend on a provider. The Reporting role exists only to
send plays upstream (royalties, the service's own recaps). A provider either
implements it or declares that its controller already reports.

### 12. Runtimes

> **Superseded in part (2026-10-02):** community providers run as WebAssembly
> modules in a pure-Go runtime, not as sidecar processes. See the SDK repo's
> ADR 0002 (aria.fm-hl3n.3). Until that runtime exists with its isolation
> verified, community providers are disabled. Official providers are
> unchanged (in-process).

- **Official providers run in-process** (Go, linked into the app), plus any
  renderer components they ship as npm packages.
- **Community providers run as sidecar processes** speaking a versioned
  JSON-RPC protocol over stdio, generated from the same schema. That
  includes a capability handshake at start-up, a permissions manifest
  (network domains, video surface, storage), crash isolation (a crashed
  provider never takes down the app), and a visible **community** label in
  the UI.
- aria.fm never bundles a community provider.

## Consequences

- aria.fm's audio-engine features (EQ, normalisation, cache, bit-perfect
  output) become *output* features. A provider gets them only by playing
  through the core output. Product differentiation should therefore lean on
  what works with every provider: library tools, local history and stats,
  search, keyboard control, theming.
- The migration is a refactor nobody can see. Its proof is
  "nothing changed", demonstrated by running `scripts/probe-surface.sh` and
  `TestAPISurfaceMatchesGolden` before and after each step.
- A second repository (and later a third, for the Spotify provider) adds
  release coordination. `go.work` covers development; releases pin
  versions.
- Generated bindings add a code-generation step to both repos.

## Delivery

Tracked in beads. Each epic's close needs a proof artifact
(AGENTS.md "What counts as proof").

1. **Providers SDK v0.** New repo: schema, Go and TypeScript bindings,
   conformance kit, mock provider, vanity import. No aria.fm changes.
2. **Migrate aria.fm onto the SDK.** Extract today's Spotify integration
   into its own provider repository, implementing the SDK. Move aria.fm
   onto the contract one area at a time (auth, catalog, library, playback,
   metadata). Zero user-visible change. Done when no Spotify-specific code
   remains in this repo.
3. **Providers in Preferences.** Enable or disable providers, sign in,
   order them, show trust tier and capability notes, install community
   providers. This unlocks gradual and out-of-band rollout.

Building any specific provider beyond the extraction in epic 2 happens in
that provider's own repository, outside this repo and outside these epics.

## Open questions

- Which schema language and generator (protobuf + buf, JSON Schema, or
  another); to be decided in epic 1.
- The sidecar protocol's transport details and lifecycle (spawn, health,
  upgrade).
- How community providers are distributed and verified (registry,
  signatures).
- The Follow action and the discovery surface it belongs to.
